package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"shogello/engine"
	"shogello/kifu"
	"shogello/mate"
)

// Black, to move after these moves, mates in 3 plies, with one first move only.
// transposed reaches the same position in another order.
const (
	mate3      = "７六歩(77) ３二金(41) ７八銀(79) ６二金(61) １六歩(17) ４二金(32) ３三角成(88) ４一玉(51)"
	transposed = "１六歩(17) ３二金(41) ７八銀(79) ６二金(61) ７六歩(77) ４二金(32) ３三角成(88) ４一玉(51)"
)

// several is a game after which white, to move, has two first moves that mate.
const several = "５八飛(28) ４二金(41) ６八飛(58) ７四歩(73) ７八金(69) ５四歩(53) ５八金(49) １四歩(13) ５六歩(57) ７二金(61) ３八銀(39) ３二金(42) ４八金(58) ４二銀(31) ９六歩(97) １三角(22) ２六歩(27) １五歩(14) ５八玉(59) ５七角成(13) ２七銀(38)"

// hidden is a game after which white, to move, mates in 1 with one first move.
// Seeing that no other move mates takes more than one node.
const hidden = "７六歩(77) ２四歩(23) ３三角成(88) ２三石打 ７五歩(76) ９九馬(33) ６八玉(59) ５九石打 ７九玉(68) ６二玉(51) ６八飛(28) ７二銀(71) ３八飛(68) ４四馬(99) ９九石打 １七馬(44) １七香(19) ９九角(22) ７八玉(79) ７九石打 ８九玉(78)"

// longLine is a game after which black, to move, mates in 7 plies, although the
// first line that the solver proves is longer.
const longLine = "７八銀(79) １二香(11) ５八玉(59) ６二玉(51) ４六歩(47) ４四歩(43) ５九金(69) ３二銀(31) ７九角(88) １一角(22) ３八銀(39) ９二香(91) １八飛(28) ５二玉(62) ６八玉(58) ７二金(61) ４八金(49) ４二金(41) ８六歩(87) ４三玉(52) ６九銀(78) ７四歩(73) ５八金(59) ７三桂(81) ４五歩(46) ４六石打 ５五石打 ４六歩(45) ２二石打 ６六石打 ６四石打 ２八石打 ９一石打 ３九石打 ５九石打 ３六石打 ４七石打 ８八石打 ８四石打 ７五石打 ３一石打 ４一石打 ９四石打 ９五石打 ６六歩(67) ６四歩(63) ５四石打 ５六石打 ５二石打 ７六石打 ７二飛(82) ５一石打 ５二飛(72) ６二銀(71) ９六石打 ５四歩(53) ３四石打 ４五石打 ３六歩(37) ５三飛(52) ８二石打 ７三飛(53) ４九銀(38) ３七石打 ３七桂(29) ５三銀(62) ５三歩(54) ７五歩(74) ５三飛成(73) ６三石打 ６二石打 ５五龍(53) ５四石打 ６七石打 ２四石打 ３四玉(43) ６五龍(55) ６一石打 ７四歩(75) ４三銀(32)"

// state is the position after game.
func state(t *testing.T, game string) *engine.State {
	t.Helper()
	s, _, _, err := kifu.Parse(kifu.Write(kifu.Header{Stones: 10, MoveLimit: 100}, strings.Fields(game), engine.Ongoing))
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return s
}

