package engine

import (
	"math/rand"
	"testing"
)

func TestFormatMoveKifuSample(t *testing.T) {
	// docs/kifu.md sample: 1 ７六歩(77) 2 ３四歩(33) 3 ２二角成(88) 4 ２二銀(31)
	s := NewGame(10, 100)
	steps := []struct {
		m    Move
		want string
	}{
		{mv(2, 6, 2, 5), "７六歩(77)"},
		{mv(6, 2, 6, 3), "３四歩(33)"},
		{Move{From: sq(1, 7), To: sq(7, 1), Promote: true}, "２二角成(88)"},
		{mv(6, 0, 7, 1), "２二銀(31)"},
	}
	for i, st := range steps {
		got, err := s.FormatMove(st.m)
		if err != nil || got != st.want {
			t.Fatalf("move %d: FormatMove = %q, %v; want %q", i+1, got, err, st.want)
		}
		pm, err := s.ParseMove(st.want)
		if err != nil || pm != st.m {
			t.Fatalf("move %d: ParseMove(%q) = %+v, %v; want %+v", i+1, st.want, pm, err, st.m)
		}
		mustApply(t, s, st.m)
	}
}

func TestFormatMoveNamesAndDrop(t *testing.T) {
	names := []struct {
		k    Kind
		want string
	}{
		{King, "玉"}, {Rook, "飛"}, {Bishop, "角"}, {Gold, "金"}, {Silver, "銀"}, {Knight, "桂"},
		{Lance, "香"}, {Pawn, "歩"}, {Dragon, "龍"}, {Horse, "馬"},
		{PromSilver, "成銀"}, {PromKnight, "成桂"}, {PromLance, "成香"}, {Tokin, "と"},
	}
	for _, n := range names {
		s := setup(Black, 0, pl{4, 4, n.k, Black})
		got, err := s.FormatMove(mv(4, 4, 4, 3))
		want := "５四" + n.want + "(55)"
		if err != nil || got != want {
			t.Errorf("kind %v: FormatMove = %q, %v; want %q", n.k, got, err, want)
		}
	}

	// A piece that may promote but does not carries no mark.
	s := setup(Black, 0, pl{4, 3, Silver, Black})
	if got, _ := s.FormatMove(mv(4, 3, 4, 2)); got != "５三銀(54)" {
		t.Errorf("non-promoting move = %q", got)
	}

	s = setup(Black, 1, pl{0, 4, Gold, Black}, pl{1, 4, Pawn, White})
	drop := Move{From: NoSquare, To: sq(2, 4)}
	if got, err := s.FormatMove(drop); err != nil || got != "７五石打" {
		t.Errorf("drop = %q, %v; want ７五石打", got, err)
	}
	if m, err := s.ParseMove("７五石打"); err != nil || m != drop {
		t.Errorf("ParseMove drop = %+v, %v", m, err)
	}
}

func TestFormatMoveErrors(t *testing.T) {
	s := NewGame(10, 100)
	if _, err := s.FormatMove(mv(4, 4, 4, 3)); err == nil {
		t.Error("FormatMove from an empty square must fail")
	}
}

func TestParseMoveRejects(t *testing.T) {
	s := NewGame(10, 100)
	bad := []string{
		"",
		"７六歩",       // no origin
		"７六歩(7)",    // short origin
		"7六歩(77)",   // not canonical (ASCII file)
		"７6歩(77)",   // not canonical (ASCII rank)
		"７六金(77)",   // name does not match the piece
		"７六歩(55)",   // empty origin square
		"３四歩(33)",   // opponent's piece
		"同歩(77)",    // 「同」 is not used
		"投了",        // resignation is not a move
		"７六歩(77)余計", // trailing text
	}
	for _, text := range bad {
		if m, err := s.ParseMove(text); err == nil {
			t.Errorf("ParseMove(%q) = %+v, want error", text, m)
		}
	}
}

func TestFormatParseRoundTripRandomGames(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for g := 0; g < 50; g++ {
		s := NewGame(10, 100)
		for s.Result() == Ongoing {
			moves := s.Legal()
			m := moves[rng.Intn(len(moves))]
			text, err := s.FormatMove(m)
			if err != nil {
				t.Fatalf("FormatMove(%+v): %v", m, err)
			}
			back, err := s.ParseMove(text)
			if err != nil || back != m {
				t.Fatalf("round trip of %+v via %q = %+v, %v", m, text, back, err)
			}
			mustApply(t, s, m)
		}
	}
}
