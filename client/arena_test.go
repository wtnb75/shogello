package client

import (
	"errors"
	"testing"
)

func TestMatchCallsOnGame(t *testing.T) {
	runs := map[string]func(opt Options) (Summary, error){
		"Match": func(opt Options) (Summary, error) {
			return Match(NewRandomAgent(1), NewRandomAgent(2), 3, opt)
		},
		"MatchSPRT": func(opt Options) (Summary, error) {
			res, err := MatchSPRT(NewRandomAgent(1), NewRandomAgent(2), testSPRT(3), opt)
			return res.Summary, err
		},
	}
	for name, run := range runs {
		var games []MatchGame
		opt := testOptions()
		opt.OnGame = func(g MatchGame) error {
			games = append(games, g)
			return nil
		}
		sum, err := run(opt)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(games) != 3 || sum.Games() != 3 {
			t.Fatalf("%s: %d calls for %d games, want 3", name, len(games), sum.Games())
		}
		for i, g := range games {
			if g.Number != i+1 || g.ABlack != (i%2 == 0) || len(g.Result.Moves) == 0 {
				t.Errorf("%s: game %d = number %d, A black %v, %d moves", name, i+1, g.Number, g.ABlack, len(g.Result.Moves))
			}
		}

		// An error from the callback stops the match.
		fail := errors.New("boom")
		calls := 0
		opt.OnGame = func(MatchGame) error { calls++; return fail }
		if _, err := run(opt); !errors.Is(err, fail) || calls != 1 {
			t.Errorf("%s: err = %v after %d calls, want %v after 1", name, err, calls, fail)
		}
	}
}
