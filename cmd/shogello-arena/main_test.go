package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"shogello/client"
	"shogello/engine"
)

func TestRunShowsStrength(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"--games", "4"}, []string{"A: random, B: random\n", "\nA wins ", ", B wins ", ", draws ", "(of 4)", "score", "95% CI", "Elo diff"}},
		{[]string{"--a", "random", "--b", "random", "--max-games", "6"},
			[]string{"(of 6)", "score", "95% CI", "Elo diff", "SPRT", "no verdict"}},
		// A single SPRT flag is enough to run the test.
		{[]string{"--elo0", "-800", "--elo1", "800"}, []string{"SPRT", "accepted"}},
		// Equal agents are far above -800 and far below 800.
		{[]string{"--elo0", "-800", "--elo1", "0"},
			[]string{"H1 accepted: the results favor elo1 = 0 over elo0 = -800"}},
		{[]string{"--elo0", "0", "--elo1", "800"},
			[]string{"H0 accepted: the results favor elo0 = 0 over elo1 = 800"}},
		{[]string{"--alpha", "0.1", "--beta", "0.1", "--max-games", "2"}, []string{"SPRT", "(of 2)", "\ntime per move: A "}},
		{[]string{"--a", "greedy", "--games", "2"}, []string{"A: greedy, B: random\n", "(of 2)", "\ntime per move: A "}},
		{[]string{"--a", "alphabeta", "--b", "greedy", "--games", "2"}, []string{"A: alphabeta, B: greedy\n", "(of 2)"}},
		{[]string{"--a", "mcts", "--b", "random", "--games", "2"}, []string{"A: mcts, B: random\n", "(of 2)"}},
		{[]string{"--move-timeout", "1s", "--games", "2"}, []string{"(of 2)"}},
		{[]string{"--a", "alphabeta:depth=1", "--b", "greedy", "--games", "2"},
			[]string{"A: alphabeta:depth=1, B: greedy\n", "(of 2)"}},
	}
	for _, c := range cases {
		var out, errOut strings.Builder
		if code := run(c.args, &out, &errOut); code != 0 {
			t.Errorf("%v: exit %d: %s", c.args, code, errOut.String())
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(out.String(), w) {
				t.Errorf("%v: output lacks %q:\n%s", c.args, w, out.String())
			}
		}
	}
}

// lateAgent answers well after the grace that follows its deadline, or at once
// if it has no deadline.
type lateAgent struct{}

func (lateAgent) Choose(ctx context.Context, _ *engine.State, legal []engine.Move) (engine.Move, error) {
	if _, ok := ctx.Deadline(); ok {
		<-ctx.Done()
		time.Sleep(500 * time.Millisecond)
	}
	return legal[0], nil
}

// addAgent makes name select an agent of the test until the test ends.
func addAgent(t *testing.T, name string, newAgent func(int64) client.Agent) {
	parse := parseAgent
	t.Cleanup(func() { parseAgent = parse })
	parseAgent = func(spec string) (func(int64) client.Agent, error) {
		if spec == name {
			return newAgent, nil
		}
		return parse(spec)
	}
}

func TestRunAppliesMoveTimeout(t *testing.T) {
	addAgent(t, "late", func(int64) client.Agent { return lateAgent{} })

	var out, errOut strings.Builder
	args := []string{"--a", "late", "--move-timeout", "200ms", "--games", "2"}
	if code := run(args, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if want := "A wins 0, B wins 2, draws 0 (of 2)"; !strings.Contains(out.String(), want) {
		t.Errorf("output lacks %q:\n%s", want, out.String())
	}
}

func TestRunRejectsBadFlags(t *testing.T) {
	cases := [][]string{
		{"--games", "10", "x", "--max-games", "20"},
		{"--a", "nobody"},
		{"--b", ""},
		{"--a", "alphabeta:nodes=1"},
		{"--elo0", "x"},
		{"--elo1", "NaN"},
		{"--elo0", "10", "--elo1", "5"},
		{"--alpha", "0"},
		{"--beta", "1.5"},
		{"--max-games", "0"},
		{"--max-games", "-1"},
		{"--games", "10", "--max-games", "20"},
		{"--games", "2", "--kifu-dir", ""},
		{"--games", "2", "--move-timeout", "-1s"},
		{"--games", "2", "--move-timeout", "1"},
		{"--gen-openings", filepath.Join(t.TempDir(), "o.txt"), "--move-timeout", "1s"},
	}
	for _, args := range cases {
		var out, errOut strings.Builder
		if code := run(args, &out, &errOut); code != 2 || errOut.Len() == 0 {
			t.Errorf("%v: exit %d, stderr %q; want a usage error", args, code, errOut.String())
		}
	}
}

func TestRunRejectsNonPositiveGames(t *testing.T) {
	for _, games := range []string{"0", "-1"} {
		var out, errOut strings.Builder
		if code := run([]string{"--games", games}, &out, &errOut); code != 2 {
			t.Errorf("--games %s: exit %d, want 2", games, code)
		}
		for _, w := range []string{"--games must be positive", "Usage of shogello-arena"} {
			if !strings.Contains(errOut.String(), w) {
				t.Errorf("--games %s: stderr lacks %q:\n%s", games, w, errOut.String())
			}
		}
		if out.Len() != 0 {
			t.Errorf("--games %s: stdout %q, want nothing", games, out.String())
		}
	}
}

func TestRunChecksSPRTBeforeWritingKifu(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "kifu")
	var out, errOut strings.Builder
	if code := run([]string{"--alpha", "0", "--kifu-dir", dir}, &out, &errOut); code != 2 {
		t.Errorf("exit %d, want 2: %s", code, errOut.String())
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the kifu directory was made (stat error %v)", err)
	}
}

func TestRunVerify(t *testing.T) {
	const head = "# shogello棋譜 v1\n"
	cases := []struct {
		name string
		file string // content of the only kifu file; empty for no file
		code int
		want []string
	}{
		{"empty directory", "", 1, []string{"0 files, 0 bad"}},
		{"valid file", head + "   1 ７六歩(77)\n   2 ３四歩(33)\n", 0, []string{"1 files, 0 bad"}},
		{"bad file", head + "   1 nonsense\n", 1, []string{"NG ", "1 files, 1 bad"}},
	}
	for _, c := range cases {
		dir := t.TempDir()
		if c.file != "" {
			if err := os.WriteFile(filepath.Join(dir, "game.kifu"), []byte(c.file), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var out, errOut strings.Builder
		if code := run([]string{"--verify", dir}, &out, &errOut); code != c.code {
			t.Errorf("%s: exit %d, want %d: %s%s", c.name, code, c.code, out.String(), errOut.String())
		}
		for _, w := range c.want {
			if !strings.Contains(out.String(), w) {
				t.Errorf("%s: output lacks %q:\n%s", c.name, w, out.String())
			}
		}
	}
}
