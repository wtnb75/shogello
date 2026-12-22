package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"shogello/book"
	"shogello/engine"
	"shogello/kifu"
)

const (
	a  = "７六歩(77)"
	b  = "２六歩(27)"
	c  = "３四歩(33)"
	d  = "８四歩(83)"
	bx = "２二角(88)" // black takes the bishop after a, c
	wx = "８八角(22)" // white takes the bishop after a, c, b
)

// game is a record made by hand. limit is its move limit: a game that reaches it
// is decided by the number of pieces, so the side that took a bishop wins.
type game struct {
	black, white string
	limit        int
	moves        []string
	want         engine.Result
}

var games = []game{
	{"x", "y", 3, []string{a, c, bx}, engine.BlackWin},
	{"y", "x", 4, []string{a, c, b, wx}, engine.WhiteWin},
	{"x", "z", 3, []string{a, d, b}, engine.Draw},
	{"x", "x", 3, []string{b, c, a}, engine.Draw},
}

// record renders g and checks that its board ends as the test expects.
func record(t *testing.T, g game) string {
	t.Helper()
	text := kifu.Write(kifu.Header{Stones: 10, MoveLimit: g.limit, Black: g.black, White: g.white}, g.moves, engine.Ongoing)
	s, _, _, err := kifu.Parse(text)
	if err != nil {
		t.Fatalf("fixture %v: %v", g.moves, err)
	}
	if s.Result() != g.want {
		t.Fatalf("fixture %v: result %v, want %v", g.moves, s.Result(), g.want)
	}
	return text
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func kifuDir(t *testing.T, gs []game) string {
	t.Helper()
	dir := t.TempDir()
	for i, g := range gs {
		writeFile(t, filepath.Join(dir, fmt.Sprintf("%02d.kifu", i)), record(t, g))
	}
	return dir
}

// makeBook runs the command on dir and loads the book it wrote.
func makeBook(t *testing.T, dir string, args ...string) (*book.Book, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "book.json")
	var out, errOut strings.Builder
	args = append([]string{"--kifu-dir", dir, "--out", path}, args...)
	if code := run(args, &out, &errOut); code != 0 {
		t.Fatalf("%v: exit %d: %s%s", args, code, out.String(), errOut.String())
	}
	bk, err := book.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return bk, out.String()
}

// position returns the state after moves.
func position(t *testing.T, moves ...string) *engine.State {
	t.Helper()
	s := engine.NewGame(10, 100)
	for _, text := range moves {
		m, err := s.ParseMove(text)
		if err == nil {
			err = s.Apply(m)
		}
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
	}
	return s
}

// entries describes every move of bk as "moves before | move games-wins-losses-draws".
// prefixes name the positions; a position of bk that none of them reaches fails.
func entries(t *testing.T, bk *book.Book) []string {
	t.Helper()
	prefixes := [][]string{{}, {a}, {b}, {a, c}, {a, d}, {b, c}, {a, c, b}}
	var out []string
	found := 0
	for _, p := range prefixes {
		moves, ok := bk.Positions[position(t, p...).Key()]
		if !ok {
			continue
		}
		found++
		for _, m := range moves {
			out = append(out, fmt.Sprintf("%s|%s %d-%d-%d-%d", strings.Join(p, " "), m.Move, m.Games, m.Wins, m.Losses, m.Draws))
		}
	}
	if found != len(bk.Positions) {
		t.Fatalf("unexpected positions in %v", bk.Positions)
	}
	slices.Sort(out)
	return out
}

