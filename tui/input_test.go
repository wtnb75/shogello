package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shogello/engine"
)

var (
	keyUp    = tea.KeyPressMsg{Code: tea.KeyUp}
	keyDown  = tea.KeyPressMsg{Code: tea.KeyDown}
	keyLeft  = tea.KeyPressMsg{Code: tea.KeyLeft}
	keyRight = tea.KeyPressMsg{Code: tea.KeyRight}
	keyEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyEsc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyS     = tea.KeyPressMsg{Code: 's', Text: "s"}
	keyY     = tea.KeyPressMsg{Code: 'y', Text: "y"}
	keyN     = tea.KeyPressMsg{Code: 'n', Text: "n"}
)

// at is the square with the usual file (1-9) and rank (1-9) numbers.
func at(file, rank int) engine.Square {
	return engine.Square((rank-1)*engine.Size + engine.Size - file)
}

func position(t *testing.T, text string) *engine.State {
	t.Helper()
	s, err := engine.ParsePosition(text)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// press sends keys and returns the moves the component reported.
func press(in Input, keys ...tea.KeyPressMsg) (Input, []engine.Move) {
	var moves []engine.Move
	for _, k := range keys {
		next, mv, ok := in.Update(k)
		in = next
		if ok {
			moves = append(moves, mv)
		}
	}
	return in, moves
}

// moveTo moves the cursor to a square with the arrow keys.
func moveTo(t *testing.T, in Input, q engine.Square) Input {
	t.Helper()
	x, y := q.XY()
	for range engine.Size {
		cx, cy := in.Cursor().XY()
		var keys []tea.KeyPressMsg
		if cx < x {
			keys = append(keys, keyRight)
		} else if cx > x {
			keys = append(keys, keyLeft)
		}
		if cy < y {
			keys = append(keys, keyDown)
		} else if cy > y {
			keys = append(keys, keyUp)
		}
		in, _ = press(in, keys...)
	}
	if in.Cursor() != q {
		t.Fatalf("cursor %d, want %d", in.Cursor(), q)
	}
	return in
}

func choose(t *testing.T, in Input, q engine.Square) (Input, []engine.Move) {
	t.Helper()
	return press(moveTo(t, in, q), keyEnter)
}

// cell is the text of a square as a terminal without colors shows it.
func cell(t *testing.T, in Input, q engine.Square) string {
	t.Helper()
	x, y := q.XY()
	line := strings.Split(ansi.Strip(in.Board()), "\n")[y+2]
	row := []rune(line)[1:] // the left border
	col := 0
	var b strings.Builder
	for _, r := range row {
		if col >= x*6 && col < (x+1)*6 {
			b.WriteRune(r)
		}
		col += ansi.StringWidth(string(r))
	}
	return b.String()
}

// targets lists the squares that have the destination mark.
func targets(t *testing.T, in Input) []engine.Square {
	t.Helper()
	var qs []engine.Square
	for q := range engine.Square(engine.NumSq) {
		if strings.Contains(cell(t, in, q), "#") {
			qs = append(qs, q)
		}
	}
	return qs
}

func none(t *testing.T, moves []engine.Move) {
	t.Helper()
	if len(moves) != 0 {
		t.Fatalf("moves %+v, want none", moves)
	}
}

func one(t *testing.T, moves []engine.Move, want engine.Move) {
	t.Helper()
	if len(moves) != 1 || moves[0] != want {
		t.Fatalf("moves %+v, want %+v", moves, want)
	}
}

func TestCursor(t *testing.T) {
	in := NewInput(engine.NewGame(10, 100), false)
	start := in.Cursor()
	in, moves := press(in, keyUp, keyLeft)
	none(t, moves)
	if x, y := start.XY(); in.Cursor() != engine.Square((y-1)*engine.Size+x-1) {
		t.Errorf("cursor %d from %d", in.Cursor(), start)
	}
	for range 12 {
		in, _ = press(in, keyUp, keyLeft)
	}
	if in.Cursor() != at(9, 1) {
		t.Errorf("upper left: %d", in.Cursor())
	}
	for range 12 {
		in, _ = press(in, keyDown, keyRight)
	}
	if in.Cursor() != at(1, 9) {
		t.Errorf("lower right: %d", in.Cursor())
	}
}

func TestMove(t *testing.T) {
	s := engine.NewGame(10, 100)
	in := NewInput(s, false)
	in, moves := choose(t, in, at(7, 7))
	none(t, moves)
	if got := targets(t, in); len(got) != 1 || got[0] != at(7, 6) {
		t.Fatalf("targets %v", got)
	}
	if !strings.Contains(in.Status(), "行き先") {
		t.Errorf("status %q", in.Status())
	}
	in, moves = choose(t, in, at(7, 6))
	one(t, moves, engine.Move{From: at(7, 7), To: at(7, 6)})
	if got := targets(t, in); len(got) != 0 {
		t.Errorf("marks left after the move: %v", got)
	}
	if s.Ply() != 0 {
		t.Error("the component played the move")
	}

	// The next position is given by the caller; white moves now.
	if err := s.Apply(moves[0]); err != nil {
		t.Fatal(err)
	}
	cursor := in.Cursor()
	in.SetPosition(s)
	if in.Cursor() != cursor {
		t.Errorf("cursor moved to %d", in.Cursor())
	}
	in, moves = choose(t, in, at(7, 6)) // black's piece
	none(t, moves)
	if got := targets(t, in); len(got) != 0 {
		t.Errorf("selected the opponent's piece: %v", got)
	}
	in, _ = choose(t, in, at(3, 3))
	_, moves = choose(t, in, at(3, 4))
	one(t, moves, engine.Move{From: at(3, 3), To: at(3, 4)})
}

func TestIllegalMoves(t *testing.T) {
	in := NewInput(engine.NewGame(10, 100), false)
	// A piece of the mover without a legal move says so: the knight on 8九.
	in, stuck := choose(t, in, at(8, 9))
	none(t, stuck)
	if len(targets(t, in)) != 0 || !strings.Contains(in.Status(), "その駒は動かせません") {
		t.Errorf("status %q, targets %v", in.Status(), targets(t, in))
	}
	// An empty square and the opponent's piece cannot be selected.
	for _, q := range []engine.Square{at(5, 5), at(5, 3)} {
		var moves []engine.Move
		in, moves = choose(t, in, q)
		none(t, moves)
		if got := targets(t, in); len(got) != 0 {
			t.Errorf("%d: targets %v", q, got)
		}
	}
	// A square that the piece cannot reach gives no move and keeps the piece.
	in, _ = choose(t, in, at(7, 7))
	in, moves := choose(t, in, at(7, 5))
	none(t, moves)
	if len(targets(t, in)) != 1 || !strings.Contains(in.Status(), "指せません") {
		t.Errorf("status %q, targets %v", in.Status(), targets(t, in))
	}
	// Another piece of the mover replaces the selection.
	in, _ = choose(t, in, at(2, 8))
	if len(targets(t, in)) < 2 || !strings.Contains(cell(t, in, at(2, 8)), "=") || strings.Contains(cell(t, in, at(7, 7)), "=") {
		t.Errorf("not reselected:\n%s", in.Board())
	}
	// Enter on the selected piece and Esc cancel the selection.
	in, _ = choose(t, in, at(2, 8))
	if len(targets(t, in)) != 0 {
		t.Error("Enter did not cancel")
	}
	in, _ = choose(t, in, at(7, 7))
	in, _ = press(in, keyEsc)
	if len(targets(t, in)) != 0 {
		t.Error("Esc did not cancel")
	}
	_, moves = choose(t, in, at(7, 6))
	none(t, moves)
}

// Black holds a stone, but no drop flips anything.
const noDropPosition = "k8/9/9/9/9/9/9/9/8K b 1 0 0 100"

func TestDrop(t *testing.T) {
	// The black piece on 5三 closes the line behind the white pawn on 5四.
	s := position(t, "k8/9/4G4/4p4/9/9/9/9/8K b 1 0 0 100")
	in := NewInput(s, false)
	in, moves := press(in, keyS)
	none(t, moves)
	if !strings.Contains(in.Status(), "石を打つ場所") {
		t.Errorf("status %q", in.Status())
	}
	got := targets(t, in)
	var want []engine.Square
	for _, m := range s.Legal() {
		if m.IsDrop() {
			want = append(want, m.To)
		}
	}
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Fatalf("targets %v, want %v", got, want)
	}
	in, moves = choose(t, in, at(1, 1)) // flips nothing
	none(t, moves)
	if !strings.Contains(in.Status(), "打てません") {
		t.Errorf("status %q", in.Status())
	}
	_, moves = choose(t, in, at(5, 5))
	one(t, moves, engine.Move{From: engine.NoSquare, To: at(5, 5)})

	// s again and Esc leave the drop mode.
	for _, key := range []tea.KeyPressMsg{keyS, keyEsc} {
		in := NewInput(s, false)
		in, _ = press(in, keyS, key)
		if len(targets(t, in)) != 0 {
			t.Errorf("%v: still dropping", key)
		}
		_, moves = choose(t, in, at(5, 5))
		none(t, moves)
	}
}

