package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"shogello/engine"
	"shogello/kifu"
)

func TestRunGeneratesAndPlaysOpenings(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "openings.txt")
	out := runOK(t, "--gen-openings", file, "--openings-count", "3", "--opening-plies", "4", "--seed", "2")
	if !strings.Contains(out, "3 openings") {
		t.Errorf("output: %s", out)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 3 || len(strings.Fields(lines[0])) != 4 {
		t.Fatalf("file: %q", data)
	}

	kifuDir := filepath.Join(dir, "kifu")
	if out := runOK(t, "--openings", file, "--kifu-dir", kifuDir); !strings.Contains(out, "(of 6)") {
		t.Errorf("output: %s", out)
	}
	files := kifuFiles(t, kifuDir)
	if len(files) != 6 {
		t.Fatalf("%d kifu files, want 6", len(files))
	}
	for i, f := range files {
		record, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		_, _, moves, err := kifu.Parse(string(record))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if len(moves) < 4 {
			t.Fatalf("game %d: %d moves", i+1, len(moves))
		}
		state := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
		var texts []string
		for _, m := range moves[:4] {
			text, err := state.FormatMove(m)
			if err != nil {
				t.Fatal(err)
			}
			if err := state.Apply(m); err != nil {
				t.Fatal(err)
			}
			texts = append(texts, text)
		}
		if got := strings.Join(texts, " "); got != lines[i/2] {
			t.Errorf("game %d starts with %q, want %q", i+1, got, lines[i/2])
		}
	}
}

func TestRunGeneratesOpeningsFromBook(t *testing.T) {
	dir := t.TempDir()
	bookFile, file := filepath.Join(dir, "book.json"), filepath.Join(dir, "openings.txt")
	const start = "lnsgkgsnl.r.....b.ppppppppp...........................PPPPPPPPP.B.....R.LNSGKGSNL b 10 10"
	data := `{"positions":{"` + start + `":[{"move":"７六歩(77)","games":1,"wins":1,"losses":0,"draws":0}]}}`
	if err := os.WriteFile(bookFile, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	// The book has one line only: fewer openings than asked for, with a warning.
	var stdout, stderr strings.Builder
	args := []string{"--gen-openings", file, "--book", bookFile, "--opening-plies", "1"}
	if code := run(args, &stdout, &stderr); code != 0 || !strings.Contains(stderr.String(), "warning") {
		t.Errorf("exit %d, stderr %q; want success with a warning", code, stderr.String())
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != "７六歩(77)\n" {
		t.Errorf("file %q, %v", got, err)
	}
}

func TestRunRejectsBadOpeningFlags(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "good.txt"), filepath.Join(dir, "bad.txt")
	if err := os.WriteFile(good, []byte("７六歩(77)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("７六歩(77)\n７五歩(77)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.txt")
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--openings", bad}, "line 2"},
		{[]string{"--openings", filepath.Join(dir, "missing")}, "missing"},
		{[]string{"--openings", ""}, "--openings"},
		{[]string{"--openings", good, "--games", "2"}, "--games"},
		{[]string{"--openings", good, "--max-games", "2"}, "--max-games"},
		{[]string{"--openings", good, "--elo0", "0"}, "--elo0"},
		{[]string{"--gen-openings", ""}, "--gen-openings"},
		{[]string{"--gen-openings", out, "--games", "2"}, "--games"},
		{[]string{"--gen-openings", out, "--openings", good}, "--openings"},
		{[]string{"--gen-openings", out, "--verify", dir}, "--verify"},
		{[]string{"--gen-openings", out, "--openings-count", "0"}, "--openings-count"},
		{[]string{"--gen-openings", out, "--opening-plies", "0"}, "--opening-plies"},
		{[]string{"--gen-openings", out, "--book", ""}, "--book"},
		{[]string{"--gen-openings", out, "--book", filepath.Join(dir, "missing")}, "missing"},
		{[]string{"--openings", good, "--verify", dir}, "--openings"},
		{[]string{"--gen-openings", good, "--book", good}, "overwrite"},
		{[]string{"--opening-plies", "4"}, "--gen-openings"},
		{[]string{"--openings-count", "4"}, "--gen-openings"},
		{[]string{"--book", good}, "--gen-openings"},
	}
	for _, c := range cases {
		var stdout, stderr strings.Builder
		if code := run(c.args, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), c.want) {
			t.Errorf("%v: exit %d, stderr %q; want an error with %q", c.args, code, stderr.String(), c.want)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("a rejected run wrote the file: %v", err)
	}
}
