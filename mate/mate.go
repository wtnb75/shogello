// Package mate proves mates of Shogello: that the player to move can force a
// win by threatening the opponent's king with every move.
package mate

import (
	"context"
	"math"
	"slices"

	"shogello/engine"
)

// Verdict is the answer of the solver.
type Verdict uint8

const (
	// Unknown means that the search was cut off before it found the answer.
	Unknown Verdict = iota
	// Mate means that the player to move can force a win by continuous threats.
	Mate
	// NoMate means that there is no mate by continuous threats. The player to
	// move may still be able to force a win with quiet moves. It is also the
	// answer for a game that has ended.
	NoMate
)

// String returns the name of the verdict.
func (v Verdict) String() string {
	switch v {
	case Mate:
		return "mate"
	case NoMate:
		return "no mate"
	}
	return "unknown"
}

// Result is what Solve found.
type Result struct {
	Verdict Verdict
	// Moves is the mating line of a Mate, both sides' moves from the position
	// that was solved; nil otherwise. Each reply of the defender is the one that
	// holds out longest among the proofs that the search found. The line is
	// not necessarily the shortest mate, nor the longest possible defence.
	Moves []engine.Move
	// Nodes is the number of positions that the search expanded, counting a
	// position again each time it was expanded again.
	Nodes int
}

// DefaultMaxNodes is the node limit of one search for a mate that the commands
// use.
const DefaultMaxNodes = 100000

// Solver searches for mates with df-pn (depth-first proof-number search). Each
// call of Solve has its own transposition table, so the zero value is ready to
// use and a Solver may be used by several goroutines at once.
//
// The attacker only plays moves that win at once or that threaten to take the
// king with the next move (engine.State.KingThreatened); the defender plays any
// legal move, and refutes the mate if it has a winning move. A side left
// without a legal move loses, as in the rules. A line that reaches the move
// limit of the game without such a win is not a mate.
type Solver struct {
	// MaxNodes limits the number of expanded positions, and with it the memory
	// used. Zero or less means no limit: then only the context ends a search.
	MaxNodes int
}

// Solve reports whether the player to move in state can force a mate. It does
// not change state. It returns Unknown if ctx ends or the node limit is reached
// first.
func (sv *Solver) Solve(ctx context.Context, state *engine.State) Result {
	return sv.SolveExcept(ctx, state)
}

// SolveExcept is Solve for a mate that starts with none of the excluded moves;
// later moves of the line are not restricted. A NoMate after Solve found a mate
// shows that only the first move of that line starts one.
func (sv *Solver) SolveExcept(ctx context.Context, state *engine.State, excluded ...engine.Move) Result {
	if state.Result() != engine.Ongoing {
		return Result{Verdict: NoMate}
	}
	t := &search{
		ctx:      ctx,
		state:    state.Clone(),
		attacker: state.Turn(),
		maxNodes: sv.MaxNodes,
		table:    map[position]entry{},
		rootPly:  state.Ply(),
		excluded: excluded,
	}
	root := t.position()
	t.visit(root, infinite, infinite)

	switch e := t.table[root]; {
	case t.cutOff:
		return Result{Verdict: Unknown, Nodes: t.nodes}
	case e.phi == 0:
		return Result{Verdict: Mate, Moves: t.line(), Nodes: t.nodes}
	}
	return Result{Verdict: NoMate, Nodes: t.nodes}
}

// Shortest returns the shortest mate of state that the searches find, or line,
// a mate of state, if they find none shorter. It does not change state.
func (sv *Solver) Shortest(ctx context.Context, state *engine.State, line []engine.Move) []engine.Move {
	// A mate within n plies is a mate of the same game with the move limit after
	// n+1 plies: the reply that reaches the limit ends the game, so it escapes.
	for n := 1; n < len(line) && state.Ply()+n+1 < state.MoveLimit(); n += 2 {
		if r := sv.Solve(ctx, state.WithMoveLimit(state.Ply()+n+1)); r.Verdict == Mate {
			return r.Moves
		}
	}
	return line
}

// infinite is the proof or disproof number of what can never be done.
const infinite = math.MaxUint32

// position identifies a node. The number of moves played decides how many are
// left before the move limit, so it is part of the identity. It also makes the
// search graph acyclic.
type position struct {
	key string
	ply int
}

// entry holds the numbers of a node from the view of its player to move: phi is
// the effort left to show that this player succeeds (to mate as the attacker,
// to escape as the defender) and delta the effort left to show that it fails.
// phi is the proof number at the attacker's nodes and the disproof number at
// the defender's, and delta is the other one.
type entry struct {
	phi, delta uint32
	// plies and move describe the mating line from a node that is proven to be
	// a mate: its length and first move.
	plies int
	move  engine.Move
}

var (
	succeeds = entry{phi: 0, delta: infinite}
	fails    = entry{phi: infinite, delta: 0}
)

type child struct {
	move engine.Move
	pos  position
}

type search struct {
	ctx      context.Context
	state    *engine.State
	attacker engine.Color
	maxNodes int
	nodes    int
	cutOff   bool
	table    map[position]entry
	// excluded are the moves that the attacker may not play at rootPly, the
	// plies of the solved position. No later node has that number of plies.
	rootPly  int
	excluded []engine.Move
}