func TestDropWithoutStones(t *testing.T) {
	for _, pos := range []string{"k8/9/4G4/4p4/9/9/9/9/8K b 0 0 0 100", noDropPosition} {
		in := NewInput(position(t, pos), false)
		in, _ = press(in, keyS)
		if len(targets(t, in)) != 0 || !strings.Contains(in.Status(), "打てる場所がありません") {
			t.Errorf("%s: status %q", pos, in.Status())
		}
		_, moves := choose(t, in, at(5, 6))
		none(t, moves)
	}
}

func TestPromotion(t *testing.T) {
	const pos = "k8/9/9/4S4/9/9/9/9/8K b 0 0 0 100"
	from, to := at(5, 4), at(5, 3)
	for _, tc := range []struct {
		key     tea.KeyPressMsg
		promote bool
	}{{keyY, true}, {keyN, false}} {
		in := NewInput(position(t, pos), false)
		in, _ = choose(t, in, from)
		in, moves := choose(t, in, to)
		none(t, moves)
		if !in.Asking() || !strings.Contains(in.Status(), "成りますか") {
			t.Fatalf("asking %v, status %q", in.Asking(), in.Status())
		}
		// Other keys wait for the answer.
		cursor := in.Cursor()
		in, moves = press(in, keyLeft, keyEnter, keyS)
		none(t, moves)
		if in.Cursor() != cursor {
			t.Error("the cursor moved while asking")
		}
		if !in.Asking() {
			t.Error("another key ended the question")
		}
		in, moves = press(in, tc.key)
		one(t, moves, engine.Move{From: from, To: to, Promote: tc.promote})
		if in.Asking() {
			t.Errorf("%v: still asking", tc.key)
		}
		_, moves = press(in, keyY, keyN)
		none(t, moves)
	}

	in := NewInput(position(t, pos), false)
	in, _ = choose(t, in, from)
	in, _ = choose(t, in, to)
	in, moves := press(in, keyEsc)
	none(t, moves)
	if in.Asking() {
		t.Error("still asking after Esc")
	}
	in, moves = press(in, keyY)
	none(t, moves)
	if len(targets(t, in)) != 0 {
		t.Error("Esc did not cancel")
	}
}

