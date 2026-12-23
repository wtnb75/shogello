package mate_test

import (
	"context"
	"slices"
	"testing"

	"shogello/engine"
	"shogello/mate"
)

func TestShortest(t *testing.T) {
	s := replay(t, engine.DefaultMoveLimit, mate3)
	sv := &mate.Solver{MaxNodes: mate.DefaultMaxNodes}
	line := solve(t, sv, s).Moves
	if len(line) != 3 {
		t.Fatalf("mate in 3: line %v", line)
	}

	t.Run("shorter than the given line", func(t *testing.T) {
		before, ply := s.Key(), s.Ply()
		got := sv.Shortest(context.Background(), s, make([]engine.Move, 5))
		if len(got) != 3 {
			t.Fatalf("got %v, want a mate in 3 plies", got)
		}
		checkLine(t, s, got)
		if s.Key() != before || s.Ply() != ply {
			t.Fatal("Shortest changed the state")
		}
	})
	t.Run("nothing shorter", func(t *testing.T) {
		if got := sv.Shortest(context.Background(), s, line); !slices.Equal(got, line) {
			t.Errorf("got %v, want the given line %v", got, line)
		}
	})
}
