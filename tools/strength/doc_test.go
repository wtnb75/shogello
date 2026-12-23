package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"shogello/strength"
)

func TestRender(t *testing.T) {
	const doc = "head\n<!-- strength:begin default -->\nold\n<!-- strength:end default -->\ntail\n"
	got, err := render(doc, map[string]string{"default": "new\n"})
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(doc, "old", "new", 1); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	for name, bad := range map[string]string{
		"no marker": "head\n",
		"not ended": "<!-- strength:begin default -->\nold\n",
		"reversed":  "<!-- strength:end default -->\n<!-- strength:begin default -->\n",
	} {
		if _, err := render(bad, map[string]string{"default": "new\n"}); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestTables(t *testing.T) {
	timed := []time.Duration{100 * time.Millisecond}
	rec := record{Results: []result{
		{match: match{Kind: kindDefault, A: "alphabeta", B: "random"}, Games: 200, AWins: 200, AMillisPerMove: 12.34, Commit: "abc", CPU: "cpu1", Date: "2026-12-23", Seed: 1, Parallel: 4},
		{match: match{Kind: kindTimed, A: "alphabeta", B: "mcts", MoveTime: timed[0]}, Games: 198, AWins: 99, BWins: 99, ATimeouts: 3},
		{match: match{Kind: kindParam, A: "alphabeta:stone=0", B: "alphabeta"}, Games: 100, AWins: 40, BWins: 60},
	}}
	s := tables(rec)
	for name, wants := range map[string][]string{
		"default":    {"| alphabeta | random | 200 | 100.0% |", "+∞", "12.3"},
		"timed":      {"| 100ms | alphabeta | mcts | 198 | 50.0% |", "3 / 0"},
		"param":      {"| alphabeta:stone=0 | 100 | 40.0% |"},
		"conditions": {"cpu1", "abc", "2026-12-23"},
	} {
		for _, w := range wants {
			if !strings.Contains(s[name], w) {
				t.Errorf("%s lacks %q:\n%s", name, w, s[name])
			}
		}
	}
}

func TestStyleTable(t *testing.T) {
	a := strength.Analysis{Agents: map[string]*strength.Side{
		"mcts": {Games: 10, Wins: 6, Losses: 4, BlackGames: 5, BlackWins: 4, Plies: 500, Drops: 20,
			Ends: map[string]int{"won:king": 6, "lost:move_limit": 4}, MateGames: 2, Missed: 1},
	}}
	got := styleTable(a)
	for _, w := range []string{"| mcts | 10 |", "4/5", "king 6", "move_limit 4", "50.0", "2.0", "2 局", "1 (0)"} {
		if !strings.Contains(got, w) {
			t.Errorf("style lacks %q:\n%s", w, got)
		}
	}
}

// emptyDoc writes a document with every section empty to dir and returns its path.
func emptyDoc(t *testing.T, dir string) string {
	t.Helper()
	var doc strings.Builder
	for _, name := range sectionNames {
		doc.WriteString("<!-- strength:begin " + name + " -->\n<!-- strength:end " + name + " -->\n")
	}
	path := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(path, []byte(doc.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A full run writes the tables of the document; a run of one agent does so only
// with -save and keeps the style table.
func TestRunWritesDoc(t *testing.T) {
	dir := t.TempDir()
	path, docPath := filepath.Join(dir, "record.json"), filepath.Join(dir, "doc.md")
	emptyDoc(t, dir)
	doc, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-games", "2", "-timed", "", "-out", filepath.Join(dir, "out"), "-record", path, "-doc", docPath, "-mate-games", "2", "-mate-nodes", "100"}
	read := func(extra ...string) string {
		t.Helper()
		var out, errOut strings.Builder
		if code := run(append(slices.Clone(args), extra...), &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		data, err := os.ReadFile(docPath)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := read("random"); got != string(doc) {
		t.Errorf("written without -save:\n%s", got)
	}
	got := read("-save", "random")
	if !strings.Contains(got, "| greedy | random | 2 |") {
		t.Errorf("no default table:\n%s", got)
	}
	if style := section(got, "style"); style != "" {
		t.Errorf("a run of one agent wrote the style table:\n%s", style)
	}
}

// section returns what doc holds between the markers of name.
func section(doc, name string) string {
	_, rest, _ := strings.Cut(doc, "<!-- strength:begin "+name+" -->\n")
	body, _, _ := strings.Cut(rest, "<!-- strength:end "+name+" -->")
	return body
}

// Before playing, a run that will write the document checks its markers.
func TestRunBadDoc(t *testing.T) {
	dir := t.TempDir()
	docPath := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(docPath, []byte("no markers\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut strings.Builder
	code := run([]string{"-games", "2", "-timed", "", "-out", filepath.Join(dir, "out"), "-record", filepath.Join(dir, "r.json"), "-doc", docPath, "-save", "random"}, &out, &errOut)
	if code != 1 || out.Len() != 0 {
		t.Errorf("exit %d, output %q; want 1 before any match", code, out.String())
	}
}