func TestOnlyOneChoiceDoesNotAsk(t *testing.T) {
	for _, tc := range []struct {
		name, pos string
		move      engine.Move
	}{
		{"forced", "k8/4P4/9/9/9/9/9/9/8K b 0 0 0 100", engine.Move{From: at(5, 2), To: at(5, 1), Promote: true}},
		{"last move", "k8/9/9/4S4/9/9/9/9/8K b 0 0 99 100", engine.Move{From: at(5, 4), To: at(5, 3)}},
		{"white", "k8/9/9/9/9/9/9/4p4/8K w 0 0 1 100", engine.Move{From: at(5, 8), To: at(5, 9), Promote: true}},
	} {
		in := NewInput(position(t, tc.pos), false)
		in, _ = choose(t, in, tc.move.From)
		_, moves := choose(t, in, tc.move.To)
		if len(moves) != 1 || moves[0] != tc.move {
			t.Errorf("%s: moves %+v", tc.name, moves)
		}
	}
}

func TestGameOver(t *testing.T) {
	s := position(t, "k8/9/9/4S4/9/9/9/9/8K b 1 0 0 100")
	in := NewInput(s, false)
	in, _ = choose(t, in, at(5, 4))
	over := engine.NewGame(10, 1)
	if err := over.Apply(over.Legal()[0]); err != nil {
		t.Fatal(err)
	}
	in.SetPosition(over)
	if len(targets(t, in)) != 0 {
		t.Error("selection kept for a new position")
	}
	in, moves := choose(t, in, at(3, 3))
	none(t, moves)
	in, moves = press(in, keyS, keyEnter)
	none(t, moves)
}

