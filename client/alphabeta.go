package client

import (
	"cmp"
	"context"
	"math/rand"
	"slices"
	"sync"

	"shogello/engine"
)

// DefaultSearchDepth is the depth to which an AlphaBetaAgent without a MaxDepth
// searches when there is no time limit.
const DefaultSearchDepth = 4

// EvalWeights are the weights of the evaluation of a position, seen by the
// player to move. A zero weight drops its term.
type EvalWeights struct {
	Piece      int // per piece on the board more than the opponent, stones included
	KingDanger int // penalty if the opponent threatens to take the king with its next move
	Stone      int // per stone in hand more than the opponent
	Mobility   int // per square more than the opponent that the pieces can move to
	Guard      int // per own piece next to the king more than next to the opponent's
}

// DefaultEvalWeights are the weights of NewAlphaBetaAgent.
var DefaultEvalWeights = EvalWeights{Piece: 100, KingDanger: 150, Stone: 50, Mobility: 2}

// AlphaBetaAgent searches with alpha-beta, one move deeper at a time, until the
// time for the move is up, the depth limit is reached or the game is proven won
// or lost. A move that captures or flips the king wins at once, at every depth.
// It plays the best move of the deepest search so far; among equal moves that
// the search order does not tell apart, the choice is random. Its fields must
// not change while the agent is used.
type AlphaBetaAgent struct {
	// MaxDepth is the largest number of moves to look ahead. Zero or negative
	// means no limit if ctx has a deadline, and DefaultSearchDepth if not.
	MaxDepth int
	Weights  EvalWeights

	mu  sync.Mutex
	rng *rand.Rand
}

// NewAlphaBetaAgent returns an AlphaBetaAgent with the default weights and a
// fixed seed (without a time limit, the same seed plays the same way).
func NewAlphaBetaAgent(seed int64) *AlphaBetaAgent {
	return &AlphaBetaAgent{Weights: DefaultEvalWeights, rng: rand.New(rand.NewSource(seed))}
}

const (
	// winScore is the value of a win at the root; a win n moves later is worth n
	// less, so that the search wins early and loses late.
	winScore = 1_000_000_000
	// Values beyond provenScore are wins or losses that the search has proven.
	provenScore = winScore - 1_000_000
)

// Choose implements Agent.
func (a *AlphaBetaAgent) Choose(ctx context.Context, state *engine.State, legal []engine.Move) (engine.Move, error) {
	m, _ := a.search(ctx, state, legal)
	return m, nil
}

// search returns the move to play and its value. The value is meaningless if
// ctx ended before any move was searched. state is restored before it returns.
func (a *AlphaBetaAgent) search(ctx context.Context, state *engine.State, legal []engine.Move) (engine.Move, int) {
	moves := slices.Clone(legal)
	a.mu.Lock()
	a.rng.Shuffle(len(moves), func(i, j int) { moves[i], moves[j] = moves[j], moves[i] })
	a.mu.Unlock()
	if wins := state.WinningMoves(); wins != nil {
		return moves[slices.IndexFunc(moves, func(m engine.Move) bool { return slices.Contains(wins, m) })], winScore - 1
	}

	s := &alphaBeta{ctx: ctx, state: state, weights: a.Weights, root: state.Ply()}
	s.order(moves)
	maxDepth := a.MaxDepth
	if maxDepth <= 0 {
		maxDepth = DefaultSearchDepth
		if _, ok := ctx.Deadline(); ok {
			maxDepth = state.MoveLimit()
		}
	}
	maxDepth = min(maxDepth, state.MoveLimit()-state.Ply()) // the game ends there

	best, value := moves[0], 0
	for depth := 1; depth <= maxDepth; depth++ {
		alpha, found := -winScore-1, -1
		for i, m := range moves {
			mustPlay(s.state, m)
			v := -s.negamax(depth-1, -winScore-1, -alpha)
			state.Undo()
			if s.aborted {
				break
			}
			if v > alpha {
				alpha, found = v, i
			}
		}
		// The best move of the depth before is searched first, so also an
		// unfinished depth gives a move at least as good.
		if found >= 0 {
			best, value = moves[found], alpha
			copy(moves[1:found+1], moves[:found])
			moves[0] = best
		}
		if s.aborted || value > provenScore || value < -provenScore {
			break
		}
	}
	return best, value
}

