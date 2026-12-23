package main

import (
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"shogello/client"
	"shogello/engine"
	"shogello/server"
)

// unreachable is a URL that refuses connections, so that a run that dials it
// fails with exit code 1.
const unreachable = "ws://127.0.0.1:1/ws"

func TestRunExitCodes(t *testing.T) {
	cases := []struct {
		args []string
		code int
	}{
		{[]string{"-url", unreachable, "-games", "0"}, 2},
		{[]string{"-url", unreachable, "-games", "-1"}, 2},
		{[]string{"-url", unreachable, "-games", "x"}, 2},
		{[]string{"-url", unreachable, "-nothing"}, 2},
		{[]string{"-h"}, 0},
		{[]string{"-url", unreachable}, 1},
	}
	for _, c := range cases {
		var out, errOut strings.Builder
		if code := run(c.args, &out, &errOut); code != c.code {
			t.Errorf("%v: exit %d, want %d: %s", c.args, code, c.code, errOut.String())
		}
		if errOut.Len() == 0 {
			t.Errorf("%v: nothing on stderr", c.args)
		}
	}
}

func TestResultLine(t *testing.T) {
	cases := []struct {
		result engine.Result
		want   string
	}{
		{engine.BlackWin, "game 1: black wins (r) k.kifu"},
		{engine.WhiteWin, "game 1: white wins (r) k.kifu"},
		{engine.Draw, "game 1: draw (r) k.kifu"},
	}
	for _, c := range cases {
		got := resultLine(1, client.GameResult{Result: c.result, Reason: "r", KifuPath: "k.kifu"})
		if got != c.want {
			t.Errorf("%v: %q, want %q", c.result, got, c.want)
		}
	}
}

func TestRunPlaysAgainstServer(t *testing.T) {
	// A game of one move cannot capture a king, so it is always a draw.
	srv := server.New(server.Config{DataDir: t.TempDir(), Stones: 10, MoveLimit: 1, MoveTimeout: 5 * time.Second})
	hs := httptest.NewServer(srv.Handler())
	defer hs.Close()
	defer srv.Wait()
	url := "ws" + strings.TrimPrefix(hs.URL, "http") + "/ws"

	var wg sync.WaitGroup
	var codes [2]int
	var outs, errOuts [2]strings.Builder
	for i, name := range []string{"a", "b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = run([]string{"-url", url, "-name", name}, &outs[i], &errOuts[i])
		}()
	}
	wg.Wait()

	for i := range codes {
		if codes[i] != 0 {
			t.Errorf("player %d: exit %d: %s", i, codes[i], errOuts[i].String())
		}
		if want := "game 1: draw (move_limit) "; !strings.HasPrefix(outs[i].String(), want) {
			t.Errorf("player %d: output %q, want prefix %q", i, outs[i].String(), want)
		}
	}
}
