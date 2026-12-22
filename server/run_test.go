package server

import (
	"context"
	"math/rand"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	sdk "shogello/client"
	"shogello/engine"
	"shogello/kifu"
	"shogello/proto"
)

type runResult struct {
	results []sdk.GameResult
	err     error
}

// startRun plays one game with sdk.Run in the background.
func startRun(ts *testServer, name string, seed int64) <-chan runResult {
	ch := make(chan runResult, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := sdk.Run(ctx, ts.url, name, sdk.NewRandomAgent(seed), 1)
		ch <- runResult{res, err}
	}()
	return ch
}

func waitRun(t *testing.T, ch <-chan runResult) sdk.GameResult {
	t.Helper()
	r := <-ch
	if r.err != nil || len(r.results) != 1 {
		t.Fatalf("Run = %+v, %v", r.results, r.err)
	}
	return r.results[0]
}

func TestRunReturnsMoves(t *testing.T) {
	ts := newTestServer(t)
	chA, chB := startRun(ts, "alpha", 1), startRun(ts, "beta", 2)
	a, b := waitRun(t, chA), waitRun(t, chB)

	if len(a.Moves) == 0 || !slices.Equal(a.Moves, b.Moves) {
		t.Fatalf("moves differ or are empty:\n%v\n%v", a.Moves, b.Moves)
	}
	data, err := os.ReadFile(a.KifuPath)
	if err != nil {
		t.Fatal(err)
	}
	_, h, _, err := kifu.Parse(string(data))
	if err != nil {
		t.Fatalf("saved kifu does not parse: %v", err)
	}
	if want := kifu.Write(h, a.Moves, a.Result); string(data) != want {
		t.Errorf("saved kifu does not match Moves:\n%s\n---\n%s", data, want)
	}
}

func TestIllegalMoveIsNotInMoves(t *testing.T) {
	ts := newTestServer(t)
	raw := ts.dial(t, "raw")
	raw.send(proto.Queue{})
	ch := startRun(ts, "sdk", 1)
	if m, ok := raw.recv().(proto.Matched); !ok {
		t.Fatalf("expected matched, got %+v", m)
	}

	// Play legally until at least one move is on record, then send an illegal one.
	rng := rand.New(rand.NewSource(2))
	var played []string
	for {
		turn := raw.recvTurn()
		if len(turn.Moves) > 0 {
			played = turn.Moves
			raw.send(proto.MoveMsg{Game: turn.Game, Move: "１一歩(11)"})
			break
		}
		raw.send(proto.MoveMsg{Game: turn.Game, Move: turn.Legal[rng.Intn(len(turn.Legal))]})
	}

	end := raw.recvEnd()
	res := waitRun(t, ch)
	if end.Reason != proto.ReasonIllegalMove || res.Reason != proto.ReasonIllegalMove {
		t.Fatalf("reason = %q / %q, want illegal_move", end.Reason, res.Reason)
	}
	if !slices.Equal(end.Moves, played) || !slices.Equal(res.Moves, played) {
		t.Errorf("end.moves = %v, Run moves = %v, want %v", end.Moves, res.Moves, played)
	}
}

// gatedAgent reports its first turn on thinking and then waits for release.
type gatedAgent struct {
	sdk.Agent
	once              sync.Once
	thinking, release chan struct{}
}

func (a *gatedAgent) Choose(ctx context.Context, s *engine.State, legal []engine.Move) (engine.Move, error) {
	a.once.Do(func() {
		close(a.thinking)
		<-a.release
	})
	return a.Agent.Choose(ctx, s, legal)
}

func TestRunGoesOnAfterMoveForEndedGame(t *testing.T) {
	ts := newTestServer(t)
	agent := &gatedAgent{Agent: sdk.NewRandomAgent(1), thinking: make(chan struct{}), release: make(chan struct{})}
	first := ts.dial(t, "first")
	first.send(proto.Queue{})

	ch := make(chan runResult, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, err := sdk.Run(ctx, ts.url, "sdk", agent, 2)
		ch <- runResult{res, err}
	}()

	m, ok := first.recv().(proto.Matched)
	if !ok {
		t.Fatalf("expected matched, got %+v", m)
	}
	if m.Color == proto.ColorBlack {
		turn := first.recvTurn()
		first.send(proto.MoveMsg{Game: turn.Game, Move: turn.Legal[0]})
	}
	// The opponent leaves while the agent is thinking: its move arrives after the game.
	select {
	case <-agent.thinking:
	case <-time.After(5 * time.Second):
		t.Fatal("the agent got no turn")
	}
	_ = first.ws.CloseNow()
	ts.Wait()
	close(agent.release)

	second := ts.dial(t, "second")
	second.send(proto.Queue{})
	for playing := true; playing; {
		switch msg := second.recv().(type) {
		case proto.Matched:
		case proto.Turn:
			second.send(proto.MoveMsg{Game: msg.Game, Move: msg.Legal[0]})
		case proto.End:
			playing = false
		default:
			t.Fatalf("unexpected %+v", msg)
		}
	}

	r := <-ch
	if r.err != nil || len(r.results) != 2 {
		t.Fatalf("Run = %+v, %v", r.results, r.err)
	}
	if r.results[0].Reason != proto.ReasonDisconnect {
		t.Errorf("first game ended by %q, want disconnect", r.results[0].Reason)
	}
}
