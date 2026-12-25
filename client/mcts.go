package client

import (
	"context"
	"math"
	"math/rand"
	"slices"
	"sync"

	"shogello/engine"
)

// DefaultPlayouts is the number of playouts of an MCTSAgent without a
// MaxPlayouts when there is no time limit.
const DefaultPlayouts = 500

// exploration is the default constant of UCB1. In matches 0.25 beat the square
// root of 2 (docs/strength.md).
const exploration = 0.25

// MCTSAgent searches with Monte Carlo tree search (UCT): it needs no evaluation,
// only playouts to the end of the game, in which a move that takes the king (or
// wins on the last move of the game) is always played and the others are
// uniformly random. A move that captures or flips the king is played without a
// search. Otherwise it plays the move that the search visited most. Neither the
// move nor the tree lets the opponent take the king with its next move, unless
// every move does (the playouts do not care). The tree is not kept for the next
// move. Its fields must not change while the agent is used.
type MCTSAgent struct {
	// MaxPlayouts is the largest number of playouts per move. Zero or negative
	// means no limit if ctx has a deadline, and DefaultPlayouts if not.
	MaxPlayouts int
	// Exploration is the constant of UCB1. Zero or negative means 0.25.
	Exploration float64

	mu  sync.Mutex
	rng *rand.Rand
}

// NewMCTSAgent returns an MCTSAgent with a fixed seed (the same seed and number
// of playouts play the same way).
func NewMCTSAgent(seed int64) *MCTSAgent {
	return &MCTSAgent{rng: rand.New(rand.NewSource(seed))}
}

// Choose implements Agent.
func (a *MCTSAgent) Choose(ctx context.Context, state *engine.State, legal []engine.Move) (engine.Move, error) {
	// A generator of its own for each search: a search that has run out of time
	// may still be running when the next one starts.
	a.mu.Lock()
	rng := rand.New(rand.NewSource(a.rng.Int63()))
	a.mu.Unlock()

	if wins := state.WinningMoves(); wins != nil {
		return wins[rng.Intn(len(wins))], nil
	}

	limit := a.MaxPlayouts
	if limit <= 0 {
		limit = DefaultPlayouts
		if _, ok := ctx.Deadline(); ok {
			limit = math.MaxInt
		}
	}
	moves := keepingTheKing(state, legal)
	root := &mctsNode{untried: slices.Clone(moves), expanded: true}
	c := a.Exploration
	if c <= 0 {
		c = exploration
	}
	s := &mcts{ctx: ctx, state: state, rng: rng, exploration: c}
	for i := 0; i < limit && s.iterate(root); i++ {
	}

	best := root.mostVisited()
	if best == nil { // no time for a single playout
		return moves[rng.Intn(len(moves))], nil
	}
	return best.move, nil
}

// mctsNode is a position of the search tree.
type mctsNode struct {
	move     engine.Move // that led here
	visits   int
	score    float64       // sum of the playout results for the player of move
	expanded bool          // whether untried has been set
	untried  []engine.Move // moves without a child yet
	children []*mctsNode
}

// mostVisited returns the child with the most visits, among those the one with
// the best score, or nil if there is no child.
func (n *mctsNode) mostVisited() *mctsNode {
	var best *mctsNode
	for _, c := range n.children {
		if best == nil || c.visits > best.visits || (c.visits == best.visits && c.score > best.score) {
			best = c
		}
	}
	return best
}

// selectChild returns the child with the highest UCB1 value with constant c.
func (n *mctsNode) selectChild(c float64) *mctsNode {
	var best *mctsNode
	bestValue := math.Inf(-1)
	logVisits := math.Log(float64(n.visits))
	for _, child := range n.children {
		v := child.score/float64(child.visits) + c*math.Sqrt(logVisits/float64(child.visits))
		if v > bestValue {
			best, bestValue = child, v
		}
	}
	return best
}

// mcts is the state of one search.
type mcts struct {
	ctx   context.Context
	state *engine.State
	rng   *rand.Rand

	exploration float64 // constant of UCB1
}