// record writes game, a line of move texts, as a kifu file.
func record(t *testing.T, path string, limit int, game string) {
	t.Helper()
	text := kifu.Write(kifu.Header{Stones: 10, MoveLimit: limit, Black: "x", White: "y"}, strings.Fields(game), engine.Ongoing)
	if _, _, _, err := kifu.Parse(text); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tsume runs the command over the records and returns the problems it wrote.
func tsume(t *testing.T, games []string, args ...string) []problem {
	t.Helper()
	dir := t.TempDir()
	for i, g := range games {
		record(t, filepath.Join(dir, string(rune('a'+i))+".kifu"), 100, g)
	}
	out := filepath.Join(t.TempDir(), "problems.jsonl")
	var stdout, stderr bytes.Buffer
	if code := run(append([]string{"--kifu-dir", dir, "--out", out}, args...), &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	return load(t, out)
}

func load(t *testing.T, path string) []problem {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var problems []problem
	for line := range strings.Lines(string(data)) {
		var p problem
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			t.Fatalf("%q: %v", line, err)
		}
		problems = append(problems, p)
	}
	return problems
}

// replay reads the position of a problem and plays its solution.
func replay(t *testing.T, p problem) (start, end *engine.State) {
	t.Helper()
	start, err := engine.ParsePosition(p.Position)
	if err != nil {
		t.Fatal(err)
	}
	end = start.Clone()
	for _, text := range p.Solution {
		m, err := end.ParseMove(text)
		if err == nil {
			err = end.Apply(m)
		}
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
	}
	return start, end
}

// The position replaces the moves that led to it.
func TestOutputFields(t *testing.T) {
	dir := t.TempDir()
	record(t, filepath.Join(dir, "a.kifu"), 100, mate3)
	out := filepath.Join(t.TempDir(), "problems.jsonl")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--kifu-dir", dir, "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		var fields map[string]any
		if err := json.Unmarshal([]byte(line), &fields); err != nil {
			t.Fatal(err)
		}
		if _, ok := fields["position"].(string); !ok {
			t.Errorf("no position: %s", line)
		}
		if _, ok := fields["moves"]; ok {
			t.Errorf("moves are still written: %s", line)
		}
	}
}

func TestProblems(t *testing.T) {
	problems := tsume(t, []string{mate3})
	if len(problems) == 0 {
		t.Fatal("no problem")
	}
	found := false
	for _, p := range problems {
		start, end := replay(t, p)
		if p.Turn != start.Turn().String() || p.Plies != len(p.Solution) || p.Source != "a.kifu" {
			t.Errorf("%+v", p)
		}
		win := engine.BlackWin
		if start.Turn() == engine.White {
			win = engine.WhiteWin
		}
		if end.Result() != win || end.EndReason() == engine.MoveLimitReached {
			t.Errorf("after the solution of %+v: %v, %v", p, end.Result(), end.EndReason())
		}
		found = found || (p.Plies == 3 && p.Position == state(t, mate3).Position())
	}
	if !found {
		t.Errorf("the mate in 3 is missing: %+v", problems)
	}
}

func TestSeveralFirstMoves(t *testing.T) {
	// The position has two first moves that mate, and nothing else keeps it out.
	s := state(t, several)
	sv := &mate.Solver{MaxNodes: defaultMaxNodes}
	r := sv.Solve(context.Background(), s)
	if r.Verdict != mate.Mate || sv.SolveExcept(context.Background(), s, r.Moves[0]).Verdict != mate.Mate {
		t.Fatalf("the fixture does not have two mates: %v %v", r.Verdict, r.Moves)
	}

	for _, p := range tsume(t, []string{several, mate3}) {
		if p.Position == s.Position() {
			t.Errorf("a position with two first moves: %+v", p)
		}
	}
}

func TestOneProblemPerPosition(t *testing.T) {
	keys := map[string]int{}
	for _, p := range tsume(t, []string{mate3, transposed, mate3}) {
		start, _ := replay(t, p)
		keys[start.Key()]++
	}
	for key, n := range keys {
		if n != 1 {
			t.Errorf("%d problems of %s", n, key)
		}
	}
	a, b := state(t, mate3), state(t, transposed)
	if a.Key() != b.Key() || keys[a.Key()] != 1 {
		t.Errorf("want one problem of the transposed position, got %d", keys[a.Key()])
	}
}

func TestBefore(t *testing.T) {
	// The record ends with the mating line, so the mate in 3 is 3 moves before
	// its end.
	line := tsume(t, []string{mate3})
	i := slices.IndexFunc(line, func(p problem) bool { return p.Plies == 3 })
	if i < 0 {
		t.Fatal("no mate in 3")
	}
	game := mate3 + " " + strings.Join(line[i].Solution, " ")
	has3 := func(ps []problem) bool {
		return slices.ContainsFunc(ps, func(p problem) bool { return p.Plies == 3 })
	}
	if !has3(tsume(t, []string{game}, "--before", "3")) {
		t.Error("--before 3 misses the position 3 moves before the end")
	}
	// With --before 2 nothing may be found at all, which is an error of the
	// command.
	dir, out := t.TempDir(), filepath.Join(t.TempDir(), "problems.jsonl")
	record(t, filepath.Join(dir, "a.kifu"), 100, game)
	var stdout, stderr bytes.Buffer
	if run([]string{"--kifu-dir", dir, "--out", out, "--before", "2"}, &stdout, &stderr) == 0 && has3(load(t, out)) {
		t.Error("--before 2 searched 3 moves before the end")
	}
}

