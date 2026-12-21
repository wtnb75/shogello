package client

import (
	"context"
	"slices"
	"testing"

	"shogello/book"
	"shogello/engine"
)

// lastAgent plays the last legal move and counts how often it was asked.
type lastAgent struct{ calls int }

func (a *lastAgent) Choose(_ context.Context, _ *engine.State, legal []engine.Move) (engine.Move, error) {
	a.calls++
	return legal[len(legal)-1], nil
}

// ask has the agent choose in s and reports the move in kifu notation and
// whether inner was asked.
func ask(t *testing.T, a Agent, inner *lastAgent, s *engine.State) (string, bool) {
	t.Helper()
	before := inner.calls
	m, err := a.Choose(context.Background(), s, s.Legal())
	if err != nil {
		t.Fatal(err)
	}
	text, err := s.FormatMove(m)
	if err != nil {
		t.Fatal(err)
	}
	return text, inner.calls > before
}

func apply(t *testing.T, s *engine.State, text string) {
	t.Helper()
	m, err := s.ParseMove(text)
	if err == nil {
		err = s.Apply(m)
	}
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
}

func won(move string) book.Move { return book.Move{Move: move, Games: 10, Wins: 10} }

func TestBookAgent(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	b := &book.Book{Positions: map[string][]book.Move{s.Key(): {won("７六歩(77)")}}}
	inner := &lastAgent{}
	a := NewBookAgent(b, inner, 1, BookOptions{})

	if text, asked := ask(t, a, inner, s); text != "７六歩(77)" || asked {
		t.Errorf("in the book: played %s, inner asked: %v", text, asked)
	}
	apply(t, s, "７六歩(77)")
	if _, asked := ask(t, a, inner, s); !asked {
		t.Error("not in the book: inner was not asked")
	}
}

func TestBookAgentMaxPlies(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	b := &book.Book{Positions: map[string][]book.Move{}}
	for i, text := range []string{"７六歩(77)", "３四歩(33)", "２六歩(27)"} {
		b.Positions[s.Key()] = []book.Move{won(text)}
		inner := &lastAgent{}
		_, asked := ask(t, NewBookAgent(b, inner, 1, BookOptions{MaxPlies: 2}), inner, s)
		if want := i >= 2; asked != want {
			t.Errorf("ply %d: inner asked: %v, want %v", i, asked, want)
		}
		apply(t, s, text)
	}
}

func TestBookAgentUnusableMoves(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	b := &book.Book{Positions: map[string][]book.Move{s.Key(): {
		won("５五歩(57)"), // illegal
		{Move: "７六歩(77)", Games: 4, Wins: 4},
	}}}
	inner := &lastAgent{}
	if _, asked := ask(t, NewBookAgent(b, inner, 1, BookOptions{}), inner, s); !asked {
		t.Error("inner was not asked")
	}
	if text, asked := ask(t, NewBookAgent(b, inner, 1, BookOptions{MinGames: 4}), inner, s); text != "７六歩(77)" || asked {
		t.Errorf("min games 4: played %s, inner asked: %v", text, asked)
	}
}

// A move that is in the book but not among the legal moves given is not played.
func TestBookAgentKeepsToTheLegalMoves(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	b := &book.Book{Positions: map[string][]book.Move{s.Key(): {won("７六歩(77)")}}}
	legal := s.Legal()
	booked, err := s.ParseMove("７六歩(77)")
	if err != nil {
		t.Fatal(err)
	}
	legal = slices.DeleteFunc(legal, func(m engine.Move) bool { return m == booked })
	inner := &lastAgent{}
	m, err := NewBookAgent(b, inner, 1, BookOptions{}).Choose(context.Background(), s, legal)
	if err != nil {
		t.Fatal(err)
	}
	if m == booked || inner.calls != 1 {
		t.Errorf("played %+v, inner calls %d", m, inner.calls)
	}
}

func TestBookAgentSeed(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	b := &book.Book{Positions: map[string][]book.Move{s.Key(): {won("７六歩(77)"), won("２六歩(27)")}}}
	moves := func(seed int64) []string {
		inner := &lastAgent{}
		a := NewBookAgent(b, inner, seed, BookOptions{})
		var out []string
		for i := 0; i < 50; i++ {
			text, _ := ask(t, a, inner, s)
			out = append(out, text)
		}
		return out
	}
	got := moves(1)
	if !slices.Equal(got, moves(1)) {
		t.Error("the same seed picked different moves")
	}
	if !slices.Contains(got, "７六歩(77)") || !slices.Contains(got, "２六歩(27)") {
		t.Errorf("both moves should be played: %v", got)
	}
}
