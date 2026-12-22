package opening

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"shogello/book"
	"shogello/engine"
)

// replay plays an opening from the initial position.
func replay(t *testing.T, o []engine.Move) *engine.State {
	t.Helper()
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	for _, m := range o {
		if err := s.Apply(m); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// line returns the moves of an opening in kifu notation.
func line(t *testing.T, o []engine.Move) string {
	t.Helper()
	var sb strings.Builder
	if err := Write(&sb, [][]engine.Move{o}); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(sb.String(), "\n")
}

// bookOf makes a book from lines of moves, each move with the given number of
// games, all of them lost: a weight by games still picks such a move.
func bookOf(t *testing.T, games map[string]int, lines ...string) *book.Book {
	t.Helper()
	b := &book.Book{Positions: map[string][]book.Move{}}
	seen := map[string]bool{}
	for _, l := range lines {
		s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
		for _, text := range strings.Fields(l) {
			key := s.Key()
			if !seen[key+text] {
				seen[key+text] = true
				n := 1
				if g, ok := games[text]; ok {
					n = g
				}
				b.Positions[key] = append(b.Positions[key], book.Move{Move: text, Games: n, Losses: n})
			}
			m, err := s.ParseMove(text)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Apply(m); err != nil {
				t.Fatal(err)
			}
		}
	}
	return b
}

func TestGenerateRandom(t *testing.T) {
	cfg := Config{Count: 40, Seed: 3}
	got, err := Generate(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 40 {
		t.Fatalf("%d openings, want 40", len(got))
	}
	keys := map[string]bool{}
	for _, o := range got {
		if len(o) != DefaultPlies {
			t.Errorf("%d moves, want %d", len(o), DefaultPlies)
		}
		s := replay(t, o)
		if s.Result() != engine.Ongoing || len(s.WinningMoves()) != 0 {
			t.Errorf("%s: result %v, winning moves %v", line(t, o), s.Result(), s.WinningMoves())
		}
		if keys[s.Key()] {
			t.Errorf("%s: position listed twice", line(t, o))
		}
		keys[s.Key()] = true
	}
	again, err := Generate(cfg)
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Errorf("the same seed gave other openings (%v)", err)
	}
	other, err := Generate(Config{Count: 40, Seed: 4})
	if err != nil || reflect.DeepEqual(got, other) {
		t.Errorf("another seed gave the same openings (%v)", err)
	}
}

// Long games often end or leave a king to take: none of that may get through.
func TestGenerateLeavesOutDecidedPositions(t *testing.T) {
	got, err := Generate(Config{Count: 100, Plies: 30, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range got {
		s := replay(t, o)
		if len(o) != 30 || s.Result() != engine.Ongoing || len(s.WinningMoves()) != 0 {
			t.Errorf("%d moves, result %v, winning moves %v", len(o), s.Result(), s.WinningMoves())
		}
	}
	// The filter had something to do: the same walks without it include decided ones.
	rng, decided := rand.New(rand.NewSource(1)), 0
	for range 100 {
		s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
		for i := 0; i < 30 && s.Result() == engine.Ongoing; i++ {
			legal := s.Legal()
			if err := s.Apply(legal[rng.Intn(len(legal))]); err != nil {
				t.Fatal(err)
			}
		}
		if s.Result() != engine.Ongoing || len(s.WinningMoves()) != 0 {
			decided++
		}
	}
	if decided == 0 {
		t.Fatal("no decided position in 100 random walks: the test checks nothing")
	}
}

// There are only 30-odd first moves: asking for more gives all there are.
func TestGenerateStopsWhenNothingNewIsLeft(t *testing.T) {
	got, err := Generate(Config{Count: 1000, Plies: 1, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := len(engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit).Legal())
	if len(got) != want {
		t.Errorf("%d openings, want %d", len(got), want)
	}
}

const (
	lineA = "７六歩(77) ３四歩(33)"
	lineB = "２六歩(27) ８四歩(83)"
)

func TestGenerateFollowsTheBookOnly(t *testing.T) {
	// The third line is too short for two moves: it must never show up.
	b := bookOf(t, nil, lineA, lineB, "５六歩(57)")
	got, err := Generate(Config{Book: b, Plies: 2, Count: 10, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]bool{}
	for _, o := range got {
		lines[line(t, o)] = true
	}
	if want := map[string]bool{lineA: true, lineB: true}; !reflect.DeepEqual(lines, want) {
		t.Errorf("openings %v, want %v", lines, want)
	}
	again, err := Generate(Config{Book: b, Plies: 2, Count: 10, Seed: 1})
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Errorf("the same seed gave other openings (%v)", err)
	}
}

func TestGenerateWeighsBookMovesByGames(t *testing.T) {
	b := bookOf(t, map[string]int{"７六歩(77)": 9000, "２六歩(27)": 1}, "７六歩(77)", "２六歩(27)")
	for seed := int64(1); seed <= 20; seed++ {
		got, err := Generate(Config{Book: b, Plies: 1, Count: 1, Seed: seed})
		if err != nil {
			t.Fatal(err)
		}
		if l := line(t, got[0]); l != "７六歩(77)" {
			t.Errorf("seed %d: %s, want the move with 9000 games", seed, l)
		}
	}
}

// A line that reaches the wanted length is found however rarely it is played.
func TestGenerateFindsRarelyPlayedLine(t *testing.T) {
	b := bookOf(t, map[string]int{"７六歩(77)": 1000000}, "７六歩(77)", lineB)
	for seed := int64(1); seed <= 5; seed++ {
		got, err := Generate(Config{Book: b, Plies: 2, Count: 5, Seed: seed})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || line(t, got[0]) != lineB {
			t.Errorf("seed %d: %v, want only %s", seed, got, lineB)
		}
	}
}

// A heavily played line that is already listed does not hide a rarely played one.
func TestGenerateFindsRareLineBesideListedOne(t *testing.T) {
	for name, c := range map[string]struct {
		games string
		n     int
		lines []string
	}{
		"first move":  {"７六歩(77)", 5000, []string{"７六歩(77)", "２六歩(27)"}},
		"second move": {"７六歩(77)", 1000000, []string{lineA, lineB}},
	} {
		b := bookOf(t, map[string]int{c.games: c.n}, c.lines...)
		plies := len(strings.Fields(c.lines[0]))
		for seed := int64(1); seed <= 20; seed++ {
			got, err := Generate(Config{Book: b, Plies: plies, Count: 2, Seed: seed})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 {
				t.Errorf("%s, seed %d: %d openings, want 2", name, seed, len(got))
			}
		}
	}
}

func TestGenerateDropsTranspositions(t *testing.T) {
	b := bookOf(t, nil,
		"７六歩(77) ３四歩(33) ２六歩(27)",
		"２六歩(27) ３四歩(33) ７六歩(77)")
	got, err := Generate(Config{Book: b, Plies: 3, Count: 10, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Errorf("%d openings, want 1 for one position", len(got))
	}
}

func TestGenerateErrors(t *testing.T) {
	for name, cfg := range map[string]Config{
		"book too short":  {Book: bookOf(t, nil, lineA), Plies: 3, Count: 1},
		"empty book":      {Book: &book.Book{}, Count: 1},
		"past move limit": {Plies: engine.DefaultMoveLimit, Count: 1},
		"negative plies":  {Plies: -1, Count: 1},
		"no count":        {},
	} {
		if got, err := Generate(cfg); err == nil {
			t.Errorf("%s: %d openings, want an error", name, len(got))
		}
	}
}

func TestWriteReadRoundTrip(t *testing.T) {
	want, err := Generate(Config{Count: 10, Plies: 20, Seed: 2})
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	if err := Write(&sb, want); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(sb.String(), "\n"); n != 10 {
		t.Errorf("%d lines, want 10", n)
	}
	// A BOM, CRLF and blank lines are accepted.
	text := "\ufeff\r\n" + strings.ReplaceAll(sb.String(), "\n", "\r\n\r\n")
	got, err := Read(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %v, want %v", got, want)
	}
}

func TestWriteRejectsIllegalMoves(t *testing.T) {
	var sb strings.Builder
	err := Write(&sb, [][]engine.Move{{{From: 0, To: 80}}})
	if err == nil || sb.Len() != 0 {
		t.Errorf("err %v, wrote %q; want an error and nothing", err, sb.String())
	}
}

func TestReadErrors(t *testing.T) {
	// A game in which black wins by taking the king.
	over := "７六歩(77) ４二玉(51) ３三角成(88) ５一金(41) ４二馬(33)"
	cases := map[string]struct{ text, want string }{
		"illegal move":  {lineA + "\n\n７六歩(77) ７六歩(77)\n", "line 3"},
		"not a move":    {lineA + "\nnonsense\n", "line 2"},
		"cannot go":     {"７五歩(77)\n", "line 1"},
		"game over":     {lineA + "\n" + over + "\n", "line 2"},
		"after the end": {over + " ３四歩(33)\n", "line 1"},
		"no openings":   {"\n\n", "no openings"},
	}
	for name, c := range cases {
		got, err := Read(strings.NewReader(c.text))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, %v; want an error with %q", name, got, err, c.want)
		}
	}
}
