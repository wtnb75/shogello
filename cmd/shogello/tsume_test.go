package main

import (
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shogello/engine"
)

// Problems as shogello-tsume wrote them.
const (
	// White to move mates in 1.
	mate1White = `{"stones":10,"move_limit":100,"position":"ln1g1gsnl/1rsk5/pppppp1op/7p1/2P6/9/PP1PPPPPL/6R2/bKOGOGSN1 w 13 10 21 100","turn":"white","plies":1,"solution":["１九石打"],"source":"b.kifu"}`
	// Black to move mates in 3.
	mate3Black = `{"stones":10,"move_limit":100,"position":"lns2ksnl/1r1g1g1b1/ppppppHpp/9/9/2P5P/PP1PPPPP1/2S4R1/LN1GKGSNL b 11 10 8 100","turn":"black","plies":3,"solution":["５一石打","６一石打","４一金(42)"],"source":"a.kifu"}`
)

var (
	keyN = tea.KeyPressMsg{Code: 'n', Text: "n"}
	keyP = tea.KeyPressMsg{Code: 'p', Text: "p"}
)

func loadTsume(t *testing.T, text string) tsumeModel {
	t.Helper()
	m, err := newTsumeModel(text, false)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func sendTsume(m tsumeModel, msgs ...tea.Msg) (tsumeModel, tea.Cmd) {
	var cmd tea.Cmd
	for _, msg := range msgs {
		var next tea.Model
		next, cmd = m.Update(msg)
		m = next.(tsumeModel)
	}
	return m, cmd
}

func plainTsume(m tsumeModel) string { return ansi.Strip(m.View().Content) }

func wantShown(t *testing.T, m tsumeModel, wants ...string) {
	t.Helper()
	v := plainTsume(m)
	for _, want := range wants {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
}

func TestTsumeSolution(t *testing.T) {
	m := loadTsume(t, mate3Black+"\n")
	wantShown(t, m, "解: 0/3手", "直前の手: なし", "後手: 持ち石 10", "先手: 持ち石 11", "v玉 ")
	start := plainTsume(m)

	m, _ = sendTsume(m, keyLeft)
	if plainTsume(m) != start {
		t.Error("left moved before the start")
	}
	m, _ = sendTsume(m, keyRight)
	wantShown(t, m, "解: 1/3手", "直前の手: 先手 ５一石打", "先手: 持ち石 10")
	if plainTsume(m) == start {
		t.Error("right did not move")
	}
	m, _ = sendTsume(m, keyRight, keyRight)
	wantShown(t, m, "解: 3/3手", "直前の手: 先手 ４一金(42)")
	end := plainTsume(m)
	if m, _ = sendTsume(m, keyRight); plainTsume(m) != end {
		t.Error("right moved past the end")
	}
	if m, _ = sendTsume(m, keyLeft, keyLeft, keyLeft); plainTsume(m) != start {
		t.Error("left did not go back to the start")
	}
}

func TestTsumeFlippedMark(t *testing.T) {
	m := loadTsume(t, mate3Black)
	flips := 0
	for range 3 {
		m, _ = sendTsume(m, keyRight)
		f := &m.problems[m.cur].frames[m.pos]
		for _, flipped := range f.flipped {
			if flipped {
				flips++
			}
		}
	}
	m, _ = sendTsume(m, keyLeft, keyLeft, keyLeft)
	if flips == 0 {
		t.Fatal("the fixture flips no piece")
	}
	for range 3 {
		m, _ = sendTsume(m, keyRight)
		f := &m.problems[m.cur].frames[m.pos]
		marks := 0
		for _, flipped := range f.flipped {
			if flipped {
				marks++
			}
		}
		// One "*" for each flipped piece, and one in the legend.
		if got := strings.Count(plainTsume(m), "*"); got != marks+1 {
			t.Errorf("move %d: %d marks, want %d\n%s", m.pos, got, marks+1, plainTsume(m))
		}
	}
}

func TestTsumeProblems(t *testing.T) {
	m := loadTsume(t, mate1White+"\n"+mate3Black+"\n")
	first := plainTsume(m)
	if m, _ = sendTsume(m, keyP); plainTsume(m) != first {
		t.Error("p moved before the first problem")
	}
	// At the first problem, p keeps the place in the solution.
	if m, _ = sendTsume(m, keyRight, keyP); m.cur != 0 || m.pos != 1 {
		t.Errorf("p at the first problem: problem %d, move %d", m.cur, m.pos)
	}
	m, _ = sendTsume(m, keyN)
	wantShown(t, m, "問題 2/2", "解: 0/3手")
	// At the last problem, n keeps the place in the solution.
	if m, _ = sendTsume(m, keyRight, keyN); m.cur != 1 || m.pos != 1 {
		t.Errorf("n at the last problem: problem %d, move %d", m.cur, m.pos)
	}
	if m, _ = sendTsume(m, keyP); plainTsume(m) != first {
		t.Errorf("p did not show the start of the first problem:\n%s", plainTsume(m))
	}
}

func TestTsumeViewContents(t *testing.T) {
	m := loadTsume(t, mate1White+"\n"+mate3Black)
	wantShown(t, m, "問題 1/2", "手番: 後手", "詰みまで 1手", "元の棋譜: b.kifu")
	m, _ = sendTsume(m, keyN)
	wantShown(t, m, "問題 2/2", "手番: 先手", "詰みまで 3手", "元の棋譜: a.kifu")
	// The side of the problem stays while its solution is followed.
	m, _ = sendTsume(m, keyRight)
	wantShown(t, m, "手番: 先手", "詰みまで 3手")
	if n := strings.Count(plainTsume(m), "\n"); n >= 24 {
		t.Errorf("view is %d lines", n+1)
	}

	ascii, err := newTsumeModel(mate3Black, true)
	if err != nil {
		t.Fatal(err)
	}
	wantShown(t, ascii, "  k ", "  K ", "小文字: 後手")
}

func TestTsumeQuit(t *testing.T) {
	for _, key := range []tea.Msg{keyQ, keyCtrlC} {
		_, cmd := sendTsume(loadTsume(t, mate3Black), key)
		if cmd == nil {
			t.Fatalf("%v: no command", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("%v did not quit", key)
		}
	}
}

func TestTsumeRun(t *testing.T) {
	var got []tsumeModel
	start := func(m tea.Model) error {
		got = append(got, m.(tsumeModel))
		return nil
	}
	path := writeFile(t, mate1White+"\r\n"+mate3Black+"\r\n")
	var stderr strings.Builder
	for _, args := range [][]string{{"tsume", path}, {"tsume", "--ascii", path}} {
		if code := run(args, &stderr, start); code != 0 {
			t.Fatalf("%v: code %d: %s", args, code, stderr.String())
		}
	}
	if len(got) != 2 || got[0].ascii || !got[1].ascii || len(got[0].problems) != 2 {
		t.Fatalf("models %v", got)
	}
}

// cut leaves only the first move of the solution of mate3Black, which does not
// end the game.
func cut(line string) string {
	line = strings.Replace(line, `,"６一石打","４一金(42)"`, "", 1)
	return strings.Replace(line, `"plies":3`, `"plies":1`, 1)
}

// atMoveLimit makes the first move of mate3Black reach the move limit, where
// Black wins on pieces.
func atMoveLimit(line string) string {
	return strings.Replace(cut(line), " 8 100", " 8 9", 1)
}

// The fixture of the move limit has to be a win of the attacker, or it would
// only test that a solution that does not win is refused.
func TestTsumeMoveLimitFixture(t *testing.T) {
	var in struct {
		Position string
		Solution []string
	}
	if err := json.Unmarshal([]byte(atMoveLimit(mate3Black)), &in); err != nil {
		t.Fatal(err)
	}
	s, err := engine.ParsePosition(in.Position)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Solution) != 1 {
		t.Fatalf("solution %v", in.Solution)
	}
	mv, err := s.ParseMove(in.Solution[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(mv); err != nil {
		t.Fatal(err)
	}
	if s.Result() != engine.BlackWin || s.EndReason() != engine.MoveLimitReached {
		t.Fatalf("result %v, reason %v", s.Result(), s.EndReason())
	}
}

func TestTsumeValidLines(t *testing.T) {
	bare := strings.Replace(mate3Black, `"turn":"black","plies":3,`, "", 1)
	if bare == mate3Black {
		t.Fatal("turn and plies were not removed")
	}
	for name, line := range map[string]string{
		"as shogello-tsume writes it, black": mate3Black,
		"as shogello-tsume writes it, white": mate1White,
		"without turn and plies":             bare,
		"mate by no legal move":              noMoves1,
	} {
		if _, err := newTsumeModel(line+"\n", false); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTsumeInvalidFile(t *testing.T) {
	start := func(tea.Model) error {
		t.Error("started")
		return nil
	}
	// line2 is a file whose second line is the given one.
	line2 := func(line string) string { return mate3Black + "\n" + line + "\n" }
	replace := func(old, to string) string { return line2(strings.Replace(mate3Black, old, to, 1)) }
	for _, tc := range []struct {
		name, text, want string
	}{
		{"not JSON", line2("５一石打"), "line 2: "},
		{"blank line", mate3Black + "\n\n" + mate3Black, "line 2: "},
		{"two blank lines at the end", mate3Black + "\n\n", "line 2: "},
		{"bad position", replace(" b 11", " x 11"), "line 2: position: "},
		{"no position", line2(`{"solution":["５一石打"]}`), "line 2: position: "},
		{"no solution", replace(`["５一石打","６一石打","４一金(42)"]`, `[]`), "line 2: no solution"},
		{"illegal move", replace("６一石打", "５一石打"), `line 2: move 2 of the solution: illegal move "５一石打"`},
		{"unreadable move", replace("６一石打", "pass"), "line 2: move 2 of the solution: "},
		{"move after the end", replace(`"４一金(42)"`, `"４一金(42)","９四歩(93)","９六歩(97)"`), "line 2: move 4 of the solution: the game is already over"},
		{"control characters in a move", replace("６一石打", `\u001b[2J`), "line 2: "},
		{"control characters in a position", replace(" b 11", ` \u001b[2J 11`), "line 2: "},
		{"control characters outside a string", line2("\x1b[2J"), "line 2: "},
		{"wrong turn", replace(`"turn":"black"`, `"turn":"white"`), `line 2: turn is "white", but black is to move`},
		{"empty turn", replace(`"turn":"black"`, `"turn":""`), `line 2: turn is "", but black is to move`},
		{"control characters in the turn", replace(`"turn":"black"`, `"turn":"\u001b[2J"`), "line 2: turn is "},
		{"wrong plies", replace(`"plies":3`, `"plies":1`), "line 2: plies is 1, but the solution has 3 moves"},
		{"zero plies", replace(`"plies":3`, `"plies":0`), "line 2: plies is 0, but the solution has 3 moves"},
		{"no mate", line2(cut(mate3Black)), "line 2: the solution does not end in a mate"},
		{"win at the move limit", line2(atMoveLimit(mate3Black)), "line 2: the solution does not end in a mate"},
		{"empty file", "", "no problem"},
	} {
		var stderr strings.Builder
		if code := run([]string{"tsume", writeFile(t, tc.text)}, &stderr, start); code != 1 {
			t.Errorf("%s: code %d", tc.name, code)
		}
		if got := stderr.String(); !strings.Contains(got, tc.want) || strings.Contains(got, "\x1b") {
			t.Errorf("%s: stderr %q, want %q", tc.name, got, tc.want)
		}
	}
	var stderr strings.Builder
	if code := run([]string{"tsume", t.TempDir() + "/none"}, &stderr, start); code != 1 || !strings.Contains(stderr.String(), "none") {
		t.Errorf("missing file: code %d, stderr %q", code, stderr.String())
	}
}

func TestTsumeLongErrorCapped(t *testing.T) {
	long := strings.Repeat("a", 600)
	line := strings.Replace(mate3Black, "６一石打", "６一"+long, 1)
	var stderr strings.Builder
	if code := run([]string{"tsume", writeFile(t, line)}, &stderr, nil); code != 1 {
		t.Fatalf("code %d", code)
	}
	got := stderr.String()
	if !strings.Contains(got, "line 1: move 2 of the solution: ") || strings.Contains(got, long[:200]) {
		t.Errorf("stderr %q", got)
	}
}

func TestTsumeControlCharactersRemoved(t *testing.T) {
	line := strings.Replace(mate3Black, `"a.kifu"`, `"a\u001b]0;x\u0007\u001b[2J\n\u202eb.kifu"`, 1)
	v := loadTsume(t, line).View().Content
	for _, bad := range []string{"\x1b]", "\x1b[2J", "\x07", "\u202e"} {
		if strings.Contains(v, bad) {
			t.Errorf("%q in %q", bad, v)
		}
	}
	if !strings.Contains(v, "元の棋譜: a]0;x[2Jb.kifu") {
		t.Errorf("source: %q", v)
	}
}
