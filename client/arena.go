package client

import (
	"context"
	"errors"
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
	// Elapsed and Asked are the time the agents took and the number of moves
	// they were asked for, indexed by engine.Color. Only Play sets them; the
	// moves of an opening are not counted.
	Elapsed [2]time.Duration
	Asked   [2]int
}

// Options are the local game settings. Zero or negative Stones and MoveLimit take
// the defaults (10 and 100). A zero or negative MoveTimeout means no time limit;
// otherwise it is the deadline of the ctx given to the agents, and a move returned
// up to 100ms after it still counts. An agent that is out of time is given up to
// 5s more to return before the next move or game.
type Options struct {
	Stones      int
	MoveLimit   int
	MoveTimeout time.Duration
	// Opening is played from the initial position before the agents choose. Its
	// moves are the first ones of GameResult.Moves. MatchOpenings sets it itself.
	Opening []engine.Move
	// OnGame, if set, is called by Match, MatchOpenings and MatchSPRT after each
	// game, in order. An error stops the match. Play ignores it.
	OnGame func(MatchGame) error

	// stuckLimit is how long Play waits for a Choose that is out of time to
	// return. Zero takes defaultStuckLimit; only tests set it.
	stuckLimit time.Duration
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
	if o.stuckLimit <= 0 {
		o.stuckLimit = defaultStuckLimit
	}
	return o
}

// moveGrace is how long after the deadline of a move a returned move still
// counts, so that an agent which searches until its ctx ends does not lose on time.
const moveGrace = 100 * time.Millisecond

// defaultStuckLimit is how much longer, after the deadline and moveGrace, an
// agent may take to return before the game fails.
const defaultStuckLimit = 5 * time.Second

type choice struct {
	move engine.Move
	err  error
	at   time.Time // when Choose returned
}

// choose asks the agent for a move. timedOut is true if the time was up: no move
// came within moveGrace after the deadline, or the agent gave up with an error at
// or after the deadline.
//
// Choose has returned whenever err is nil, so that the next call to the same
// agent never runs beside it: an agent that is out of time is waited for, up to
// stuckLimit, and err is set if it still has not returned.
func choose(agent Agent, s *engine.State, legal []engine.Move, timeout, stuckLimit time.Duration) (m engine.Move, timedOut bool, err error) {
	ctx := context.Background()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	ch := make(chan choice, 1)
	go func() {
		mv, err := agent.Choose(ctx, s.Clone(), slices.Clone(legal))
		ch <- choice{mv, err, time.Now()}
	}()
	var c choice
	select {
	case c = <-ch:
	case <-ctx.Done():
		grace := time.NewTimer(moveGrace)
		defer grace.Stop()
		select {
		case c = <-ch:
		case <-grace.C:
			// Wait for the call to end. The time of the answer decides below,
			// so a late move is dropped.
			stuck := time.NewTimer(stuckLimit)
			defer stuck.Stop()
			select {
			case c = <-ch:
			case <-stuck.C:
				select {
				case c = <-ch: // both were ready: the call has ended
				default:
					return engine.Move{}, false, fmt.Errorf("Choose did not return within %v after its time was up", stuckLimit)
				}
			}
		}
	}
	// Judge by the time of the answer: select picks at random when both are ready.
	if deadline, ok := ctx.Deadline(); ok {
		if c.at.Sub(deadline) > moveGrace || (c.err != nil && !c.at.Before(deadline)) {
			return engine.Move{}, true, nil
		}
	}
	return c.move, false, c.err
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
// returns an error makes Play fail, and so does an opening that is not legal or
// leaves no game to play. Play also fails if an agent does not return within 5s
// after it ran out of time; that call is still running, so do not use the agent
// again.
func Play(black, white Agent, opt Options) (GameResult, error) {
	opt = opt.withDefaults()
	s := engine.NewGame(opt.Stones, opt.MoveLimit)
	agents := [2]Agent{black, white}
	moves, err := playOpening(s, opt.Opening)
	if err != nil {
		return GameResult{}, err
	}
	var elapsed [2]time.Duration
	var asked [2]int
	timed := func(r GameResult) GameResult {
		r.Elapsed, r.Asked = elapsed, asked
		return r
	}
	for s.Result() == engine.Ongoing {
		turn := s.Turn()
		legal := s.Legal()
		start := time.Now()
		m, timedOut, err := choose(agents[turn], s, legal, opt.MoveTimeout, opt.stuckLimit)
		elapsed[turn] += time.Since(start)
		asked[turn]++
		switch {
		case err != nil:
			return GameResult{}, fmt.Errorf("%s agent: %w", turn, err)
		case timedOut:
			return timed(loss(turn, proto.ReasonTimeout, moves)), nil
		case !slices.Contains(legal, m):
			return timed(loss(turn, proto.ReasonIllegalMove, moves)), nil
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
	return timed(GameResult{Result: s.Result(), Reason: proto.ReasonName(s.EndReason()), Moves: moves}), nil
}

// playOpening applies the moves of an opening to s and returns their texts.
func playOpening(s *engine.State, opening []engine.Move) ([]string, error) {
	var texts []string
	for i, m := range opening {
		text, err := s.FormatMove(m)
		if err == nil {
			err = s.Apply(m)
		}
		if err != nil {
			return nil, fmt.Errorf("opening move %d: %w", i+1, err)
		}
		texts = append(texts, text)
	}
	if len(opening) > 0 && s.Result() != engine.Ongoing {
		return nil, errors.New("the opening ends the game")
	}
	return texts, nil
}

// Summary counts the wins of agent A and agent B in a Match.
type Summary struct {
	AWins, BWins, Draws int
	// The games that A or B lost by running out of time or by an illegal move.
	// They are also counted in the wins of the other one.
	ATimeouts, BTimeouts int
	AIllegal, BIllegal   int
}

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

// MatchOpenings plays two games from each opening, a moving first (black) in the
// first one and b in the second, and counts the results. An opening with an odd
// number of moves leaves white to choose first; a is still black in the first
// game. opt.Opening is ignored. Every opening is checked before the first game.
func MatchOpenings(a, b Agent, openings [][]engine.Move, opt Options) (Summary, error) {
	var sum Summary
	if len(openings) == 0 {
		return sum, errors.New("no openings")
	}
	d := opt.withDefaults()
	for i, o := range openings {
		if _, err := playOpening(engine.NewGame(d.Stones, d.MoveLimit), o); err != nil {
			return sum, fmt.Errorf("opening %d: %w", i+1, err)
		}
	}
	for i := 0; i < 2*len(openings); i++ {
		opt.Opening = openings[i/2]
		if err := playMatchGame(a, b, i, opt, &sum); err != nil {
			return sum, err
		}
	}
	return sum, nil
}

// countFault adds the loss of res to the counts of its reason, if it has any.
func (s *Summary) countFault(res GameResult, aBlack bool) {
	aLost := (res.Result == engine.WhiteWin) == aBlack
	var a, b *int
	switch res.Reason {
	case proto.ReasonTimeout:
		a, b = &s.ATimeouts, &s.BTimeouts
	case proto.ReasonIllegalMove:
		a, b = &s.AIllegal, &s.BIllegal
	default:
		return
	}
	if aLost {
		*a++
	} else {
		*b++
	}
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
	sum.countFault(res, aBlack)
	if opt.OnGame != nil {
		if err := opt.OnGame(MatchGame{Number: i + 1, ABlack: aBlack, Result: res}); err != nil {
			return fmt.Errorf("game %d: %w", i+1, err)
		}
	}
	return nil
}
