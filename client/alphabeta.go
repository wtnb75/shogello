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
const DefaultSearchDepth = 5

// EvalWeights are the weights of the evaluation of a position, seen by the
// player to move. A zero weight drops its term.
type EvalWeights struct {
	Piece      int // per piece on the board more than the opponent, stones included
	KingDanger int // penalty if the opponent threatens to take the king with its next move
	Stone      int // per stone in hand more than the opponent
	Mobility   int // per square more than the opponent that the pieces can move to
	Guard      int // per own piece next to the king more than next to the opponent's

	// The terms below are also counted for the player to move minus the opponent.
	Kind     int // per unit of kindExtra of the pieces on the board
	Edge     int // per piece on an edge of the board, twice in a corner
	KingEdge int // the same for the king alone
}

// DefaultEvalWeights are the weights of NewAlphaBetaAgent.
var DefaultEvalWeights = EvalWeights{Piece: 100, KingDanger: 150, Stone: 50, Mobility: 2, Kind: 25, Edge: 10, KingEdge: 30}

// AlphaBetaAgent searches with alpha-beta, one move deeper at a time, until the
// time for the move is up, the depth limit is reached or the game is proven won
// or lost. A move that captures or flips the king wins at once, at every depth.
// It plays the best move of the deepest search so far; among equal moves that
// the search order does not tell apart, the choice is random. Its fields must
// not change while the agent is used.
type AlphaBetaAgent struct {
	// MaxDepth is the largest number of moves to look ahead, not counting those
	// of the quiescence search. Zero or negative means no limit if ctx has a
	// deadline, and DefaultSearchDepth if not.
	MaxDepth int
	Weights  EvalWeights
	Features SearchFeatures

	mu  sync.Mutex
	rng *rand.Rand
}

// SearchFeatures turns the improvements of the search on and off. Except for
// Quiescence, they make it look at fewer positions. Except for Quiescence and
// LMR, they do not change the value of a move.
type SearchFeatures struct {
	// Quiescence looks past the depth, up to quiescencePlies moves, at the
	// moves that take a piece or flip loudFlips or more, and at every move of a
	// player whose king is threatened.
	Quiescence bool
	// Killer searches first, after the captures, the moves that have cut off
	// the search elsewhere.
	Killer bool
	// TT remembers the positions that were searched, to use their values
	// when another move order reaches them and to search their best move
	// first.
	TT bool
	// PVS only asks whether a move after the first one is better than the
	// best so far, and searches it again for its value if it is.
	PVS bool
	// LMR looks one move less ahead after a late move that neither takes nor
	// flips a piece nor threatens the king, and searches it again if it looks
	// better than the best so far. It can change values.
	LMR bool
}

// DefaultSearchFeatures are the features of NewAlphaBetaAgent.
var DefaultSearchFeatures = SearchFeatures{Killer: true, TT: true, PVS: true, LMR: true, Quiescence: true}

// NewAlphaBetaAgent returns an AlphaBetaAgent with the default weights and
// features and a fixed seed (without a time limit, the same seed plays the same
// way).
func NewAlphaBetaAgent(seed int64) *AlphaBetaAgent {
	return &AlphaBetaAgent{
		Weights:  DefaultEvalWeights,
		Features: DefaultSearchFeatures,
		rng:      rand.New(rand.NewSource(seed)),
	}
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

	s := &alphaBeta{ctx: ctx, state: state, weights: a.Weights, features: a.Features, root: state.Ply()}
	defer s.release()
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
			reducible := s.reducible(m, depth, i)
			mustPlay(s.state, m)
			v := s.after(depth, alpha, winScore+1, i == 0, reducible)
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

// historyTable scores moves by their player, From (shifted by one, since the
// From of a drop is NoSquare) and To.
type historyTable [2][engine.NumSq + 1][engine.NumSq]int

// alphaBeta is the state of one search.
type alphaBeta struct {
	ctx     context.Context
	state   *engine.State
	weights EvalWeights
	root    int // ply of the root position
	aborted bool

	features SearchFeatures
	// killers are the last two moves that cut off at each distance from the
	// root, the newer one first. It grows with the depth that is reached.
	killers [][2]engine.Move
	history *historyTable // nil until a move cuts off
	table   *table        // nil until a position is stored
}

const (
	// quiescencePlies is how many moves past the depth the quiescence search
	// looks at most.
	quiescencePlies = 4
	// loudFlips is the fewest flips that make the quiescence search follow a
	// move that takes no piece.
	loudFlips = 3
)

// negamax returns the value of the position for the player to move, searched
// depth moves ahead in the window (alpha, beta); outside the window it is only a
// bound. A depth below zero counts the moves of the quiescence search. Once ctx
// has ended it sets aborted, and the value means nothing.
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
		if !s.features.Quiescence || depth <= -quiescencePlies {
			return s.weights.evaluate(s.state)
		}
		return s.quiesce(depth, alpha, beta)
	}

	var hash uint64
	var known entry
	var found bool
	if s.features.TT {
		hash = s.state.Hash()
		if s.table != nil {
			known, found = s.table.lookup(hash, s.state.Ply())
		}
		if found && known.settles(depth, alpha, beta) {
			return known.value
		}
	}

	moves := s.state.Legal()
	s.order(moves)
	if found {
		toFront(moves, known.move)
	}
	best, bestMove, lowest := -winScore-1, moves[0], alpha
	for i, m := range moves {
		reducible := s.reducible(m, depth, i)
		mustPlay(s.state, m)
		v := s.after(depth, alpha, beta, i == 0, reducible)
		s.state.Undo()
		if s.aborted {
			return 0
		}
		if v > best {
			best, bestMove = v, m
		}
		alpha = max(alpha, v)
		if alpha >= beta {
			s.cutoff(m, depth)
			break
		}
	}
	if s.features.TT {
		e := entry{hash: hash, value: best, ply: s.state.Ply(), depth: depth, move: bestMove}
		switch {
		case best >= beta:
			e.bound = lowerBound
		case best <= lowest:
			e.bound = upperBound
		}
		if s.table == nil {
			s.table = newTable()
		}
		s.table.store(e)
	}
	return best
}