// alphaBeta is the state of one search.
type alphaBeta struct {
	ctx     context.Context
	state   *engine.State
	weights EvalWeights
	root    int // ply of the root position
	aborted bool
}

// negamax returns the value of the position for the player to move, searched
// depth moves ahead in the window (alpha, beta); outside the window it is only a
// bound. Once ctx has ended it sets aborted, and the value means nothing.
func (s *alphaBeta) negamax(depth, alpha, beta int) int {
	if s.aborted || s.ctx.Err() != nil {
		s.aborted = true
		return 0
	}
	dist := s.state.Ply() - s.root
	if s.state.Result() != engine.Ongoing {
		return terminalScore(s.state, dist)
	}
	// The player to move takes the king with its next move.
	if s.state.KingThreatened(s.state.Turn().Opp()) {
		return winScore - (dist + 1)
	}
	if depth <= 0 {
		return s.weights.evaluate(s.state)
	}

	moves := s.state.Legal()
	s.order(moves)
	best := -winScore - 1
	for _, m := range moves {
		mustPlay(s.state, m)
		v := -s.negamax(depth-1, -beta, -alpha)
		s.state.Undo()
		if s.aborted {
			return 0
		}
		best = max(best, v)
		alpha = max(alpha, v)
		if alpha >= beta {
			break
		}
	}
	return best
}

// order sorts moves in the order to search them: those that take a piece first,
// then those that gain the most pieces, which are the ones that flip many.
// Moves that take the king are not looked for: the search has found them before.
func (s *alphaBeta) order(moves []engine.Move) {
	type ranked struct {
		move engine.Move
		rank int
	}
	list := make([]ranked, len(moves))
	for i, m := range moves {
		// What the move adds to the piece difference, without playing it.
		rank := 2 * s.state.FlipCount(m)
		switch {
		case m.IsDrop():
			rank++
		case s.state.At(m.To).Kind != engine.NoPiece:
			rank += 1 + 4*engine.NumSq // above every piece difference
		}
		list[i] = ranked{m, rank}
	}
	slices.SortStableFunc(list, func(a, b ranked) int { return cmp.Compare(b.rank, a.rank) })
	for i, r := range list {
		moves[i] = r.move
	}
}

// terminalScore is the value of an ended game for the player whose turn it is,
// dist moves after the root.
func terminalScore(s *engine.State, dist int) int {
	switch s.Result() {
	case engine.Draw:
		return 0
	case winResult(s.Turn()):
		return winScore - dist
	}
	return -(winScore - dist)
}

// evaluate scores an ongoing position for the player to move.
func (w EvalWeights) evaluate(s *engine.State) int {
	me := s.Turn()
	v := w.Piece*pieceDiff(s, me) +
		w.Stone*(s.Stones(me)-s.Stones(me.Opp())) +
		w.Mobility*(s.Mobility(me)-s.Mobility(me.Opp()))
	if w.KingDanger != 0 && s.KingThreatened(me) {
		v -= w.KingDanger
	}
	if w.Guard != 0 {
		v += w.Guard * (kingGuards(s, me) - kingGuards(s, me.Opp()))
	}
	return v
}

// kingGuards counts the pieces of c, stones included, on the squares next to
// the king of c.
func kingGuards(s *engine.State, c engine.Color) int {
	king := engine.Piece{Kind: engine.King, Owner: c}
	n := 0
	for q := engine.Square(0); q < engine.NumSq; q++ {
		if s.At(q) != king {
			continue
		}
		kx, ky := q.XY()
		for y := max(ky-1, 0); y <= min(ky+1, engine.Size-1); y++ {
			for x := max(kx-1, 0); x <= min(kx+1, engine.Size-1); x++ {
				p := s.At(engine.Square(y*engine.Size + x))
				if (x != kx || y != ky) && p.Kind != engine.NoPiece && p.Owner == c {
					n++
				}
			}
		}
		break
	}
	return n
}