// iterate does one round of selection, expansion, playout and backpropagation
// from root. It reports false if ctx ended first: the round then adds neither a
// node nor a result. The state is restored before it returns.
func (s *mcts) iterate(root *mctsNode) bool {
	ply, turn := s.state.Ply(), s.state.Turn()
	defer func() {
		for s.state.Ply() > ply {
			s.state.Undo()
		}
	}()
	if s.ctx.Err() != nil {
		return false
	}

	n := root
	path := []*mctsNode{root}
	for s.state.Result() == engine.Ongoing {
		if !n.expanded {
			n.expanded, n.untried = true, movesToSearch(s.state)
		}
		if len(n.untried) == 0 {
			n = n.selectChild(s.exploration)
			mustPlay(s.state, n.move)
			path = append(path, n)
			continue
		}
		i := s.rng.Intn(len(n.untried))
		child := &mctsNode{move: n.untried[i]}
		n.untried[i] = n.untried[len(n.untried)-1]
		n.untried = n.untried[:len(n.untried)-1]
		mustPlay(s.state, child.move)
		// The child joins the tree only with its first result.
		result, ok := s.playout()
		if !ok {
			return false
		}
		n.children = append(n.children, child)
		backpropagate(append(path, child), turn, result)
		return true
	}
	backpropagate(path, turn, s.state.Result())
	return true
}

// backpropagate adds the result of a playout to the nodes of path, which starts
// at the root, where rootTurn is to move.
func backpropagate(path []*mctsNode, rootTurn engine.Color, result engine.Result) {
	mover := rootTurn.Opp() // of the move that led to the root
	for _, n := range path {
		n.visits++
		switch result {
		case engine.Draw:
			n.score += 0.5
		case winResult(mover):
			n.score++
		}
		mover = mover.Opp() // the players alternate
	}
}

// playout plays the game to its end and returns the result. It reports false if
// ctx ended first. It leaves the moves on the state for the caller to undo.
func (s *mcts) playout() (engine.Result, bool) {
	for s.state.Result() == engine.Ongoing {
		if s.ctx.Err() != nil {
			return engine.Ongoing, false
		}
		mustPlay(s.state, playoutMove(s.state, s.rng))
	}
	return s.state.Result(), true
}

// movesToSearch returns the moves of an ongoing position that the tree follows:
// only the winning ones if the player to move can take the king, and otherwise
// those that keep its own king.
func movesToSearch(s *engine.State) []engine.Move {
	if s.KingThreatened(s.Turn().Opp()) {
		return s.WinningMoves()
	}
	return keepingTheKing(s, s.Legal())
}

// keepingTheKing returns the moves after which the opponent cannot capture or
// flip the king of the player to move with its next move, or all the moves if
// there is no such move. It does not change moves; the state is restored before
// it returns.
func keepingTheKing(s *engine.State, moves []engine.Move) []engine.Move {
	me := s.Turn()
	safe := slices.DeleteFunc(slices.Clone(moves), func(m engine.Move) bool {
		mustPlay(s, m)
		defer s.Undo()
		return s.KingThreatened(me)
	})
	if len(safe) == 0 {
		return moves
	}
	return safe
}

// playoutMove chooses the move of a playout in an ongoing position: one that
// takes the king if there is one, or that wins on the last move of the game, and
// otherwise any legal move.
func playoutMove(s *engine.State, rng *rand.Rand) engine.Move {
	// KingThreatened is much cheaper than WinningMoves and mostly false.
	if s.KingThreatened(s.Turn().Opp()) {
		wins := s.WinningMoves()
		return wins[rng.Intn(len(wins))]
	}
	legal := s.Legal()
	if s.Ply()+1 >= s.MoveLimit() {
		win := winResult(s.Turn())
		wins := slices.DeleteFunc(slices.Clone(legal), func(m engine.Move) bool {
			mustPlay(s, m)
			defer s.Undo()
			return s.Result() != win
		})
		if len(wins) > 0 {
			legal = wins
		}
	}
	return legal[rng.Intn(len(legal))]
}

// mustPlay plays a move that is known to be legal.
func mustPlay(s *engine.State, m engine.Move) {
	if err := s.Apply(m); err != nil {
		panic("client: " + err.Error())
	}
}