// quiesce is negamax past the depth. The player to move may stop at the static
// value instead of moving, and only loud moves are followed, unless its king is
// threatened: then every move is searched. Nothing is remembered.
func (s *alphaBeta) quiesce(depth, alpha, beta int) int {
	best := -winScore - 1
	inCheck := s.state.KingThreatened(s.state.Turn())
	if !inCheck {
		best = s.weights.evaluate(s.state)
		if best >= beta {
			return best
		}
		alpha = max(alpha, best)
	}
	moves := s.state.Legal()
	if !inCheck {
		moves = slices.DeleteFunc(moves, func(m engine.Move) bool { return !s.loud(m) })
	}
	s.order(moves)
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

// loud reports whether m, a move of the current position, takes a piece or
// flips at least loudFlips.
func (s *alphaBeta) loud(m engine.Move) bool {
	return !m.IsDrop() && s.state.At(m.To).Kind != engine.NoPiece || s.state.FlipCount(m) >= loudFlips
}

// toFront moves m, if it is one of moves, to the start and keeps the order of
// the others.
func toFront(moves []engine.Move, m engine.Move) {
	if i := slices.Index(moves, m); i > 0 {
		copy(moves[1:i+1], moves[:i])
		moves[0] = m
	}
}

// after returns the value, for the player who has just moved, of a search depth
// moves ahead that started with that move, in the window (alpha, beta). With
// PVS, a move that is not the first is searched with an empty window, which is
// cheaper, and again if it turns out to be inside the window. The value means
// nothing if the search was aborted. A reducible move is first searched one
// move less deep, unless it threatens the king.
func (s *alphaBeta) after(depth, alpha, beta int, first, reducible bool) int {
	// The player to move now is the opponent of the one who has just moved.
	if reducible && !s.state.KingThreatened(s.state.Turn()) {
		v := -s.negamax(depth-2, -alpha-1, -alpha)
		if s.aborted || v <= alpha {
			return v
		}
	}
	if s.features.PVS && !first {
		v := -s.negamax(depth-1, -alpha-1, -alpha)
		if s.aborted || v <= alpha || v >= beta {
			return v
		}
	}
	return -s.negamax(depth-1, -beta, -alpha)
}

// The first lateMove moves of a position are never reduced, and neither is any
// move with less than reduceDepth moves left to look ahead.
const (
	lateMove    = 4
	reduceDepth = 3
)

// reducible reports whether m, the move at index i of the current position,
// may be searched less deep.
func (s *alphaBeta) reducible(m engine.Move, depth, i int) bool {
	// A drop always flips something.
	return s.features.LMR && depth >= reduceDepth && i >= lateMove &&
		!m.IsDrop() && s.state.At(m.To).Kind == engine.NoPiece && s.state.FlipCount(m) == 0
}

// cutoff remembers that m, a move of the current position searched depth moves
// ahead, has cut off the search. Captures are searched first anyway.
func (s *alphaBeta) cutoff(m engine.Move, depth int) {
	if !s.features.Killer || s.state.At(m.To).Kind != engine.NoPiece {
		return
	}
	dist := s.state.Ply() - s.root
	for len(s.killers) <= dist {
		s.killers = append(s.killers, [2]engine.Move{})
	}
	if k := &s.killers[dist]; k[0] != m {
		k[0], k[1] = m, k[0]
	}
	if s.history == nil {
		s.history = new(historyTable)
	}
	s.history[s.state.Turn()][m.From+1][m.To] += depth * depth
}

// order sorts moves in the order to search them: those that take a piece first,
// then the killers, then by history, and among equal ones those that gain the
// most pieces, which are the ones that flip many.
// Moves that take the king are not looked for: the search has found them before.
func (s *alphaBeta) order(moves []engine.Move) {
	type ranked struct {
		move                engine.Move
		tier, history, rank int
	}
	var killers [2]engine.Move // the zero Move is never legal
	if dist := s.state.Ply() - s.root; dist < len(s.killers) {
		killers = s.killers[dist]
	}
	list := make([]ranked, len(moves))
	for i, m := range moves {
		// What the move adds to the piece difference, without playing it.
		r := ranked{move: m, rank: 2 * s.state.FlipCount(m)}
		capture := !m.IsDrop() && s.state.At(m.To).Kind != engine.NoPiece
		if m.IsDrop() || capture {
			r.rank++
		}
		switch {
		case capture:
			r.tier = 3
		case m == killers[0]:
			r.tier = 2
		case m == killers[1]:
			r.tier = 1
		case s.history != nil:
			r.history = s.history[s.state.Turn()][m.From+1][m.To]
		}
		list[i] = r
	}
	slices.SortStableFunc(list, func(a, b ranked) int {
		// Not cmp.Or, which would compare all three every time.
		if c := cmp.Compare(b.tier, a.tier); c != 0 {
			return c
		}
		if c := cmp.Compare(b.history, a.history); c != 0 {
			return c
		}
		return cmp.Compare(b.rank, a.rank)
	})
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
	if w.Kind|w.Edge|w.KingEdge != 0 {
		v += w.boardTerms(s)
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