func TestNodeLimit(t *testing.T) {
	dir := t.TempDir()
	record(t, filepath.Join(dir, "a.kifu"), 100, mate3)
	out := filepath.Join(t.TempDir(), "problems.jsonl")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--kifu-dir", dir, "--out", out, "--max-nodes", "1", "--before", "1"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d: %s", code, stdout.String())
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("a file was written: %v", err)
	}
}

// A position is left out when the node limit leaves open whether another first
// move mates.
func TestOtherMovesCutOff(t *testing.T) {
	s := state(t, hidden)
	sv := &mate.Solver{MaxNodes: 1}
	r := sv.Solve(context.Background(), s)
	if r.Verdict != mate.Mate || sv.SolveExcept(context.Background(), s, r.Moves[0]).Verdict != mate.Unknown {
		t.Fatalf("the fixture is not cut off in the second search: %v %v", r.Verdict, r.Moves)
	}
	has := func(ps []problem) bool {
		return slices.ContainsFunc(ps, func(p problem) bool { return p.Position == s.Position() })
	}
	if !has(tsume(t, []string{hidden})) {
		t.Error("missing without the limit")
	}
	g := &generator{maxNodes: 1}
	if _, verdict := g.solve(context.Background(), s); verdict != mate.Unknown {
		t.Errorf("with the limit: %v", verdict)
	}
}

func TestShortestSolution(t *testing.T) {
	r := (&mate.Solver{MaxNodes: defaultMaxNodes}).Solve(context.Background(), state(t, longLine))
	if r.Verdict != mate.Mate || len(r.Moves) <= 7 {
		t.Fatalf("the fixture has no long line: %v %v", r.Verdict, r.Moves)
	}
	for _, p := range tsume(t, []string{longLine}, "--before", "1") {
		if p.Position == state(t, longLine).Position() {
			if p.Plies != 7 {
				t.Errorf("plies %d, want 7: %v", p.Plies, p.Solution)
			}
			return
		}
	}
	t.Error("no problem of the position")
}

func TestUnreadableRecord(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.kifu"), []byte("not a move"), 0o644); err != nil {
		t.Fatal(err)
	}
	record(t, filepath.Join(dir, "b.kifu"), 100, mate3)
	out := filepath.Join(t.TempDir(), "problems.jsonl")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--kifu-dir", dir, "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "a.kifu: skipped an unreadable record") {
		t.Errorf("no warning: %q", stderr.String())
	}
	if len(load(t, out)) == 0 {
		t.Error("the other record was not processed")
	}
}

func TestSplit(t *testing.T) {
	dir := t.TempDir()
	record(t, filepath.Join(dir, "a.kifu"), 100, mate3)
	outDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--kifu-dir", dir, "--out", filepath.Join(outDir, "p.jsonl"), "--split"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	for _, p := range load(t, filepath.Join(outDir, "p-3.jsonl")) {
		if p.Plies != 3 {
			t.Errorf("%+v", p)
		}
	}
}

// A problem that does not solve to the same line again must not be written.
func TestVerify(t *testing.T) {
	problems := tsume(t, []string{mate3})
	g := &generator{maxNodes: defaultMaxNodes}
	for _, p := range problems {
		if err := g.verify(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	p := problems[0]
	p.Solution = p.Solution[:len(p.Solution)-1]
	if g.verify(context.Background(), p) == nil {
		t.Error("a wrong solution passed")
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{
		{"--out", "x"},
		{"--kifu-dir", "x"},
		{"--kifu-dir", "x", "--out", "y", "--before", "0"},
		{"--kifu-dir", "x", "--out", "y", "--max-nodes", "0"},
		{"--kifu-dir", "x", "--out", "y", "z"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}
