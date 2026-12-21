package kifu

import (
	"errors"
	"math/rand"
	"strings"
	"testing"

	"shogello/engine"
)

const sample = "# shogello棋譜 v1\n" +
	"# 持ち石：10　手数上限：100\n" +
	"手合割：平手\n" +
	"先手：あなた\n" +
	"後手：CPU\n" +
	"手数----指手---------\n" +
	"   1 ７六歩(77)\n" +
	"   2 ３四歩(33)\n" +
	"   3 ２二角成(88)\n" +
	"   4 ２二銀(31)"

var sampleMoves = []string{"７六歩(77)", "３四歩(33)", "２二角成(88)", "２二銀(31)"}

var sampleHeader = Header{Stones: 10, MoveLimit: 100, Black: "あなた", White: "CPU"}

func TestWriteSample(t *testing.T) {
	if got := Write(sampleHeader, sampleMoves, engine.Ongoing); got != sample {
		t.Errorf("Write =\n%s\nwant\n%s", got, sample)
	}
}

func TestWriteResultLine(t *testing.T) {
	cases := []struct {
		res  engine.Result
		want string
	}{
		{engine.BlackWin, "\nまで4手で先手の勝ち"},
		{engine.WhiteWin, "\nまで4手で後手の勝ち"},
		{engine.Draw, "\nまで4手で引き分け"},
	}
	for _, c := range cases {
		if got := Write(sampleHeader, sampleMoves, c.res); got != sample+c.want {
			t.Errorf("result %v: tail = %q", c.res, got[len(sample):])
		}
	}
}

func TestWriteWidthAndNoTrailingNewline(t *testing.T) {
	moves := make([]string, 12)
	for i := range moves {
		moves[i] = "７六歩(77)"
	}
	out := Write(sampleHeader, moves, engine.Ongoing)
	if !strings.Contains(out, "\n  12 ７六歩(77)") {
		t.Errorf("move numbers must be right-aligned to width 4: %q", out)
	}
	if strings.HasSuffix(out, "\n") {
		t.Error("kifu must not end with a newline")
	}
}

func TestParseSample(t *testing.T) {
	s, h, moves, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	if h != sampleHeader {
		t.Errorf("header = %+v, want %+v", h, sampleHeader)
	}
	if len(moves) != 4 || s.Ply() != 4 || s.Result() != engine.Ongoing {
		t.Errorf("moves=%d ply=%d result=%v", len(moves), s.Ply(), s.Result())
	}
}

func TestRenderParseRoundTripRandomGames(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	for g := 0; g < 30; g++ {
		s := engine.NewGame(10, 100)
		var moves []engine.Move
		for s.Result() == engine.Ongoing {
			legal := s.Legal()
			m := legal[rng.Intn(len(legal))]
			moves = append(moves, m)
			if err := s.Apply(m); err != nil {
				t.Fatal(err)
			}
		}
		h := Header{Stones: 10, MoveLimit: 100, Black: "a", White: "b"}
		text, err := Render(h, moves)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(text, "\nまで") {
			t.Fatalf("finished game must have a result line:\n%s", text[len(text)-80:])
		}
		got, gh, gm, err := Parse(text)
		if err != nil {
			t.Fatalf("game %d: %v", g, err)
		}
		if gh != h || len(gm) != len(moves) || got.Result() != s.Result() {
			t.Fatalf("game %d: header=%+v moves=%d result=%v; want %+v %d %v",
				g, gh, len(gm), got.Result(), h, len(moves), s.Result())
		}
		for i := range moves {
			if gm[i] != moves[i] {
				t.Fatalf("game %d move %d: %+v != %+v", g, i+1, gm[i], moves[i])
			}
		}
	}
}

