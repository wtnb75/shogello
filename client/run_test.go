package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"shogello/engine"
	"shogello/proto"
)

// expect is a step of a scripted server: read one message of the same type as msg.
type expect struct{ msg any }

// scriptedServer serves one connection that follows steps: an expect step reads
// a message, any other step is sent to the client.
func scriptedServer(t *testing.T, steps []any) string {
	t.Helper()
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = ws.CloseNow() }()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for i, step := range steps {
			if want, ok := step.(expect); ok {
				_, data, err := ws.Read(ctx)
				if err != nil {
					t.Errorf("step %d: read: %v", i, err)
					return
				}
				msg, err := proto.Decode(data)
				if err != nil || fmt.Sprintf("%T", msg) != fmt.Sprintf("%T", want.msg) {
					t.Errorf("step %d: got %T (%v), want %T", i, msg, err, want.msg)
					return
				}
				continue
			}
			data, err := proto.Encode(step)
			if err == nil {
				err = ws.Write(ctx, websocket.MessageText, data)
			}
			if err != nil {
				t.Errorf("step %d: write: %v", i, err)
				return
			}
		}
		// Wait for the client to close the connection.
		_, _, _ = ws.Read(ctx)
	}))
	t.Cleanup(hs.Close)
	return "ws" + strings.TrimPrefix(hs.URL, "http")
}

func TestRunServerErrors(t *testing.T) {
	state := engine.NewGame(10, 100)
	var legal []string
	for _, m := range state.Legal() {
		text, err := state.FormatMove(m)
		if err != nil {
			t.Fatal(err)
		}
		legal = append(legal, text)
	}

	matched := func(game string) proto.Matched {
		return proto.Matched{Game: game, Color: proto.ColorBlack, Stones: 10, MoveLimit: 100, MoveTimeoutMs: 5000}
	}
	end := func(game string) proto.End {
		return proto.End{Game: game, Result: proto.ResultWhite, Reason: proto.ReasonTimeout}
	}
	unknown := proto.ErrorMsg{Code: proto.CodeUnknownGame, Message: "no such game: g1"}
	join := []any{expect{proto.Hello{}}, proto.Welcome{}, expect{proto.Queue{}}, matched("g1")}
	moved := append(join[:len(join):len(join)], proto.Turn{Game: "g1", Legal: legal}, expect{proto.MoveMsg{}})

	tests := []struct {
		name    string
		steps   []any
		results int
		code    string // code of the error Run must return, "" for none
	}{
		{
			name: "unknown_game just before end",
			steps: append(moved[:len(moved):len(moved)],
				unknown, end("g1"), expect{proto.Queue{}}, matched("g2"), end("g2")),
			results: 2,
		},
		{
			name: "unknown_game after end",
			steps: append(moved[:len(moved):len(moved)],
				end("g1"), expect{proto.Queue{}}, unknown, matched("g2"), end("g2")),
			results: 2,
		},
		{
			name: "other code during a game",
			steps: append(moved[:len(moved):len(moved)],
				proto.ErrorMsg{Code: proto.CodeNotYourTurn}),
			code: proto.CodeNotYourTurn,
		},
		{
			name: "other code while waiting for matched",
			steps: append(moved[:len(moved):len(moved)],
				end("g1"), expect{proto.Queue{}}, proto.ErrorMsg{Code: proto.CodeBusy}),
			results: 1,
			code:    proto.CodeBusy,
		},
		{
			name:  "unknown_game without a move",
			steps: append(join[:len(join):len(join)], unknown),
			code:  proto.CodeUnknownGame,
		},
		{
			name:  "second unknown_game for one move",
			steps: append(moved[:len(moved):len(moved)], unknown, unknown),
			code:  proto.CodeUnknownGame,
		},
		{
			name: "unknown_game in the next game",
			steps: append(moved[:len(moved):len(moved)],
				end("g1"), expect{proto.Queue{}}, matched("g2"), unknown),
			results: 1,
			code:    proto.CodeUnknownGame,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := scriptedServer(t, tt.steps)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			res, err := Run(ctx, url, "sdk", NewRandomAgent(1), 2)
			switch {
			case tt.code == "" && err != nil:
				t.Fatalf("Run: %v", err)
			case tt.code != "" && (err == nil || !strings.Contains(err.Error(), "server error "+tt.code+":")):
				t.Fatalf("err = %v, want server error %s", err, tt.code)
			}
			if len(res) != tt.results {
				t.Errorf("results = %+v, want %d", res, tt.results)
			}
		})
	}
}

func TestRunRejectsUnusableServerValues(t *testing.T) {
	state := engine.NewGame(10, 1)
	first, err := state.FormatMove(state.Legal()[0])
	if err != nil {
		t.Fatal(err)
	}
	matched := func(stones, moveLimit int) []any {
		return []any{expect{proto.Hello{}}, proto.Welcome{}, expect{proto.Queue{}},
			proto.Matched{Game: "g1", Color: proto.ColorBlack, Stones: stones, MoveLimit: moveLimit, MoveTimeoutMs: 5000}}
	}

	tests := []struct {
		name  string
		steps []any
		want  string
	}{
		{"move limit 0", matched(10, 0), "move limit 0"},
		{"negative move limit", matched(10, -1), "move limit -1"},
		{"negative stones", matched(-1, 100), "stones -1"},
		{
			// The move reaches the move limit, so the position has no legal move.
			name:  "turn without legal moves",
			steps: append(matched(10, 1), proto.Turn{Game: "g1", Moves: []string{first}}),
			want:  "no legal moves",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := scriptedServer(t, tt.steps)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, err := Run(ctx, url, "sdk", NewRandomAgent(1), 1)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}
