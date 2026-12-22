package client

import (
	"cmp"
	"context"
	"math/rand"
	"sync"

	"shogello/engine"
)

// GreedyAgent looks one move ahead. It plays a move that wins at once if there
// is one. Otherwise it avoids the moves after which the opponent could capture
// or flip its king with its next move (unless all of them are like that), and
// takes the move that leaves it the most pieces on the board relative to the
// opponent, stones included and stones in hand not. It breaks ties at random.
// If the time for the move ends first, all this applies only to the moves it has
// examined by then (at least one).
type GreedyAgent struct {
	mu  sync.Mutex
	rng *rand.Rand
}

// NewGreedyAgent returns a GreedyAgent with a fixed seed (the same seed plays the same way).
func NewGreedyAgent(seed int64) *GreedyAgent {
	return &GreedyAgent{rng: rand.New(rand.NewSource(seed))}
}

// The ranks of a move, the higher the better.
const (
	kingExposed = iota
	kingSafe
	winsNow
)

// moveScore is how good a move is: by its rank first, then by the piece difference.
type moveScore struct{ rank, diff int }

func (a moveScore) compare(b moveScore) int {
	return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(a.diff, b.diff))
}

// Choose implements Agent.
func (a *GreedyAgent) Choose(ctx context.Context, state *engine.State, legal []engine.Move) (engine.Move, error) {
	me := state.Turn()
	var best []engine.Move
	bestScore := moveScore{rank: -1} // below every move
	for _, m := range legal {
		if len(best) > 0 && ctx.Err() != nil {
			break
		}
		if err := state.Apply(m); err != nil {
			return engine.Move{}, err
		}
		score := scoreFor(state, me)
		state.Undo()
		c := score.compare(bestScore)
		if c > 0 {
			best, bestScore = best[:0], score
		}
		if c >= 0 {
			best = append(best, m)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return best[a.rng.Intn(len(best))], nil
}

// scoreFor scores the position that a move of me has just led to.
func scoreFor(s *engine.State, me engine.Color) moveScore {
	score := moveScore{rank: kingSafe}
	switch r := s.Result(); {
	case r == winResult(me):
		score.rank = winsNow
	case s.KingThreatened(me):
		score.rank = kingExposed
	}
	score.diff = pieceDiff(s, me)
	return score
}

// winResult is the result of a game that c has won.
func winResult(c engine.Color) engine.Result {
	if c == engine.White {
		return engine.WhiteWin
	}
	return engine.BlackWin
}

// pieceDiff is the number of pieces on the board of c minus the opponent's,
// stones included.
func pieceDiff(s *engine.State, c engine.Color) int {
	n := 0
	for q := engine.Square(0); q < engine.NumSq; q++ {
		switch p := s.At(q); {
		case p.Kind == engine.NoPiece:
		case p.Owner == c:
			n++
		default:
			n--
		}
	}
	return n
}