func (t *search) position() position {
	return position{t.state.Key(), t.state.Ply()}
}

func (t *search) lookup(p position) entry {
	if e, ok := t.table[p]; ok {
		return e
	}
	return entry{phi: 1, delta: 1}
}

// visit searches the current position, which is pos, until its phi reaches
// maxPhi or its delta reaches maxDelta, and stores the result in the table.
func (t *search) visit(pos position, maxPhi, maxDelta uint32) {
	if t.ctx.Err() != nil || (t.maxNodes > 0 && t.nodes >= t.maxNodes) {
		t.cutOff = true
		return
	}
	t.nodes++

	attacking := t.state.Turn() == t.attacker
	var children []child
	var decided *entry
	if attacking {
		children, decided = t.expandAttack()
	} else {
		children, decided = t.expandDefence()
	}
	if decided != nil {
		t.table[pos] = *decided
		return
	}

	for {
		// The player succeeds through the child that is easiest to make fail,
		// and fails only if every child succeeds.
		var best child
		var bestPhi uint32
		phi, second := uint32(infinite), uint32(infinite)
		var delta uint32
		for _, c := range children {
			e := t.lookup(c.pos)
			delta = add(delta, e.phi)
			switch {
			case e.delta < phi:
				best, bestPhi = c, e.phi
				phi, second = e.delta, phi
			case e.delta < second:
				second = e.delta
			}
		}

		if phi >= maxPhi || delta >= maxDelta {
			e := entry{phi: phi, delta: delta}
			if (attacking && phi == 0) || (!attacking && delta == 0) {
				e.move, e.plies = t.mating(children, attacking)
			}
			t.table[pos] = e
			return
		}

		childMaxPhi := uint32(infinite)
		if maxDelta != infinite {
			childMaxPhi = maxDelta - delta + bestPhi
		}
		childMaxDelta := min(maxPhi, add(second, 1))

		t.apply(best.move)
		t.visit(best.pos, childMaxPhi, childMaxDelta)
		t.state.Undo()
		if t.cutOff {
			return
		}
	}
}

// add sums proof numbers. The sum is infinite only if a term is: a large sum
// must not pass for a disproof.
func add(a, b uint32) uint32 {
	if a == infinite || b == infinite {
		return infinite
	}
	return uint32(min(uint64(a)+uint64(b), infinite-1))
}

// mating picks the first move of the mating line of a proven node: the
// attacker's shortest mate found, or the defender's reply that holds out
// longest.
func (t *search) mating(children []child, attacking bool) (move engine.Move, plies int) {
	for _, c := range children {
		e := t.lookup(c.pos)
		if attacking && e.delta != 0 { // not proven to be a mate
			continue
		}
		if n := e.plies + 1; plies == 0 || (attacking && n < plies) || (!attacking && n > plies) {
			move, plies = c.move, n
		}
	}
	return move, plies
}

// winsBy is the entry of a node that wins at once with m.
func winsBy(m engine.Move) *entry {
	e := succeeds
	e.plies, e.move = 1, m
	return &e
}

// expandAttack lists the threats of the attacker, or decides the node: it
// succeeds with a move that wins at once and fails without any threat.
func (t *search) expandAttack() ([]child, *entry) {
	var excluded []engine.Move
	if t.state.Ply() == t.rootPly {
		excluded = t.excluded
	}
	for _, m := range t.state.WinningMoves() {
		if !slices.Contains(excluded, m) {
			return nil, winsBy(m)
		}
	}
	var threats []child
	for _, m := range t.state.Legal() {
		if slices.Contains(excluded, m) {
			continue
		}
		t.apply(m)
		result, reason := t.state.Result(), t.state.EndReason()
		if result == engine.Ongoing && t.state.KingThreatened(t.attacker.Opp()) {
			threats = append(threats, child{m, t.position()})
		}
		t.state.Undo()
		// The attacker's own move can only win or, at the move limit, end the
		// game on pieces, which is not a mate. A win here takes no king (those
		// are the winning moves above): it leaves the defender without a move.
		if reason == engine.NoMoves {
			return nil, winsBy(m)
		}
	}
	if len(threats) == 0 {
		return nil, &fails
	}
	return threats, nil
}

// expandDefence lists the replies of the defender, or decides the node: the
// defender escapes if it can win at once or end the game.
func (t *search) expandDefence() ([]child, *entry) {
	if t.state.WinningMoves() != nil {
		return nil, &succeeds
	}
	legal := t.state.Legal()
	replies := make([]child, 0, len(legal))
	for _, m := range legal {
		t.apply(m)
		ended := t.state.Result() != engine.Ongoing
		replies = append(replies, child{m, t.position()})
		t.state.Undo()
		if ended {
			return nil, &succeeds
		}
	}
	return replies, nil
}

// line follows the mating moves in the table from the solved position.
func (t *search) line() []engine.Move {
	var moves []engine.Move
	for t.state.Result() == engine.Ongoing {
		m := t.table[t.position()].move
		t.apply(m)
		moves = append(moves, m)
	}
	return moves
}

// apply plays a move that is known to be legal.
func (t *search) apply(m engine.Move) {
	if err := t.state.Apply(m); err != nil {
		panic("mate: " + err.Error())
	}
}
