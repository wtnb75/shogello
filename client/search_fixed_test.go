package client

import (
	"context"
	"testing"

	"shogello/engine"
)

// The moves, values and node counts of a search to a fixed depth with seed 1,
// recorded before the move generation was made faster: a change of speed must
// not change any of them.
func TestAlphaBetaSearchIsUnchanged(t *testing.T) {
	all := benchPositions()
	for _, want := range []struct {
		depth, position int
		move            engine.Move
		value, nodes    int
	}{
		{4, 0, engine.Move{From: 61, To: 52}, -4, 3396},
		{4, 1, engine.Move{From: -1, To: 50}, -766, 2307},
		{4, 2, engine.Move{From: 56, To: 47}, -8, 2485},
		{4, 3, engine.Move{From: 62, To: 53}, -10, 4856},
		{4, 4, engine.Move{From: 56, To: 37}, 152, 1754},
		{4, 5, engine.Move{From: 53, To: 44}, 12, 2725},
		{4, 6, engine.Move{From: 56, To: 47}, -120, 3380},
		{4, 7, engine.Move{From: -1, To: 8}, 196, 2555},
		{5, 0, engine.Move{From: 61, To: 52}, 242, 9024},
		{5, 1, engine.Move{From: -1, To: 42}, -414, 10437},
		{5, 2, engine.Move{From: 56, To: 47}, 150, 8346},
		{5, 3, engine.Move{From: 62, To: 53}, 152, 9697},
		{5, 4, engine.Move{From: -1, To: 36}, 382, 9654},
		{5, 5, engine.Move{From: 53, To: 44}, 418, 8822},
		{5, 6, engine.Move{From: 56, To: 47}, 102, 7723},
		{5, 7, engine.Move{From: -1, To: 8}, 500, 6478},
	} {
		a := NewAlphaBetaAgent(1)
		a.MaxDepth = want.depth
		a.Features.Quiescence = false                                                // added later; it changes what is searched
		a.Weights = EvalWeights{Piece: 100, KingDanger: 150, Stone: 50, Mobility: 2} // those of that time
		c := &countingContext{Context: context.Background(), limit: 1 << 30}
		s := all[want.position]
		move, value := a.search(c, s, s.Legal())
		if move != want.move || value != want.value || c.calls != want.nodes {
			t.Errorf("depth %d, position %d: %+v, value %d, %d nodes; want %+v, %d, %d",
				want.depth, want.position, move, value, c.calls, want.move, want.value, want.nodes)
		}
	}
}
