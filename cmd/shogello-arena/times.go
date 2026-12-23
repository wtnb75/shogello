package main

import (
	"io"
	"time"

	"shogello/client"
	"shogello/engine"
)

// moveTimes adds up the time the two agents of a match took for their moves.
type moveTimes struct {
	spent [2]time.Duration // of A and of B
	asked [2]int
}

// count returns a callback that adds up each game and then calls next, if set.
func (t *moveTimes) count(next func(client.MatchGame) error) func(client.MatchGame) error {
	return func(g client.MatchGame) error {
		a := engine.White
		if g.ABlack {
			a = engine.Black
		}
		for i, c := range []engine.Color{a, a.Opp()} {
			t.spent[i] += g.Result.Elapsed[c]
			t.asked[i] += g.Result.Asked[c]
		}
		if next == nil {
			return nil
		}
		return next(g)
	}
}

func (t *moveTimes) report(w io.Writer) {
	perMove := func(i int) float64 {
		return float64(t.spent[i]) / float64(max(t.asked[i], 1)) / float64(time.Millisecond)
	}
	printf(w, "time per move: A %.1fms, B %.1fms\n", perMove(0), perMove(1))
}
