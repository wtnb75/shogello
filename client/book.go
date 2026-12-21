package client

import (
	"context"
	"math/rand"
	"slices"
	"sync"

	"shogello/book"
	"shogello/engine"
)

// DefaultBookPlies is how many moves of a game a BookAgent takes from the book.
const DefaultBookPlies = 20

// BookOptions are the settings of a BookAgent. Zero or negative fields take the
// defaults.
type BookOptions struct {
	// MaxPlies is the depth limit: the book is used while fewer than MaxPlies
	// moves have been played, both players counted (default DefaultBookPlies).
	// Books are meant for the opening only, see engine.State.Key.
	MaxPlies int
	// MinGames is the number of games a book move needs (default
	// book.DefaultMinGames).
	MinGames int
}

// BookAgent plays from an opening book (see book.Book.Pick) and leaves the move
// to another agent when the book has no usable move or the depth limit is
// reached. The position is looked up every move, so a game that has left the
// book can come back to it.
type BookAgent struct {
	book  *book.Book
	inner Agent
	opt   BookOptions
	mu    sync.Mutex
	rng   *rand.Rand
}

// NewBookAgent returns a BookAgent that plays b and then inner, with a fixed seed
// for the choice among the book moves. b must not change while the agent is used.
func NewBookAgent(b *book.Book, inner Agent, seed int64, opt BookOptions) *BookAgent {
	if opt.MaxPlies <= 0 {
		opt.MaxPlies = DefaultBookPlies
	}
	if opt.MinGames <= 0 {
		opt.MinGames = book.DefaultMinGames
	}
	return &BookAgent{book: b, inner: inner, opt: opt, rng: rand.New(rand.NewSource(seed))}
}

// Choose implements Agent.
func (a *BookAgent) Choose(ctx context.Context, state *engine.State, legal []engine.Move) (engine.Move, error) {
	if state.Ply() < a.opt.MaxPlies {
		if m, ok := a.pick(state); ok && slices.Contains(legal, m) {
			return m, nil
		}
	}
	return a.inner.Choose(ctx, state, legal)
}

func (a *BookAgent) pick(state *engine.State) (engine.Move, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.book.Pick(state, a.opt.MinGames, a.rng)
}
