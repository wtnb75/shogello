package client

import (
	"context"
	"fmt"
	"slices"
	"time"

	"shogello/engine"
	"shogello/proto"
)

// GameResult is the outcome of one game. Moves is set by Play and Run (kifu
// notation, no move numbers; Run takes it from the server, so it is empty with a
// server that does not send it); Game and KifuPath are set by Run (the kifu path
// is on the server).
type GameResult struct {
	Result   engine.Result
	Reason   string
	Moves    []string
	Game     string
	KifuPath string
}

// Options are the local game settings. Zero or negative Stones and MoveLimit take
// the defaults (10 and 100). A zero MoveTimeout means no time limit.
type Options struct {
	Stones      int
	MoveLimit   int
	MoveTimeout time.Duration
	// OnGame, if set, is called by Match and MatchSPRT after each game, in
	// order. An error stops the match. Play ignores it.
	OnGame func(MatchGame) error
}

// MatchGame is one finished game of a match.
type MatchGame struct {
	Number int  // from 1
	ABlack bool // agent a moved first
	Result GameResult
}

func (o Options) withDefaults() Options {
	if o.Stones <= 0 {
		o.Stones = engine.DefaultStones
	}
	if o.MoveLimit <= 0 {
		o.MoveLimit = engine.DefaultMoveLimit
	}
	return o
}

type choice struct {
	move engine.Move
	err  error
}

// choose asks the agent for a move. timedOut is true if the time was up.
func choose(agent Agent, s *engine.State, legal []engine.Move, timeout time.Duration) (m engine.Move, timedOut bool, err error) {
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	ch := make(chan choice, 1)
	go func() {
		mv, err := agent.Choose(ctx, s.Clone(), slices.Clone(legal))
		ch <- choice{mv, err}
	}()
	select {
	case c := <-ch:
		if ctx.Err() != nil {
			return engine.Move{}, true, nil
		}
		return c.move, false, c.err
	case <-ctx.Done():
		return engine.Move{}, true, nil
	}
}

func loss(c engine.Color, reason string, moves []string) GameResult {
	r := engine.WhiteWin
	if c == engine.White {
		r = engine.BlackWin
	}
	return GameResult{Result: r, Reason: reason, Moves: moves}
}

// Play plays one game between two agents in this process, without a server.
// An agent that runs out of time or plays an illegal move loses; an agent that
// returns an error makes Play fail.
func Play(black, white Agent, opt Options) (GameResult, error) {
	opt = opt.withDefaults()
	s := engine.NewGame(opt.Stones, opt.MoveLimit)
	agents := [2]Agent{black, white}
	var moves []string
	for s.Result() == engine.Ongoing {
		turn := s.Turn()
		legal := s.Legal()
		m, timedOut, err := choose(agents[turn], s, legal, opt.MoveTimeout)
		switch {
		case err != nil:
			return GameResult{}, fmt.Errorf("%s agent: %w", turn, err)
		case timedOut:
			return loss(turn, proto.ReasonTimeout, moves), nil
		case !slices.Contains(legal, m):
			return loss(turn, proto.ReasonIllegalMove, moves), nil
		}
		text, err := s.FormatMove(m)
		if err != nil {
			return GameResult{}, err
		}
		if err := s.Apply(m); err != nil {
			return GameResult{}, err
		}
		moves = append(moves, text)
	}
	return GameResult{Result: s.Result(), Reason: proto.ReasonName(s.EndReason()), Moves: moves}, nil
}

// Summary counts the wins of agent A and agent B in a Match.
type Summary struct{ AWins, BWins, Draws int }

// Match plays games games between a and b, swapping colors every game (a is black
// in the first game), and counts the results.
func Match(a, b Agent, games int, opt Options) (Summary, error) {
	var sum Summary
	for i := 0; i < games; i++ {
		if err := playMatchGame(a, b, i, opt, &sum); err != nil {
			return sum, err
		}
	}
	return sum, nil
}

// playMatchGame plays game i (from 0) of a match, a moving first in even games,
// adds its result to sum and reports it to opt.OnGame.
func playMatchGame(a, b Agent, i int, opt Options, sum *Summary) error {
	aBlack := i%2 == 0
	black, white := a, b
	if !aBlack {
		black, white = b, a
	}
	res, err := Play(black, white, opt)
	if err != nil {
		return fmt.Errorf("game %d: %w", i+1, err)
	}
	switch {
	case res.Result == engine.Draw:
		sum.Draws++
	case (res.Result == engine.BlackWin) == aBlack:
		sum.AWins++
	default:
		sum.BWins++
	}
	if opt.OnGame != nil {
		if err := opt.OnGame(MatchGame{Number: i + 1, ABlack: aBlack, Result: res}); err != nil {
			return fmt.Errorf("game %d: %w", i+1, err)
		}
	}
	return nil
}
