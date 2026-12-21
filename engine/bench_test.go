package engine

import (
	"math/rand"
	"testing"
)

// randomPosition plays up to plies random moves and returns the position,
// stopping before a move that would end the game.
func randomPosition(seed int64, plies int) *State {
	rng := rand.New(rand.NewSource(seed))
	s := NewGame(DefaultStones, DefaultMoveLimit)
	for s.Ply() < plies {
		moves := s.Legal()
		if err := s.Apply(moves[rng.Intn(len(moves))]); err != nil {
			panic(err)
		}
		if s.Result() != Ongoing {
			s.Undo()
			break
		}
	}
	return s
}

func BenchmarkApplyUndo(b *testing.B) {
	for _, c := range []struct {
		name  string
		plies int
	}{{"initial", 0}, {"midgame", 40}} {
		b.Run(c.name, func(b *testing.B) {
			s := randomPosition(1, c.plies)
			moves := s.Legal()
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				if err := s.Apply(moves[i%len(moves)]); err != nil {
					b.Fatal(err)
				}
				s.Undo()
				i++
			}
		})
	}
}
