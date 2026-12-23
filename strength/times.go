package strength

import (
	"time"

	"shogello/client"
	"shogello/engine"
)

// MoveTimes adds up the time the two agents of a match took for their moves.
// Its zero value is ready to use.
type MoveTimes struct {
	Spent [2]time.Duration // of A and of B
	Asked [2]int
}

// Count returns a callback for client.Options.OnGame that adds up each game and
// then calls next, if set.
func (t *MoveTimes) Count(next func(client.MatchGame) error) func(client.MatchGame) error {
	return func(g client.MatchGame) error {
		a := engine.White
		if g.ABlack {
			a = engine.Black
		}
		for i, c := range []engine.Color{a, a.Opp()} {
			t.Spent[i] += g.Result.Elapsed[c]
			t.Asked[i] += g.Result.Asked[c]
		}
		if next == nil {
			return nil
		}
		return next(g)
	}
}

// Add adds what o has added up.
func (t *MoveTimes) Add(o MoveTimes) {
	for i := range t.Spent {
		t.Spent[i] += o.Spent[i]
		t.Asked[i] += o.Asked[i]
	}
}

// Millis is the average time of a move of A (0) or B (1) in milliseconds.
func (t *MoveTimes) Millis(i int) float64 {
	return float64(t.Spent[i]) / float64(max(t.Asked[i], 1)) / float64(time.Millisecond)
}
