package engine_test

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
	"unicode"

	"shogello/engine"
)

const initial = "lnsgkgsnl/1r5b1/ppppppppp/9/9/9/PPPPPPPPP/1B5R1/LNSGKGSNL b 10 10 0 100"

func TestPositionOfNewGame(t *testing.T) {
	if got := engine.NewGame(10, 100).Position(); got != initial {
		t.Errorf("Position() = %q, want %q", got, initial)
	}
}

// same fails unless the two states agree on everything a position holds.
func same(t *testing.T, got, want *engine.State) {
	t.Helper()
	for q := range engine.Square(engine.NumSq) {
		if got.At(q) != want.At(q) {
			t.Fatalf("square %d: %v, want %v (%s)", q, got.At(q), want.At(q), want.Position())
		}
	}
	for _, c := range []engine.Color{engine.Black, engine.White} {
		if got.Stones(c) != want.Stones(c) {
			t.Fatalf("stones of %v: %d, want %d", c, got.Stones(c), want.Stones(c))
		}
	}
	if got.Turn() != want.Turn() || got.Ply() != want.Ply() || got.MoveLimit() != want.MoveLimit() {
		t.Fatalf("turn, ply, limit: %v %d %d, want %v %d %d", got.Turn(), got.Ply(), got.MoveLimit(),
			want.Turn(), want.Ply(), want.MoveLimit())
	}
	if got.Result() != want.Result() || got.EndReason() != want.EndReason() {
		t.Fatalf("result: %v %v, want %v %v", got.Result(), got.EndReason(), want.Result(), want.EndReason())
	}
	if !slices.Equal(got.Legal(), want.Legal()) {
		t.Fatalf("legal moves differ (%s)", want.Position())
	}
}

func TestPositionRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for range 30 {
		s := engine.NewGame(10, 100)
		for s.Result() == engine.Ongoing {
			got, err := engine.ParsePosition(s.Position())
			if err != nil {
				t.Fatalf("ParsePosition(%q): %v", s.Position(), err)
			}
			same(t, got, s)
			legal := s.Legal()
			if err := s.Apply(legal[rng.Intn(len(legal))]); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// A parsed position plays on like any other, and Undo returns to it.
func TestParsedPositionApplyUndo(t *testing.T) {
	s, err := engine.ParsePosition(initial)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range s.Legal() {
		if err := s.Apply(m); err != nil {
			t.Fatal(err)
		}
		s.Undo()
	}
	if got := s.Position(); got != initial {
		t.Errorf("after Apply and Undo: %q", got)
	}
}

// Kings alone, one of them shut in by its own pieces that cannot move: the game is over.
func TestParsePositionWithoutLegalMove(t *testing.T) {
	s, err := engine.ParsePosition("4k4/9/9/9/9/9/9/OO7/KO7 b 0 0 10 100")
	if err != nil {
		t.Fatal(err)
	}
	if s.Result() != engine.WhiteWin || s.EndReason() != engine.NoMoves {
		t.Errorf("result %v, reason %v", s.Result(), s.EndReason())
	}
}

func TestParsePositionErrors(t *testing.T) {
	board := strings.Fields(initial)[0]
	with := func(field int, value string) string {
		f := strings.Fields(initial)
		f[field] = value
		return strings.Join(f, " ")
	}
	for name, tc := range map[string]struct{ text, want string }{
		"empty":             {"", "6 fields"},
		"missing field":     {board + " b 10 10 0", "6 fields"},
		"extra field":       {initial + " x", "6 fields"},
		"few ranks":         {with(0, "4k4/9/9/9/9/9/9/4K4"), "9 ranks"},
		"many ranks":        {with(0, board+"/9"), "9 ranks"},
		"short rank":        {with(0, "4k4/8/9/9/9/9/9/9/4K4"), "rank 2"},
		"long rank":         {with(0, "4k4/9P/9/9/9/9/9/9/4K4"), "rank 2"},
		"long run":          {with(0, "4k4/55/9/9/9/9/9/9/4K4"), "rank 2"},
		"zero run":          {with(0, "4k4/09/9/9/9/9/9/9/4K4"), "unknown piece"},
		"unknown piece":     {with(0, "4k4/4x4/9/9/9/9/9/9/4K4"), "unknown piece"},
		"dot":               {with(0, "4k4/4.4/9/9/9/9/9/9/4K4"), "unknown piece"},
		"control character": {with(0, "4k4/4\x1b4/9/9/9/9/9/9/4K4"), "unknown piece"},
		"no black king":     {with(0, "4k4/9/9/9/9/9/9/9/9"), "king"},
		"no white king":     {with(0, "9/9/9/9/9/9/9/9/4K4"), "king"},
		"two black kings":   {with(0, "4k4/9/9/9/9/9/9/9/3KK4"), "king"},
		"turn":              {with(1, "x"), "side to move"},
		"black stones":      {with(2, "-1"), "stones"},
		"white stones":      {with(3, "a\x1b"), "stones"},
		"negative ply":      {with(4, "-1"), "moves played"},
		"ply at limit":      {with(4, "100"), "move limit"},
		"zero limit":        {with(5, "0"), "move limit"},
		"huge number":       {with(5, "99999999999999999999"), "move limit"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := engine.ParsePosition(tc.text)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want one with %q", err, tc.want)
			}
			if strings.ContainsFunc(err.Error(), unicode.IsControl) {
				t.Errorf("the error carries a control character: %q", err)
			}
		})
	}
}

func TestWithMoveLimit(t *testing.T) {
	s := engine.NewGame(10, 100)
	got := s.WithMoveLimit(1)
	if got.MoveLimit() != 1 || s.MoveLimit() != 100 {
		t.Fatalf("limits %d and %d", got.MoveLimit(), s.MoveLimit())
	}
	if err := got.Apply(got.Legal()[0]); err != nil {
		t.Fatal(err)
	}
	if got.EndReason() != engine.MoveLimitReached || s.Ply() != 0 {
		t.Errorf("end %v, ply of the original %d", got.EndReason(), s.Ply())
	}
}
