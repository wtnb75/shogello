package main

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"shogello/client"
	"shogello/opening"
)

func testConfig(t *testing.T, openings, parallel int) config {
	t.Helper()
	o, err := opening.Generate(opening.Config{Count: openings, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	return config{games: 2 * len(o), seed: 1, parallel: parallel, openings: o, dir: t.TempDir(), cpu: "test"}
}

func kifuCount(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && filepath.Ext(path) == ".kifu" {
			n++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPlan(t *testing.T) {
	timed := []time.Duration{100 * time.Millisecond, 500 * time.Millisecond}
	if got := len(plan("", timed)); got != 29 {
		t.Errorf("%d matches, want 29", got)
	}
	want := []string{
		"alphabeta:depth=1", "alphabeta:depth=2", "alphabeta:depth=3", "alphabeta:depth=4",
		"alphabeta:qs=0",
		"alphabeta:piece=0", "alphabeta:piece=200",
		"alphabeta:king=0", "alphabeta:king=300",
		"alphabeta:stone=0", "alphabeta:stone=100",
		"alphabeta:mobility=0", "alphabeta:mobility=4",
		"alphabeta:kind=0", "alphabeta:edge=0", "alphabeta:kingedge=0",
		"mcts:playouts=125", "mcts:playouts=2000",
		"mcts:c=0.125", "mcts:c=0.5", "mcts:c=1.4",
	}
	if !slices.Equal(params, want) {
		t.Errorf("params = %q, want %q", params, want)
	}
	defaults := 0
	for _, m := range plan("mcts", timed) {
		if agentName(m.A) != "mcts" && agentName(m.B) != "mcts" {
			t.Errorf("%+v has no mcts", m)
		}
		if m.Kind == kindDefault {
			defaults++
		}
	}
	if defaults != 3 {
		t.Errorf("%d default matches of mcts, want 3", defaults)
	}
	for _, m := range plan("", timed) {
		for _, spec := range []string{m.A, m.B} {
			if _, err := parse(spec); err != nil {
				t.Error(err)
			}
		}
		if (m.Kind == kindTimed) != (m.MoveTime > 0) {
			t.Errorf("%+v", m)
		}
	}
}

func TestRunMatch(t *testing.T) {
	cfg := testConfig(t, 2, 1)
	r, err := runMatch(match{Kind: kindDefault, A: "greedy", B: "random"}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if r.Games != 4 || r.AWins+r.BWins+r.Draws != 4 || r.AMillisPerMove <= 0 || r.BMillisPerMove <= 0 || r.Parallel != 1 || r.Seed != 1 {
		t.Errorf("%+v", r)
	}
	if n := kifuCount(t, cfg.dir); n != 4 {
		t.Errorf("%d records, want 4", n)
	}
}

func TestParallelSameResults(t *testing.T) {
	matches := []match{{Kind: kindDefault, A: "greedy", B: "random"}, {Kind: kindDefault, A: "greedy", B: "greedy"}}
	counts := func(parallel int, matches []match) []client.Summary {
		// 25 openings make three shards.
		cfg := testConfig(t, 25, parallel)
		var sums []client.Summary
		for _, m := range matches {
			r, err := runMatch(m, cfg)
			if err != nil {
				t.Fatal(err)
			}
			sums = append(sums, r.summary())
		}
		return sums
	}
	one := counts(1, matches)
	if two := counts(2, matches); !slices.Equal(one, two) {
		t.Errorf("parallel 1: %+v, parallel 2: %+v", one, two)
	}
	if alone := counts(2, matches[1:]); alone[0] != one[1] {
		t.Errorf("the second match alone: %+v, with the first: %+v", alone[0], one[1])
	}
}

func TestSaveRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "record.json")
	cfg := testConfig(t, 1, 1)
	matches := []match{{Kind: kindDefault, A: "greedy", B: "random"}, {Kind: kindDefault, A: "nobody", B: "random"}}
	if err := measure(matches, cfg, record{}, path, io.Discard); err == nil {
		t.Fatal("no error")
	}
	got, err := loadRecord(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Results) != 1 || got.Results[0].A != "greedy" || got.Results[0].Games != 2 {
		t.Errorf("%+v", got)
	}

	// Every game won, so the Elo difference is infinite.
	got.put(result{match: matches[0], Games: 2, AWins: 2})
	if err := got.save(path); err != nil {
		t.Fatal(err)
	}
	if got, err = loadRecord(path); err != nil || len(got.Results) != 1 || got.Results[0].AWins != 2 {
		t.Errorf("%+v, %v", got, err)
	}
}

func wantOnly(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if !slices.Equal(got, names) {
		t.Errorf("files %v, want %v", got, names)
	}
}

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "record.json")
	// Another run may be using this name.
	other := path + ".tmp"
	if err := os.WriteFile(other, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"first", "second"} {
		if err := writeFile(path, []byte(want)); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%q, %v, want %q", got, err, want)
		}
	}
	// The mode is that of a file made with 0644, so the umask applies.
	ref := filepath.Join(t.TempDir(), "ref")
	if err := os.WriteFile(ref, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(ref)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want.Mode().Perm() {
		t.Errorf("%v, %v, want mode %v", info, err, want.Mode().Perm())
	}
	if got, err := os.ReadFile(other); err != nil || string(got) != "other" {
		t.Errorf("%s: %q, %v", other, got, err)
	}
	wantOnly(t, dir, "record.json", "record.json.tmp")
}

func TestWriteFileError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "record.json")
	// A directory cannot be replaced by a file, so the rename fails.
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(path, []byte("x")); err == nil {
		t.Error("no error")
	}
	wantOnly(t, dir, "record.json")
}

