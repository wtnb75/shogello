// Package client lets an AI play Shogello: against a server (Run) or locally (Play, Match).
package client

import (
	"context"
	"math/rand"
	"sync"

	"shogello/engine"
)

// Agent chooses moves. Choose is called on the agent's turn with its own copy of
// the position (it may Apply and Undo freely to search) and the legal moves, and
// returns one of them. ctx ends when the time for the move is up: stop searching
// and return the best move so far. An agent that returns an error ends the game
// with an error; one that returns a move that is not legal loses. In Play and the
// matches, an agent that is out of time and still has not returned about 5s after
// ctx ended makes them fail; do not use it again, as that call is still running.
type Agent interface {
	Choose(ctx context.Context, state *engine.State, legal []engine.Move) (engine.Move, error)
}

// RandomAgent plays a uniformly random legal move. It is a baseline for strength
// comparisons and a way to exercise a server.
type RandomAgent struct {
	mu  sync.Mutex
	rng *rand.Rand
}

// NewRandomAgent returns a RandomAgent with a fixed seed (the same seed plays the same way).
func NewRandomAgent(seed int64) *RandomAgent {
	return &RandomAgent{rng: rand.New(rand.NewSource(seed))}
}

// Choose implements Agent.
func (a *RandomAgent) Choose(_ context.Context, _ *engine.State, legal []engine.Move) (engine.Move, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return legal[a.rng.Intn(len(legal))], nil
}
