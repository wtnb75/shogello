package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"shogello/client"
	"shogello/engine"
)

// timeoutAgent gives up when its time is up.
type timeoutAgent struct{}

func (timeoutAgent) Choose(ctx context.Context, _ *engine.State, _ []engine.Move) (engine.Move, error) {
	<-ctx.Done()
	return engine.Move{}, ctx.Err()
}

// illegalAgent answers with a move that is never legal.
type illegalAgent struct{}

func (illegalAgent) Choose(context.Context, *engine.State, []engine.Move) (engine.Move, error) {
	return engine.Move{}, nil
}

func TestRunReportsLossReasons(t *testing.T) {
	agents["timeout"] = func(int64) client.Agent { return timeoutAgent{} }
	agents["illegal"] = func(int64) client.Agent { return illegalAgent{} }
	t.Cleanup(func() { delete(agents, "timeout"); delete(agents, "illegal") })

	openings := filepath.Join(t.TempDir(), "openings.txt")
	if err := os.WriteFile(openings, []byte("７六歩(77)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range [][]string{
		{"--games", "2"},
		{"--max-games", "2"},
		{"--openings", openings},
	} {
		dir := t.TempDir()
		args := append([]string{"--a", "timeout", "--b", "illegal", "--move-timeout", "1s", "--kifu-dir", dir}, mode...)
		var out string
		// The time of a move is fake in the bubble, so nothing really waits.
		synctest.Test(t, func(t *testing.T) { out = runOK(t, args...) })

		// Each agent is black once and the one that is asked first loses.
		want := "(of 2)\ntimeout losses: A 1, B 0\nillegal move losses: A 0, B 1\n"
		if !strings.Contains(out, want) {
			t.Errorf("%v: output lacks %q:\n%s", mode, want, out)
		}
		var reasons []string
		for _, f := range kifuFiles(t, dir) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(data), "\n")
			reasons = append(reasons, lines[len(lines)-1])
		}
		got := strings.Join(reasons, ",")
		// With an opening of one move, white is asked first.
		wantReasons := "# 理由：時間切れ,# 理由：反則"
		if mode[0] == "--openings" {
			wantReasons = "# 理由：反則,# 理由：時間切れ"
		}
		if got != wantReasons {
			t.Errorf("%v: reason lines %q, want %q", mode, got, wantReasons)
		}
		if v := runOK(t, "--verify", dir); !strings.Contains(v, "2 files, 0 bad") {
			t.Errorf("%v: verify: %s", mode, v)
		}
	}
}

func TestReportLossReasons(t *testing.T) {
	const head = "A: x, B: y\nA wins 1, B wins 1, draws 0 (of 2)\n"
	const tail = "A score 50.0% (95% CI 9.5% - 90.5%), Elo diff +0.0\n"
	for _, c := range []struct {
		sum   client.Summary
		lines string
	}{
		{client.Summary{AWins: 1, BWins: 1}, ""},
		{client.Summary{AWins: 1, BWins: 1, BTimeouts: 1}, "timeout losses: A 0, B 1\n"},
		{client.Summary{AWins: 1, BWins: 1, AIllegal: 1}, "illegal move losses: A 1, B 0\n"},
	} {
		var out strings.Builder
		report(&out, "x", "y", c.sum)
		if want := head + c.lines + tail; out.String() != want {
			t.Errorf("%+v: got\n%s\nwant\n%s", c.sum, out.String(), want)
		}
	}
}