func TestCompare(t *testing.T) {
	m := match{Kind: kindDefault, A: "greedy", B: "random"}
	old := result{match: m, Games: 200, AWins: 100, BWins: 100, Seed: 1, CPU: "a", Parallel: 4, Commit: "abc"}
	new := result{match: m, Games: 100, AWins: 80, BWins: 20, Seed: 2, CPU: "b", Parallel: 1}
	var out strings.Builder
	printResult(&out, new, record{Results: []result{old}})
	for _, w := range []string{"greedy vs random", "80.0%", "previous 50.0%", "abc", "differs: Games, Seed, CPU, Parallel"} {
		if !strings.Contains(out.String(), w) {
			t.Errorf("output lacks %q:\n%s", w, out.String())
		}
	}
	out.Reset()
	printResult(&out, new, record{})
	if !strings.Contains(out.String(), "no record") {
		t.Errorf("output lacks \"no record\":\n%s", out.String())
	}
}

func TestRunBadArgs(t *testing.T) {
	for _, args := range [][]string{
		{"nobody"}, {"random", "greedy"}, {"-games", "3"}, {"-games", "0"},
		{"-timed", "0s"}, {"-timed", "x"}, {"-parallel", "0"},
	} {
		var out, errOut strings.Builder
		if code := run(args, &out, &errOut); code != 2 || errOut.Len() == 0 {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut.String())
		}
	}
}

func TestRunNamedAgent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "record.json")
	docPath := emptyDoc(t, dir)
	args := []string{"-games", "2", "-timed", "", "-out", filepath.Join(dir, "out"), "-record", path, "-doc", docPath}
	runOK := func(extra ...string) {
		t.Helper()
		var out, errOut strings.Builder
		if code := run(append(slices.Clone(args), extra...), &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
	}
	runOK("random")
	if got, err := loadRecord(path); err != nil || len(got.Results) != 0 {
		t.Errorf("saved without -save: %+v, %v", got, err)
	}
	runOK("-save", "random")
	got, err := loadRecord(path)
	if err != nil || len(got.Results) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
	// Each run has its own directory, so old records are never mixed in.
	runs, err := filepath.Glob(filepath.Join(dir, "out", "*"))
	if err != nil || len(runs) != 2 {
		t.Errorf("%d run directories, want 2 (%v)", len(runs), err)
	}
}