// The cursor and the marks are characters, so they show without colors.
func TestMarks(t *testing.T) {
	// The black rook on 5五 can capture the white pawn on 5三.
	const pos = "k8/9/4p4/9/4R4/9/9/9/8K b 0 0 0 100"
	for _, tc := range []struct {
		ascii                          bool
		black, white, empty, sel, take string
	}{
		{false, " 飛 ", "v歩 ", " .  ", " 飛=", "v歩#"},
		{true, "  R ", "  p ", "  . ", "  R=", "  p#"},
	} {
		in := NewInput(position(t, pos), tc.ascii)
		check := func(q engine.Square, want string) {
			t.Helper()
			if got := cell(t, in, q); got != want {
				t.Errorf("ascii=%v square %d: %q, want %q", tc.ascii, q, got, want)
			}
		}
		for _, c := range []struct {
			q    engine.Square
			text string
		}{{at(5, 5), tc.black}, {at(5, 3), tc.white}, {at(5, 4), tc.empty}} {
			check(c.q, " "+c.text+" ")
			in = moveTo(t, in, c.q)
			check(c.q, "["+c.text+"]")
		}
		in, _ = choose(t, in, at(5, 5))
		check(at(5, 5), "["+tc.sel+"]")
		check(at(5, 3), " "+tc.take+" ")
		target := strings.TrimSuffix(tc.empty, " ") + "#"
		check(at(5, 4), " "+target+" ")
		in = moveTo(t, in, at(5, 4))
		check(at(5, 4), "["+target+"]")
		check(at(5, 5), " "+tc.sel+" ")
		in = moveTo(t, in, at(5, 3))
		check(at(5, 3), "["+tc.take+"]")
		if tc.ascii && nonASCII.MatchString(in.Board()) {
			t.Errorf("non-ASCII board:\n%s", in.Board())
		}
	}
}

func TestInputBoardAligned(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		in := NewInput(engine.NewGame(10, 100), ascii)
		for _, q := range []engine.Square{at(9, 1), at(1, 9)} {
			in = moveTo(t, in, q)
			lines := strings.Split(ansi.Strip(in.Board()), "\n")
			width := ansi.StringWidth(lines[1])
			if width > 80 {
				t.Errorf("width %d", width)
			}
			for _, line := range lines[1:] {
				row := line[:strings.LastIndexAny(line, "|+")+1]
				if got := ansi.StringWidth(row); got != width {
					t.Errorf("ascii=%v: width %d, want %d: %q", ascii, got, width, line)
				}
			}
		}
	}
}

// Until the next position is set, the old moves cannot be entered again.
func TestOneMovePerPosition(t *testing.T) {
	in := NewInput(engine.NewGame(10, 100), false)
	in, _ = choose(t, in, at(7, 7))
	in, moves := choose(t, in, at(7, 6))
	one(t, moves, engine.Move{From: at(7, 7), To: at(7, 6)})
	in, _ = choose(t, in, at(2, 7))
	_, moves = choose(t, in, at(2, 6))
	none(t, moves)
}

func TestDropKeyKeepsSelectionWithoutDrop(t *testing.T) {
	in := NewInput(engine.NewGame(10, 100), false)
	in, _ = choose(t, in, at(7, 7))
	in, _ = press(in, keyS)
	if len(targets(t, in)) != 1 || !strings.Contains(in.Status(), "打てる場所がありません") {
		t.Errorf("status %q, targets %v", in.Status(), targets(t, in))
	}
}

// A flip is marked in the right column of the cell, beside the marks of the
// selection and the targets. The cursor takes that column.
func TestFlippedMarkOnInput(t *testing.T) {
	// The black rook on 5五 can capture the white pawn on 5三.
	s := position(t, "k8/9/4p4/9/4R4/9/9/9/8K b 0 0 0 100")
	var flipped [engine.NumSq]bool
	for _, q := range []engine.Square{at(5, 5), at(5, 3), at(9, 1), at(5, 4)} {
		flipped[q] = true
	}
	in := NewInput(s, false)
	in.SetFlipped(flipped)
	check := func(q engine.Square, want string) {
		t.Helper()
		if got := cell(t, in, q); got != want {
			t.Errorf("square %d: %q, want %q", q, got, want)
		}
	}
	check(at(9, 1), " v玉 *")
	check(at(5, 4), "  .   ") // no piece, no mark
	in, _ = choose(t, in, at(5, 5))
	check(at(5, 5), "[ 飛=]")
	check(at(5, 3), " v歩#*")
	in = moveTo(t, in, at(5, 3))
	check(at(5, 3), "[v歩#]")
	check(at(5, 5), "  飛=*")

	in.SetPosition(s)
	if board := ansi.Strip(in.Board()); strings.Contains(board, "*") {
		t.Errorf("marks left for a new position:\n%s", board)
	}
}
