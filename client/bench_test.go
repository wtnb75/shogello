package client

import (
	"context"
	"fmt"
	"testing"

	"shogello/engine"
)

// benchPositions are the positions after 10 and 30 moves of a few random games,
// without those that are won at once (the search does not run on them).
func benchPositions() []*engine.State {
	var all []*engine.State
	for _, s := range positions(4, engine.DefaultMoveLimit) {
		if (s.Ply() == 10 || s.Ply() == 30) && s.WinningMoves() == nil {
			all = append(all, s)
		}
	}
	return all
}

// BenchmarkAlphaBetaSearch searches fixed positions to a fixed depth. nodes/op
// does not change between runs; ns/op is the time to search all the positions.
func BenchmarkAlphaBetaSearch(b *testing.B) {
	all := benchPositions()
	for _, depth := range []int{4, 5} {
		b.Run(fmt.Sprintf("depth=%d", depth), func(b *testing.B) {
			nodes := 0
			for b.Loop() {
				for _, s := range all {
					a := NewAlphaBetaAgent(1)
					a.MaxDepth = depth
					c := &countingContext{Context: context.Background(), limit: 1 << 62}
					a.search(c, s, s.Legal())
					nodes += c.calls
				}
			}
			b.ReportMetric(float64(nodes)/float64(b.N), "nodes/op")
		})
	}
}
