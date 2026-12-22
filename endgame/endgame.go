// Package endgame reads the last moves before the move limit of Shogello to the
// end: the game is then decided by the pieces on the board, unless a king is
// lost or a player is left without a move first.
package endgame

import (
	"cmp"
	"context"
	"slices"

	"shogello/engine"
)

// Mode is what the solver looks for.
type Mode uint8

const (
	// WinLoss looks only for whether the game is won, drawn or lost. It is
	// faster than MaxMargin.
	WinLoss Mode = iota
	// MaxMargin looks for the best piece difference.
	MaxMargin
)

// Verdict is the answer of the solver for the player to move.
type Verdict uint8

const (
	// Unknown means that the position was not read to the end.
	Unknown Verdict = iota
	// Win means that the player to move can force a win.
	Win
	// Draw means that the best the player to move can force is a draw.
	Draw
	// Loss means that the opponent can force a win.
	Loss
)

// String returns the name of the verdict.
func (v Verdict) String() string {
	switch v {
	case Win:
		return "win"
	case Draw:
		return "draw"
	case Loss:
		return "loss"
	}
	return "unknown"
}

const (
	// DefaultMaxPlies is the number of plies left up to which a Solver searches
	// unless MaxPlies says otherwise.
	DefaultMaxPlies = 6
	// Decisive is the margin of a game that ends by a lost king, also on the
	// move that reaches the move limit, or for want of a legal move before the
	// limit. It is larger than every piece difference; a loss of that kind has
	// the margin -Decisive.
	Decisive = engine.NumSq + 1
)

// Result is what Solve found.
type Result struct {
	Verdict Verdict
	// Margin is, in the MaxMargin mode, the difference at the end of the game
	// between the pieces on the board (stones included, pieces in hand not) of
	// the player to move and of the opponent, or ±Decisive. It is zero in the
	// WinLoss mode and for Unknown.
	Margin int
	// Moves is a line of best play to the end of the game, both sides' moves
	// from the position that was solved; its first move is the best move. It is
	// nil for Unknown and for a game that has ended. A side whose moves all
	// give the same result is not made to hold out as long as it can.
	Moves []engine.Move
	// Nodes is the number of positions that the search visited.
	Nodes int
}

// Solver searches every line to the end of the game with alpha-beta. A Solver
// keeps nothing between calls of Solve, so the zero value is ready to use and
// a Solver may be used by several goroutines at once.
type Solver struct {
	Mode Mode
	// MaxPlies is the largest number of plies left before the move limit for
	// which Solve searches. Zero or less means DefaultMaxPlies.
	MaxPlies int
	// MaxNodes limits the number of visited positions. Zero or less means no
	// limit: then only the context ends a search.
	MaxNodes int
}

// Solve reports the best result that the player to move in state can force. It
// does not change state. It returns Unknown if more than MaxPlies plies are
// left, or if ctx ends or the node limit is reached first. For a game that has
// ended it reports that result for the player whose turn it is.
func (sv *Solver) Solve(ctx context.Context, state *engine.State) Result {
	t := &search{ctx: ctx, state: state, mode: sv.Mode, maxNodes: sv.MaxNodes}
	if state.Result() != engine.Ongoing {
		return t.result(t.score(), nil)
	}
	maxPlies := sv.MaxPlies
	if maxPlies <= 0 {
		maxPlies = DefaultMaxPlies
	}
	if state.MoveLimit()-state.Ply() > maxPlies {
		return Result{}
	}

	t.state = state.Clone()
	t.top = 1
	if t.mode == MaxMargin {
		t.top = Decisive
	}
	// The window is wider than the range of the values, so that the value of
	// the root is exact and its line complete, also when every move loses.
	v, line := t.negamax(-t.top-1, t.top+1)
	if t.cutOff {
		return Result{Nodes: t.nodes}
	}
	return t.result(v, line)
}

type search struct {
	ctx      context.Context
	state    *engine.State
	mode     Mode
	top      int // the value of the best possible result
	maxNodes int
	nodes    int
	cutOff   bool
}

func (t *search) result(v int, line []engine.Move) Result {
	r := Result{Verdict: Draw, Moves: line, Nodes: t.nodes}
	switch {
	case v > 0:
		r.Verdict = Win
	case v < 0:
		r.Verdict = Loss
	}
	if t.mode == MaxMargin {
		r.Margin = v
	}
	return r
}

// score is the value of the ended game for the player whose turn it is.
func (t *search) score() int {
	var v int
	if t.state.EndReason() == engine.MoveLimitReached {
		v = t.difference(t.state.Turn())
	} else {
		win := engine.BlackWin
		if t.state.Turn() == engine.White {
			win = engine.WhiteWin
		}
		v = -Decisive
		if t.state.Result() == win {
			v = Decisive
		}
	}
	if t.mode == WinLoss {
		return cmp.Compare(v, 0)
	}
	return v
}

// difference is the number of pieces on the board of c minus the opponent's.
func (t *search) difference(c engine.Color) int {
	n := 0
	for q := engine.Square(0); q < engine.NumSq; q++ {
		switch p := t.state.At(q); {
		case p.Kind == engine.NoPiece:
		case p.Owner == c:
			n++
		default:
			n--
		}
	}
	return n
}

// negamax returns the value of the current position for the player to move,
// searched in the window (alpha, beta), and the line that leads to it. The
// value is exact and the line complete only inside the window.
func (t *search) negamax(alpha, beta int) (int, []engine.Move) {
	if t.ctx.Err() != nil || (t.maxNodes > 0 && t.nodes >= t.maxNodes) {
		t.cutOff = true
		return 0, nil
	}
	t.nodes++
	if t.state.Result() != engine.Ongoing {
		return t.score(), nil
	}
	// A move that takes the king is the best there is.
	if wins := t.state.WinningMoves(); wins != nil {
		return t.top, wins[:1]
	}

	best := -t.top - 1
	var line []engine.Move
	for _, m := range t.moves() {
		t.apply(m)
		v, rest := t.negamax(-beta, -alpha)
		t.state.Undo()
		if t.cutOff {
			return 0, nil
		}
		if v = -v; v > best {
			best, line = v, append([]engine.Move{m}, rest...)
		}
		alpha = max(alpha, v)
		if alpha >= beta || best == t.top {
			break
		}
	}
	return best, line
}

// moves lists the legal moves in the order to search them: those that gain the
// most pieces at once first, which are the moves that flip many and the drops
// of stones. At the last ply the order hardly matters, so they are not sorted.
func (t *search) moves() []engine.Move {
	legal := t.state.Legal()
	if t.state.MoveLimit()-t.state.Ply() <= 1 {
		return legal
	}
	type ranked struct {
		move engine.Move
		gain int
	}
	me := t.state.Turn()
	list := make([]ranked, len(legal))
	for i, m := range legal {
		t.apply(m)
		list[i] = ranked{m, t.difference(me)}
		t.state.Undo()
	}
	slices.SortStableFunc(list, func(a, b ranked) int { return cmp.Compare(b.gain, a.gain) })
	for i, r := range list {
		legal[i] = r.move
	}
	return legal
}

// apply plays a move that is known to be legal.
func (t *search) apply(m engine.Move) {
	if err := t.state.Apply(m); err != nil {
		panic("endgame: " + err.Error())
	}
}
