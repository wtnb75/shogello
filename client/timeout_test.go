package client

import (
	"context"
	"testing"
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

func TestPlayAcceptsMoveReturnedAtDeadline(t *testing.T) {
	opt := testOptions()
	opt.MoveLimit = 4
	opt.MoveTimeout = 20 * time.Millisecond
	res, err := Play(deadlineAgent{inner: NewRandomAgent(1)}, deadlineAgent{inner: NewRandomAgent(2)}, opt)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reason == proto.ReasonTimeout || len(res.Moves) != 4 {
		t.Errorf("result = %+v, want all 4 moves and no timeout", res)
	}
}

func TestPlayMoveAfterGraceLosesOnTime(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	agents := map[string]Agent{
		"late":  deadlineAgent{delay: 300 * time.Millisecond, inner: NewRandomAgent(1)},
		"never": hungAgent{release: release},
	}
	for name, agent := range agents {
		opt := testOptions()
		opt.MoveTimeout = 20 * time.Millisecond
		res, err := Play(agent, NewRandomAgent(2), opt)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if res.Result != engine.WhiteWin || res.Reason != proto.ReasonTimeout || len(res.Moves) != 0 {
			t.Errorf("%s: result = %+v, want white wins by timeout on move 1", name, res)
		}
	}
}
