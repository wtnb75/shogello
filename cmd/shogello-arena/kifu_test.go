package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"shogello/client"
	"shogello/engine"
	"shogello/kifu"
)

// runOK runs the command and returns its output.
func runOK(t *testing.T, args ...string) string {
	t.Helper()
	var out, errOut strings.Builder
	if code := run(args, &out, &errOut); code != 0 {
		t.Fatalf("%v: exit %d: %s%s", args, code, out.String(), errOut.String())
	}
	return out.String()
}

// kifuFiles returns the .kifu files of dir in name order.
func kifuFiles(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.kifu"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestRunWritesKifu(t *testing.T) {
	// The directory is created if it does not exist.
	dir := filepath.Join(t.TempDir(), "kifu")
	runOK(t, "--games", "4", "--kifu-dir", dir)
	if n := len(kifuFiles(t, dir)); n != 4 {
		t.Fatalf("%d kifu files, want 4", n)
	}
	if out := runOK(t, "--verify", dir); !strings.Contains(out, "4 files, 0 bad") {
		t.Errorf("verify: %s", out)
	}
}

func TestRunWritesKifuForEverySPRTGame(t *testing.T) {
	for _, args := range [][]string{
		{"--max-games", "5"},
		// Stops on a verdict, before the game limit.
		{"--elo0", "-800", "--elo1", "0"},
	} {
		dir := t.TempDir()
		out := runOK(t, append(args, "--kifu-dir", dir)...)
		want := "(of " + strconv.Itoa(len(kifuFiles(t, dir))) + ")"
		if !strings.Contains(out, want) {
			t.Errorf("%v: output lacks %q:\n%s", args, want, out)
		}
	}
}

func TestRunKifuPlayerNames(t *testing.T) {
	dir := t.TempDir()
	runOK(t, "--a", "greedy", "--b", "random", "--games", "4", "--kifu-dir", dir)
	files := kifuFiles(t, dir)
	if len(files) != 4 {
		t.Fatalf("%d kifu files, want 4", len(files))
	}
	// A moves first in the odd games, and the names sort in game order.
	for i, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		_, h, moves, err := kifu.Parse(string(data))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		black, white := "greedy", "random"
		if i%2 == 1 {
			black, white = white, black
		}
		if h.Black != black || h.White != white || len(moves) == 0 {
			t.Errorf("game %d: black %q, white %q, %d moves; want %q, %q", i+1, h.Black, h.White, len(moves), black, white)
		}
		if suffix := "-00000" + strconv.Itoa(i+1) + ".kifu"; !strings.HasSuffix(f, suffix) {
			t.Errorf("game %d: file %s lacks the suffix %s", i+1, f, suffix)
		}
	}
}

// breakingAgent replaces the kifu directory with a file during the first game.
type breakingAgent struct {
	client.Agent
	dir string
}

func (a breakingAgent) Choose(ctx context.Context, s *engine.State, legal []engine.Move) (engine.Move, error) {
	if info, err := os.Stat(a.dir); err == nil && info.IsDir() {
		if err := os.Remove(a.dir); err != nil {
			return engine.Move{}, err
		}
		if err := os.WriteFile(a.dir, nil, 0o600); err != nil {
			return engine.Move{}, err
		}
	}
	return a.Agent.Choose(ctx, s, legal)
}

func TestRunFailsWhenKifuCannotBeWritten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(t.TempDir(), "kifu")
	agents["breaking"] = func(seed int64) client.Agent {
		return breakingAgent{client.NewRandomAgent(seed), broken}
	}
	t.Cleanup(func() { delete(agents, "breaking") })

	for _, args := range [][]string{
		// The directory cannot be created.
		{"--games", "2", "--kifu-dir", file},
		// The directory cannot be written after the match started.
		{"--a", "breaking", "--games", "2", "--kifu-dir", broken},
		{"--a", "breaking", "--max-games", "2", "--kifu-dir", broken},
	} {
		_ = os.Remove(broken)
		var out, errOut strings.Builder
		if code := run(args, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "kifu") {
			t.Errorf("%v: exit %d, stderr %q; want a kifu error", args, code, errOut.String())
		}
		if strings.Contains(out.String(), "A wins") {
			t.Errorf("%v: reported a result after the error:\n%s", args, out.String())
		}
	}
}
