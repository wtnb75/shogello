package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"shogello/client"
)

func writeFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "game.kifu")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRun(t *testing.T) {
	var got []model
	start := func(m tea.Model) error {
		got = append(got, m.(reviewModel).model)
		return nil
	}
	path := writeFile(t, flipKifu)
	var stderr strings.Builder
	for _, args := range [][]string{{"replay", path}, {"replay", "--ascii", path}} {
		if code := run(args, &stderr, start); code != 0 {
			t.Fatalf("%v: code %d: %s", args, code, stderr.String())
		}
	}
	if len(got) != 2 || got[0].ascii || !got[1].ascii {
		t.Fatalf("models %v", got)
	}
}

func TestRunReplayAI(t *testing.T) {
	path := writeFile(t, flipKifu)
	for _, tc := range []struct {
		flags []string
		name  string
		agent client.Agent
	}{
		{nil, "alphabeta", &client.AlphaBetaAgent{}},
		{[]string{"--ai", "greedy"}, "greedy", &client.GreedyAgent{}},
		{[]string{"--ai", "random"}, "random", &client.RandomAgent{}},
		{[]string{"--ai", "mcts"}, "mcts", &client.MCTSAgent{}},
	} {
		var got reviewModel
		start := func(m tea.Model) error {
			got = m.(reviewModel)
			return nil
		}
		var stderr strings.Builder
		args := append(append([]string{"replay"}, tc.flags...), path)
		if code := run(args, &stderr, start); code != 0 {
			t.Fatalf("%v: code %d: %s", args, code, stderr.String())
		}
		if got.aiName != tc.name {
			t.Errorf("%v: AI %q, want %q", args, got.aiName, tc.name)
		}
		if a, want := fmt.Sprintf("%T", got.newAgent()), fmt.Sprintf("%T", tc.agent); a != want {
			t.Errorf("%v: agent %s, want %s", args, a, want)
		}
	}
}

func TestRunErrors(t *testing.T) {
	start := func(tea.Model) error {
		t.Error("started")
		return nil
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"illegal move", []string{writeFile(t, "７六歩(77)\n７六歩(77)")}, "line 2 (move 2): "},
		{"unreachable square", []string{writeFile(t, "１ ７五歩(77)")}, `line 1 (move 1): illegal move "７五歩(77)"`},
		{"bad heading", []string{writeFile(t, "# 持ち石:\x1b[2J 手数上限:1")}, "line 1: "},
		{"missing file", []string{filepath.Join(t.TempDir(), "none")}, "none"},
		{"no argument", nil, "usage"},
		{"two files", []string{"a", "b"}, "usage"},
		{"unknown flag", []string{"--nope"}, "nope"},
		{"unknown AI", []string{"--ai", "nope", writeFile(t, flipKifu)}, `unknown AI "nope"`},
	} {
		var stderr strings.Builder
		args := append([]string{"replay"}, tc.args...)
		if code := run(args, &stderr, start); code == 0 {
			t.Errorf("%s: code 0", tc.name)
		}
		if got := stderr.String(); !strings.Contains(got, tc.want) || strings.Contains(got, "\x1b") {
			t.Errorf("%s: stderr %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRunProgramError(t *testing.T) {
	var stderr strings.Builder
	code := run([]string{"replay", writeFile(t, flipKifu)}, &stderr, func(tea.Model) error { return errors.New("no terminal") })
	if code != 1 || !strings.Contains(stderr.String(), "no terminal") {
		t.Fatalf("code %d, stderr %q", code, stderr.String())
	}
}

func TestUsageErrors(t *testing.T) {
	start := func(tea.Model) error {
		t.Error("started")
		return nil
	}
	path := writeFile(t, flipKifu)
	for _, args := range [][]string{
		nil,
		{"nope"},
		{"\x1b[2J"},
		{path},
		{"--ascii", "replay", path},
		{"replay"},
		{"replay", "--ascii"},
		{"replay", path, path},
		{"replay", "--nope", path},
		{"replay", "--ai", "nope", path},
		{"tsume"},
		{"tsume", path, path},
		{"tsume", "--nope", path},
	} {
		var stderr strings.Builder
		if code := run(args, &stderr, start); code != 2 {
			t.Errorf("%q: code %d, want 2", args, code)
		}
		if got := stderr.String(); !strings.Contains(got, "usage: shogello") || strings.Contains(got, "\x1b") {
			t.Errorf("%q: stderr %q", args, got)
		}
	}
}

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"-h"}, {"--help"}, {"help"}, {"replay", "-h"}, {"tsume", "-h"}} {
		var stderr strings.Builder
		if code := run(args, &stderr, nil); code != 0 || !strings.Contains(stderr.String(), "usage: shogello") {
			t.Errorf("%q: code %d, stderr %q", args, code, stderr.String())
		}
	}
}
