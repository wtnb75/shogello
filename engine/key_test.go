package engine

import "testing"

func play(t *testing.T, moves ...string) *State {
	t.Helper()
	s := NewGame(DefaultStones, DefaultMoveLimit)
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

// Book files store keys, so their format must not change by accident.
func TestKeyFormat(t *testing.T) {
	want := "lnsgkgsnl.r.....b.ppppppppp...........................PPPPPPPPP.B.....R.LNSGKGSNL b 10 10"
	if got := NewGame(DefaultStones, DefaultMoveLimit).Key(); got != want {
		t.Errorf("key %q, want %q", got, want)
	}
}

func TestKeyTransposition(t *testing.T) {
	a := play(t, "７六歩(77)", "３四歩(33)", "２六歩(27)", "８四歩(83)")
	b := play(t, "２六歩(27)", "８四歩(83)", "７六歩(77)", "３四歩(33)")
	if a.board != b.board {
		t.Fatal("the two move orders should reach the same board")
	}
	if a.Key() != b.Key() {
		t.Errorf("keys differ:\n%s\n%s", a.Key(), b.Key())
	}
}

func TestKeyIgnoresPlyAndMoveLimit(t *testing.T) {
	a := NewGame(DefaultStones, DefaultMoveLimit)
	b := NewGame(DefaultStones, 40)
	b.ply = 8
	if a.Key() != b.Key() {
		t.Errorf("keys differ:\n%s\n%s", a.Key(), b.Key())
	}
}

func TestKeyDistinguishes(t *testing.T) {
	base := func() *State { return NewGame(DefaultStones, DefaultMoveLimit) }
	keys := map[string]string{base().Key(): "initial"}
	for name, change := range map[string]func(s *State){
		"turn":         func(s *State) { s.turn = White },
		"black stones": func(s *State) { s.stones[Black]-- },
		"white stones": func(s *State) { s.stones[White]-- },
		"owner":        func(s *State) { s.board[sq(0, 6)].Owner = White },
		"stone":        func(s *State) { s.board[sq(4, 4)] = Piece{Stone, Black} },
	} {
		s := base()
		change(s)
		if other, ok := keys[s.Key()]; ok {
			t.Errorf("%q has the same key as %q", name, other)
		}
		keys[s.Key()] = name
	}
}

func TestKeyDistinguishesEveryPiece(t *testing.T) {
	seen := map[string]Piece{}
	for k := King; k <= Stone; k++ {
		for _, c := range []Color{Black, White} {
			p := Piece{k, c}
			s := setup(Black, 0, pl{4, 4, k, c})
			if other, ok := seen[s.Key()]; ok {
				t.Errorf("%+v and %+v have the same key", p, other)
			}
			seen[s.Key()] = p
		}
	}
}

func TestKeyRestoredByUndo(t *testing.T) {
	s := NewGame(DefaultStones, DefaultMoveLimit)
	before := s.Key()
	if err := s.Apply(s.Legal()[0]); err != nil {
		t.Fatal(err)
	}
	if s.Key() == before {
		t.Error("the key did not change after a move")
	}
	s.Undo()
	if s.Key() != before {
		t.Error("Undo did not restore the key")
	}
}
