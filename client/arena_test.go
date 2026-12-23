package client

import (
	"context"
	"errors"
	"testing"
	"time"

	"shogello/engine"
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

// pausingAgent takes 5ms for each move.
type pausingAgent struct{ Agent }

func (a pausingAgent) Choose(ctx context.Context, s *engine.State, legal []engine.Move) (engine.Move, error) {
	time.Sleep(5 * time.Millisecond)
	return a.Agent.Choose(ctx, s, legal)
}

func TestPlayTimesMoves(t *testing.T) {
	first := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit).Legal()[0]
	for _, opening := range [][]engine.Move{nil, {first}} {
		res, err := Play(pausingAgent{NewRandomAgent(1)}, pausingAgent{NewRandomAgent(2)}, Options{Opening: opening})
		if err != nil {
			t.Fatal(err)
		}
		for c := range res.Asked {
			if res.Asked[c] == 0 || res.Elapsed[c] < time.Duration(res.Asked[c])*5*time.Millisecond {
				t.Errorf("color %d: %d moves in %v", c, res.Asked[c], res.Elapsed[c])
			}
		}
		if got, want := res.Asked[0]+res.Asked[1], len(res.Moves)-len(opening); got != want {
			t.Errorf("opening of %d: %d moves timed, want %d", len(opening), got, want)
		}
	}
}
