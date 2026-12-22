package client

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"shogello/engine"
	"shogello/proto"
)

// deadlineAgent waits for its deadline, then answers with a legal move after delay.
type deadlineAgent struct {
	delay time.Duration
	inner Agent
}

func (a deadlineAgent) Choose(ctx context.Context, s *engine.State, legal []engine.Move) (engine.Move, error) {
	<-ctx.Done()
	time.Sleep(a.delay)
	return a.inner.Choose(ctx, s, legal)
}

// hungAgent ignores its context and does not answer until release is closed.
type hungAgent struct{ release chan struct{} }

func (a hungAgent) Choose(_ context.Context, _ *engine.State, legal []engine.Move) (engine.Move, error) {
	<-a.release
	return legal[0], nil
}

// The tests below run in a synctest bubble: time is fake, so the delays after
// the deadline are exact however loaded the machine is.

func TestPlayAcceptsMoveWithinGrace(t *testing.T) {
	for _, delay := range []time.Duration{0, 99 * time.Millisecond} {
		synctest.Test(t, func(t *testing.T) {
			opt := testOptions()
			opt.MoveLimit = 4
			opt.MoveTimeout = 20 * time.Millisecond
			black := deadlineAgent{delay: delay, inner: NewRandomAgent(1)}
			white := deadlineAgent{delay: delay, inner: NewRandomAgent(2)}
			res, err := Play(black, white, opt)
			if err != nil {
				t.Fatalf("%v: %v", delay, err)
			}
			if res.Reason == proto.ReasonTimeout || len(res.Moves) != 4 {
				t.Errorf("%v: result = %+v, want all 4 moves and no timeout", delay, res)
			}
		})
	}
}

func TestPlayMoveAfterGraceLosesOnTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		opt := testOptions()
		opt.MoveTimeout = 20 * time.Millisecond
		late := deadlineAgent{delay: 101 * time.Millisecond, inner: NewRandomAgent(1)}
		res, err := Play(late, NewRandomAgent(2), opt)
		if err != nil {
			t.Fatal(err)
		}
		if res.Result != engine.WhiteWin || res.Reason != proto.ReasonTimeout || len(res.Moves) != 0 {
			t.Errorf("result = %+v, want white wins by timeout on move 1", res)
		}
	})
}

// overlapAgent is deadlineAgent that records whether Choose was called while an
// earlier call was still running.
type overlapAgent struct {
	deadlineAgent
	busy, overlapped atomic.Bool
}

func (a *overlapAgent) Choose(ctx context.Context, s *engine.State, legal []engine.Move) (engine.Move, error) {
	if !a.busy.CompareAndSwap(false, true) {
		a.overlapped.Store(true)
	}
	defer a.busy.Store(false)
	return a.deadlineAgent.Choose(ctx, s, legal)
}

func TestMatchNeverOverlapsLateAgent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		late := &overlapAgent{deadlineAgent: deadlineAgent{delay: 500 * time.Millisecond, inner: NewRandomAgent(1)}}
		opt := testOptions()
		opt.MoveTimeout = 20 * time.Millisecond
		var reasons []string
		opt.OnGame = func(g MatchGame) error {
			reasons = append(reasons, g.Result.Reason)
			return nil
		}
		// The opponent answers at once, so the next game asks the late agent
		// again right away.
		sum, err := Match(late, NewRandomAgent(2), 4, opt)
		if err != nil {
			t.Fatal(err)
		}
		if sum != (Summary{BWins: 4, ATimeouts: 4}) {
			t.Errorf("summary = %+v, want the late agent to lose all 4 games", sum)
		}
		want := slices.Repeat([]string{proto.ReasonTimeout}, 4)
		if !slices.Equal(reasons, want) {
			t.Errorf("reasons = %q, want %q", reasons, want)
		}
		if late.overlapped.Load() {
			t.Error("Choose was called while an earlier call was still running")
		}
	})
}

func TestPlayFailsWhenAgentNeverReturns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)
		opt := testOptions()
		opt.MoveTimeout = 20 * time.Millisecond
		opt.stuckLimit = 50 * time.Millisecond
		start := time.Now()
		res, err := Play(hungAgent{release: release}, NewRandomAgent(2), opt)
		if err == nil {
			t.Fatalf("result = %+v, want an error", res)
		}
		if got, want := time.Since(start), opt.MoveTimeout+moveGrace+opt.stuckLimit; got != want {
			t.Errorf("Play returned after %v, want %v", got, want)
		}
	})
}