func TestParseTolerates(t *testing.T) {
	_, _, want, err := Parse("７六歩(77)\n３四歩(33)")
	if err != nil {
		t.Fatal(err)
	}
	bodies := map[string]string{
		"CRLF and BOM":            "\ufeff# shogello棋譜 v1\r\n# 持ち石：10　手数上限：100\r\n   1 ７六歩(77)\r\n   2 ３四歩(33)\r\n",
		"blank lines":             "\n\n   1 ７六歩(77)\n\n   2 ３四歩(33)\n\n",
		"arabic rank":             "1 76歩(77)\n2 34歩(33)",
		"no move numbers":         "７六歩(77)\n３四歩(33)",
		"half-width digits":       "1 7六歩(77)\n2 3四歩(33)",
		"half-width header":       "# 持ち石:10 手数上限:100\n1 ７六歩(77)\n2 ３四歩(33)",
		"fu-narazu mark":          "1 ７六歩不成(77)\n2 ３四歩不成(33)",
		"turn marks before":       "▲７六歩(77)\n△３四歩(33)",
		"turn marks after number": "1 ▲７六歩(77)\n2 △３四歩(33)",
		"turn marks glued":        "1▲７六歩(77)\n2△３四歩(33)",
		"white square marks":      "☗７六歩(77)\n☖３四歩(33)",
		"result line ignored":     "1 ７六歩(77)\n2 ３四歩(33)\nまで2手で先手の勝ち",
		"other comments":          "# comment\n手合割：平手\n先手：x\n後手：y\n手数----指手---------\n1 ７六歩(77)\n2 ３四歩(33)",
		"wrong move numbers":      "9 ７六歩(77)\n9 ３四歩(33)",
	}
	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			s, _, moves, err := Parse(body)
			if err != nil {
				t.Fatal(err)
			}
			if len(moves) != 2 || s.Ply() != 2 || moves[0] != want[0] || moves[1] != want[1] {
				t.Fatalf("moves=%+v ply=%d, want %+v", moves, s.Ply(), want)
			}
		})
	}
}

func TestParseKingAndDragonVariants(t *testing.T) {
	// 王 is accepted for 玉.
	s, _, _, err := Parse("７六歩(77)\n３四歩(33)\n６八王(59)")
	if err != nil || s.Ply() != 3 {
		t.Fatalf("王: ply=%v err=%v", s, err)
	}
	if got := canonical("２二竜(22)"); got != "２二龍(22)" {
		t.Errorf("竜 → %q", got)
	}
}

func TestParseDefaultsAndHeaderValues(t *testing.T) {
	s, h, _, err := Parse("７六歩(77)")
	if err != nil {
		t.Fatal(err)
	}
	if h.Stones != 10 || h.MoveLimit != 100 || s.MoveLimit() != 100 || s.Stones(engine.White) != 10 {
		t.Errorf("defaults: header=%+v limit=%d", h, s.MoveLimit())
	}
	s, h, _, err = Parse("# 持ち石：3　手数上限：50\n７六歩(77)")
	if err != nil {
		t.Fatal(err)
	}
	if h.Stones != 3 || h.MoveLimit != 50 || s.MoveLimit() != 50 || s.Stones(engine.Black) != 3 {
		t.Errorf("header values not applied: header=%+v", h)
	}
}

func TestParseRejects(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		wantLine int
		wantPly  int
	}{
		{"illegal move", "7六歩(77)\n５五歩(77)", 2, 2},
		{"wrong piece name", "７六金(77)", 1, 1},
		{"empty origin", "７六歩(55)", 1, 1},
		{"opponent piece", "３四歩(33)", 1, 1},
		{"move after game end", "# 持ち石：0　手数上限：1\n７六歩(77)\n３四歩(33)", 3, 2},
		{"other version", "# shogello棋譜 v2\n７六歩(77)", 1, 0},
		{"resignation", "７六歩(77)\n投了", 2, 2},
		{"same-square marker", "７六歩(77)\n同歩(33)", 2, 2},
		{"missing origin", "７六歩(77)\n３四歩", 2, 2},
		{"non-integer stones", "# 持ち石：x　手数上限：100", 1, 0},
		{"non-integer limit", "# 持ち石：10　手数上限：y", 1, 0},
		{"zero limit", "# 持ち石：10　手数上限：0", 1, 0},
		{"negative stones", "# 持ち石：-1　手数上限：100", 1, 0},
		{"garbage", "hello world", 1, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, _, err := Parse(c.text)
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %v, want *ParseError", err)
			}
			if pe.Line != c.wantLine || pe.Ply != c.wantPly {
				t.Errorf("error at line %d ply %d (%s), want line %d ply %d", pe.Line, pe.Ply, pe.Msg, c.wantLine, c.wantPly)
			}
			if !strings.Contains(err.Error(), "line") {
				t.Errorf("error text should mention the line: %q", err.Error())
			}
		})
	}
}
