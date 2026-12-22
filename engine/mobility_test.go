package engine

import (
	"math/rand"
	"testing"
)

// Mobility must agree with the board moves of Legal for the player to move, and
// with those of the opponent after the turn is passed.
func TestMobility(t *testing.T) {
	// targets counts the distinct (from, to) pairs of the board moves.
	targets := func(s State, c Color) int {
		s.turn = c
		seen := map[[2]Square]bool{}
		for _, m := range s.Legal() {
			if !m.IsDrop() {
				seen[[2]Square{m.From, m.To}] = true
			}
		}
		return len(seen)
	}
	for g := range 10 {
		rng := rand.New(rand.NewSource(int64(g)))
		s := NewGame(DefaultStones, DefaultMoveLimit)
		for s.Result() == Ongoing {
			before := s.board
			turn := s.turn
			for _, c := range []Color{Black, White} {
				if got, want := s.Mobility(c), targets(*s, c); got != want {
					t.Fatalf("game %d ply %d: Mobility(%v) = %d, want %d", g, s.Ply(), c, got, want)
				}
			}
			if s.board != before || s.turn != turn {
				t.Fatal("Mobility changed the state")
			}
			legal := s.Legal()
			if err := s.Apply(legal[rng.Intn(len(legal))]); err != nil {
				t.Fatal(err)
			}
		}
		if got := s.Mobility(Black); got != 0 {
			t.Errorf("Mobility after the end = %d, want 0", got)
		}
	}
}