func checkEntries(t *testing.T, bk *book.Book, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := entries(t, bk); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Every move of the four games, counted by hand.
var (
	rootA   = "|" + a + " 3-1-1-1"
	rootB   = "|" + b + " 1-0-0-1"
	afterAc = a + "|" + c + " 2-1-1-0" // white's view
	afterAd = a + "|" + d + " 1-0-0-1"
	afterBc = b + "|" + c + " 1-0-0-1"
	acX     = a + " " + c + "|" + bx + " 1-1-0-0"
	acB     = a + " " + c + "|" + b + " 1-0-1-0"
	adB     = a + " " + d + "|" + b + " 1-0-0-1"
	bcA     = b + " " + c + "|" + a + " 1-0-0-1"
	acbX    = a + " " + c + " " + b + "|" + wx + " 1-1-0-0"
)

func TestBookFromRecords(t *testing.T) {
	bk, out := makeBook(t, kifuDir(t, games), "--min-count", "1", "--min-score", "0")
	checkEntries(t, bk, rootA, rootB, afterAc, afterAd, afterBc, acX, acB, adB, bcA, acbX)

	// The book's keys and move texts are those that the book package reads.
	if got := bk.Candidates(position(t), 1); len(got) != 2 {
		t.Errorf("candidates of the initial position: %v", got)
	}
	if got := bk.Candidates(position(t, a), 1); len(got) != 2 {
		t.Errorf("candidates after %s: %v", a, got)
	}
	if !strings.Contains(out, "4 files: 4 used, 0 unreadable, 0 undecided, 0 excluded by --only") {
		t.Errorf("output: %s", out)
	}
}

func TestFilters(t *testing.T) {
	dir := kifuDir(t, games)
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"depth 1", []string{"--depth", "1", "--min-count", "1", "--min-score", "0"},
			[]string{rootA, rootB}},
		{"depth 2", []string{"--depth", "2", "--min-count", "1", "--min-score", "0"},
			[]string{rootA, rootB, afterAc, afterAd, afterBc}},
		{"min-count 2", []string{"--min-count", "2", "--min-score", "0"},
			[]string{rootA, afterAc}},
		{"min-count 3", []string{"--min-count", "3", "--min-score", "0"},
			[]string{rootA}},
		{"default min-score", []string{"--min-count", "1"},
			[]string{rootA, rootB, afterAc, afterAd, afterBc, acX, adB, bcA, acbX}},
		{"min-score at the score", []string{"--min-count", "1", "--min-score", "0.5"},
			[]string{rootA, rootB, afterAc, afterAd, afterBc, acX, adB, bcA, acbX}},
		{"min-score above a draw", []string{"--min-count", "1", "--min-score", "0.51"},
			[]string{acX, acbX}},
		{"only two names", []string{"--min-count", "1", "--min-score", "0", "--only", "x,y"},
			[]string{"|" + a + " 2-1-1-0", rootB, afterAc, afterBc, acX, acB, bcA, acbX}},
		{"only one name", []string{"--min-count", "1", "--min-score", "0", "--only", "x"},
			[]string{rootB, afterBc, bcA}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bk, _ := makeBook(t, dir, tt.args...)
			checkEntries(t, bk, tt.want...)
		})
	}
}

func TestDefaultMinCount(t *testing.T) {
	gs := slices.Repeat([]game{games[0]}, 5)
	bk, _ := makeBook(t, kifuDir(t, gs))
	// White lost all five games, so its move is below the default --min-score.
	checkEntries(t, bk, "|"+a+" 5-5-0-0", a+" "+c+"|"+bx+" 5-5-0-0")

	var out, errOut strings.Builder
	path := filepath.Join(t.TempDir(), "book.json")
	if code := run([]string{"--kifu-dir", kifuDir(t, gs[:4]), "--out", path}, &out, &errOut); code != 1 {
		t.Errorf("four games: exit %d: %s%s", code, out.String(), errOut.String())
	}
}

// Both rooks move back and forth, so the initial position comes back every four
// moves; after 16 of them black plays a, and takes a bishop two moves later.
func TestRepeatedPositionAndDefaultDepth(t *testing.T) {
	cycle := []string{"３八飛(28)", "７二飛(82)", "２八飛(38)", "８二飛(72)"}
	moves := append(slices.Repeat(cycle, 4), a, c, bx)
	dir := kifuDir(t, []game{{"x", "y", 19, moves, engine.BlackWin}})
	root := position(t).Key()

	for depth, want := range map[string][]string{
		"":   {"３八飛(28)"},
		"17": {"３八飛(28)", a},
	} {
		args := []string{"--min-count", "1", "--min-score", "0"}
		if depth != "" {
			args = append(args, "--depth", depth)
		}
		bk, _ := makeBook(t, dir, args...)
		var got []string
		for _, m := range bk.Positions[root] {
			if m.Games != 1 {
				t.Errorf("depth %q: a game counted %d times for %s", depth, m.Games, m.Move)
			}
			got = append(got, m.Move)
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("depth %q: moves %v, want %v", depth, got, want)
		}
	}
}

