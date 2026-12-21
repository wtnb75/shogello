package server

import (
	"context"
	"math/rand"
	"os"
	"slices"
	"testing"
	"time"

	sdk "shogello/client"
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
