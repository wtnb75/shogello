package book

import (
	"bytes"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"shogello/engine"
)

func initial() *engine.State {
	return engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
}

// bookAt returns a book with the given moves for the position of s.
func bookAt(s *engine.State, moves ...Move) *Book {
	return &Book{Positions: map[string][]Move{s.Key(): moves}}
}

func names(t *testing.T, s *engine.State, moves []Candidate) []string {
	t.Helper()
	var out []string
	for _, c := range moves {
		text, err := s.FormatMove(c.Move)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, text)
	}
	return out
}

func TestRoundTrip(t *testing.T) {
	eval := 0.0
	b := bookAt(initial(),
		Move{Move: "７六歩(77)", Games: 10, Wins: 6, Losses: 3, Draws: 1, Eval: &eval},
		Move{Move: "２六歩(27)", Games: 2, Wins: 2},
	)

	var buf bytes.Buffer
	if err := b.Write(&buf); err != nil {
		t.Fatal(err)
	}
	got, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, b) {
		t.Errorf("read %+v, wrote %+v", got, b)
	}

	path := filepath.Join(t.TempDir(), "book.json")
	if err := b.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, b) {
		t.Errorf("loaded %+v, saved %+v", got, b)
	}
}

func TestEmptyRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	if err := (&Book{}).Write(&buf); err != nil {
		t.Fatal(err)
	}
	got, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got.Positions == nil || len(got.Positions) != 0 {
		t.Errorf("positions %#v", got.Positions)
	}
}

// A failed save keeps the file that was there, and Save writes nothing that Load
// would reject.
func TestSaveFailureKeepsTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.json")
	old := bookAt(initial(), Move{Move: "７六歩(77)", Games: 1, Wins: 1})
	if err := old.Save(path); err != nil {
		t.Fatal(err)
	}
	nan := math.NaN()
	for name, b := range map[string]*Book{
		"NaN":       bookAt(initial(), Move{Move: "７六歩(77)", Eval: &nan}),
		"wrong sum": bookAt(initial(), Move{Move: "７六歩(77)", Games: 5}),
		"twice":     bookAt(initial(), Move{Move: "７六歩(77)"}, Move{Move: "７六歩(77)"}),
	} {
		if err := b.Save(path); err == nil {
			t.Errorf("%s: no error", name)
		}
		got, err := Load(path)
		if err != nil || !reflect.DeepEqual(got, old) {
			t.Errorf("%s: the file changed: %+v, %v", name, got, err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("files left behind: %v", entries)
	}
}

func TestReadRejectsBrokenFiles(t *testing.T) {
	for name, data := range map[string]string{
		"not JSON":       "book",
		"null":           "null",
		"no positions":   `{"position":{}}`,
		"trailing data":  `{"positions":{}} {}`,
		"negative count": `{"positions":{"k":[{"move":"m","games":0,"wins":1,"losses":-1,"draws":0}]}}`,
		"wrong sum":      `{"positions":{"k":[{"move":"m","games":5,"wins":1,"losses":1,"draws":1}]}}`,
		"twice":          `{"positions":{"k":[{"move":"m","games":0,"wins":0,"losses":0,"draws":0},{"move":"m","games":0,"wins":0,"losses":0,"draws":0}]}}`,
	} {
		if _, err := Read(strings.NewReader(data)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestCandidates(t *testing.T) {
	s := initial()
	b := bookAt(s,
		Move{Move: "２六歩(27)", Games: 100, Wins: 40, Losses: 60},
		Move{Move: "９六歩(97)", Games: 4, Wins: 4},             // too few games
		Move{Move: "５五歩(57)", Games: 100, Wins: 100},         // illegal: two squares ahead
		Move{Move: "no such move", Games: 100, Wins: 100},    // unreadable
		Move{Move: "７六歩(77)", Games: 10, Wins: 9, Losses: 1}, // best lower bound
		Move{Move: "１六歩(17)", Games: 50, Losses: 50},         // never won
	)
	got := b.Candidates(s, DefaultMinGames)
	want := []string{"７六歩(77)", "２六歩(27)", "１六歩(17)"}
	if n := names(t, s, got); !slices.Equal(n, want) {
		t.Fatalf("candidates %v, want %v", n, want)
	}
	if !(got[0].LowerBound > got[1].LowerBound && got[1].LowerBound > 0) || got[2].LowerBound != 0 {
		t.Errorf("lower bounds %v %v %v", got[0].LowerBound, got[1].LowerBound, got[2].LowerBound)
	}
	if got := b.Candidates(s, 11); len(got) != 2 {
		t.Errorf("min games 11: %d candidates", len(got))
	}
}

func TestLowerBound(t *testing.T) {
	// The draw counts as half a win: 8 points of 10 games.
	got := lowerBound(Move{Games: 10, Wins: 7, Losses: 1, Draws: 2})
	if want := 0.4901625; got < want-1e-6 || got > want+1e-6 {
		t.Errorf("lower bound %v, want %v", got, want)
	}
	if got := lowerBound(Move{}); got != 0 {
		t.Errorf("no games: %v", got)
	}
}

// picks returns the moves picked with a generator of the given seed.
func picks(t *testing.T, b *Book, s *engine.State, seed int64, n int) []engine.Move {
	t.Helper()
	rng := rand.New(rand.NewSource(seed))
	var out []engine.Move
	for i := 0; i < n; i++ {
		m, ok := b.Pick(s, DefaultMinGames, rng)
		if !ok {
			t.Fatal("no book move")
		}
		out = append(out, m)
	}
	return out
}

func TestPick(t *testing.T) {
	s := initial()
	b := bookAt(s,
		Move{Move: "７六歩(77)", Games: 100, Wins: 90, Losses: 10},
		Move{Move: "２六歩(27)", Games: 100, Wins: 20, Losses: 80},
		Move{Move: "９六歩(97)", Games: 4, Wins: 4},
		Move{Move: "５五歩(57)", Games: 100, Wins: 100},
		Move{Move: "１六歩(17)", Games: 50, Losses: 50},
	)
	got := picks(t, b, s, 1, 500)
	if !slices.Equal(got, picks(t, b, s, 1, 500)) {
		t.Error("the same seed picked different moves")
	}
	if slices.Equal(got, picks(t, b, s, 2, 500)) {
		t.Error("another seed picked the same moves")
	}
	count := map[string]int{}
	for _, m := range got {
		text, err := s.FormatMove(m)
		if err != nil {
			t.Fatal(err)
		}
		count[text]++
	}
	best, other := count["７六歩(77)"], count["２六歩(27)"]
	if best+other != 500 {
		t.Errorf("picked a move that must not be picked: %v", count)
	}
	if other == 0 || best < 2*other {
		t.Errorf("the higher lower bound should be preferred: %v", count)
	}
}

func TestPickNone(t *testing.T) {
	s := initial()
	for name, b := range map[string]*Book{
		"empty":       {},
		"unusable":    bookAt(s, Move{Move: "５五歩(57)", Games: 9, Wins: 9}, Move{Move: "７六歩(77)", Games: 4, Wins: 4}),
		"never won":   bookAt(s, Move{Move: "７六歩(77)", Games: 9, Losses: 9}),
		"other board": {Positions: map[string][]Move{"x": {{Move: "７六歩(77)", Games: 9, Wins: 9}}}},
	} {
		if m, ok := b.Pick(s, DefaultMinGames, rand.New(rand.NewSource(1))); ok {
			t.Errorf("%s: picked %+v", name, m)
		}
	}
}