func TestExcludedRecords(t *testing.T) {
	dir := kifuDir(t, games[:1])
	// Not decided on the board, although the record says who won.
	writeFile(t, filepath.Join(dir, "timeout.kifu"),
		record(t, game{"x", "y", 100, []string{b, d}, engine.Ongoing})+"\nまで2手で先手の勝ち")
	writeFile(t, filepath.Join(dir, "broken.kifu"), "７六歩(77)\nbroken\n")
	if err := os.Mkdir(filepath.Join(dir, "directory.kifu"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "note.txt"), "not a record")

	path := filepath.Join(t.TempDir(), "book.json")
	var out, errOut strings.Builder
	if code := run([]string{"--kifu-dir", dir, "--out", path, "--min-count", "1", "--min-score", "0"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "4 files: 1 used, 2 unreadable, 1 undecided, 0 excluded by --only") {
		t.Errorf("output: %s", out.String())
	}
	for _, name := range []string{"broken.kifu", "directory.kifu"} {
		if !strings.Contains(errOut.String(), name) {
			t.Errorf("no warning about %s: %s", name, errOut.String())
		}
	}
	bk, err := book.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	checkEntries(t, bk, "|"+a+" 1-1-0-0", a+"|"+c+" 1-0-1-0", acX)
}

func TestReadWarningKeepsReasonWithLongPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("d", 200))
	if err := os.MkdirAll(filepath.Join(dir, "directory.kifu"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "game.kifu"), record(t, games[0]))

	path := filepath.Join(t.TempDir(), "book.json")
	var out, errOut strings.Builder
	if code := run([]string{"--kifu-dir", dir, "--out", path, "--min-count", "1", "--min-score", "0"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "skipped an unreadable record: is a directory\n") {
		t.Errorf("no reason in the warning: %s", errOut.String())
	}
}

func TestSameInputSameFile(t *testing.T) {
	dir := kifuDir(t, games)
	var files []string
	for range 2 {
		path := filepath.Join(t.TempDir(), "book.json")
		var out, errOut strings.Builder
		if code := run([]string{"--kifu-dir", dir, "--out", path, "--min-count", "1"}, &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, string(data))
	}
	if files[0] != files[1] {
		t.Error("the same records gave different files")
	}
}

func TestErrors(t *testing.T) {
	dir := kifuDir(t, games)
	path := filepath.Join(t.TempDir(), "book.json")
	writeFile(t, path, "old")
	ok := []string{"--kifu-dir", dir, "--out", path}
	with := func(args ...string) []string { return append(slices.Clone(ok), args...) }
	tests := []struct {
		name string
		args []string
		code int
	}{
		{"no kifu-dir", []string{"--out", path}, 2},
		{"no out", []string{"--kifu-dir", dir}, 2},
		{"unknown flag", with("--merge"), 2},
		{"argument", with("extra"), 2},
		{"depth 0", with("--depth", "0"), 2},
		{"min-count 0", with("--min-count", "0"), 2},
		{"negative min-score", with("--min-score", "-0.1"), 2},
		{"min-score above 1", with("--min-score", "1.1"), 2},
		{"min-score NaN", with("--min-score", "NaN"), 2},
		{"empty only", with("--only", ""), 2},
		{"empty name in only", with("--only", "x,,y"), 2},
		{"missing directory", []string{"--kifu-dir", filepath.Join(dir, "none"), "--out", path}, 1},
		{"no records", []string{"--kifu-dir", t.TempDir(), "--out", path}, 1},
		{"no move left", with("--only", "nobody"), 1},
		{"unwritable out", []string{"--kifu-dir", dir, "--out", filepath.Join(dir, "none", "b.json"), "--min-count", "1"}, 1},
	}
	for _, tt := range tests {
		var out, errOut strings.Builder
		if code := run(tt.args, &out, &errOut); code != tt.code || errOut.Len() == 0 {
			t.Errorf("%s: exit %d, want %d; stderr %q", tt.name, code, tt.code, errOut.String())
		}
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "old" {
		t.Errorf("the old book was changed: %q, %v", data, err)
	}
	var out, errOut strings.Builder
	if code := run([]string{"--help"}, &out, &errOut); code != 0 {
		t.Errorf("--help: exit %d", code)
	}
}
