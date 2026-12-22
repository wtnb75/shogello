package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shogello/engine"
)

// The fourth move, a white stone drop, flips the black pawn on 9-5.
const flipKifu = `# shogello棋譜 v1
# 持ち石：10　手数上限：100
手合割：平手
先手：alice
後手：bob
手数----指手---------
   1 ９六歩(97)
   2 ９四歩(93)
   3 ９五歩(96)
   4 ９六石打`

var (
	keyLeft  = tea.KeyPressMsg{Code: tea.KeyLeft}
	keyRight = tea.KeyPressMsg{Code: tea.KeyRight}
	keyHome  = tea.KeyPressMsg{Code: tea.KeyHome}
	keyEnd   = tea.KeyPressMsg{Code: tea.KeyEnd}
	keySpace = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	keyPlus  = tea.KeyPressMsg{Code: '+', Text: "+"}
	keyMinus = tea.KeyPressMsg{Code: '-', Text: "-"}
	keyQ     = tea.KeyPressMsg{Code: 'q', Text: "q"}
	keyCtrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
)

func load(t *testing.T, text string, ascii bool) model {
	t.Helper()
	m, err := newModel(text, ascii)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func send(m model, msgs ...tea.Msg) (model, tea.Cmd) {
	var cmd tea.Cmd
	for _, msg := range msgs {
		var next tea.Model
		next, cmd = m.Update(msg)
		m = next.(model)
	}
	return m, cmd
}

// plain is the view as a terminal without colors shows it.
func plain(m model) string { return ansi.Strip(m.View().Content) }

func board(m model) string { return ansi.Strip(m.board()) }

func TestNavigation(t *testing.T) {
	m := load(t, flipKifu, false)
	start := board(m)
	step := func(msg tea.Msg, wantPos int) {
		t.Helper()
		m, _ = send(m, msg)
		if want := "手数: " + string(rune('0'+wantPos)) + "/4"; m.pos != wantPos || !strings.Contains(plain(m), want) {
			t.Fatalf("after %v: pos %d, want %d\n%s", msg, m.pos, wantPos, plain(m))
		}
	}
	step(keyLeft, 0)
	step(keyRight, 1)
	if board(m) == start {
		t.Error("board did not change")
	}
	step(keyLeft, 0)
	if board(m) != start {
		t.Error("board did not go back")
	}
	step(keyEnd, 4)
	step(keyRight, 4)
	step(keyHome, 0)
}

func TestAutoPlay(t *testing.T) {
	m := load(t, flipKifu, false)
	m, cmd := send(m, keySpace)
	if !m.playing || cmd == nil {
		t.Fatal("space did not start")
	}
	first := tickMsg{m.gen}
	m, cmd = send(m, first)
	if m.pos != 1 || cmd == nil {
		t.Fatalf("pos %d after a tick", m.pos)
	}

	m, _ = send(m, keySpace)
	if m.playing {
		t.Fatal("space did not stop")
	}
	if m, _ = send(m, first); m.pos != 1 {
		t.Fatal("a tick moved a stopped replay")
	}

	m, _ = send(m, keySpace)
	if m, cmd = send(m, first); m.pos != 1 || cmd != nil {
		t.Fatal("a stale tick was not ignored")
	}
	m, _ = send(m, tickMsg{m.gen}, tickMsg{m.gen})
	m, cmd = send(m, tickMsg{m.gen})
	if m.pos != 4 || m.playing || cmd != nil {
		t.Fatalf("did not stop at the last move: pos %d playing %v", m.pos, m.playing)
	}
	if m, cmd = send(m, keySpace); m.playing || cmd != nil {
		t.Fatal("started at the last move")
	}

	m, _ = send(m, keyHome, keySpace, keyEnd)
	if m.playing {
		t.Fatal("still playing after moving to the last move")
	}
	if empty := load(t, "", false); func() bool { e, _ := send(empty, keySpace); return e.playing }() {
		t.Fatal("started on a record without moves")
	}
}

func TestSpeed(t *testing.T) {
	m := load(t, flipKifu, false)
	if m.interval != time.Second || !strings.Contains(plain(m), "1s") {
		t.Fatalf("interval %v", m.interval)
	}
	if m, _ = send(m, keyPlus); m.interval != 500*time.Millisecond || !strings.Contains(plain(m), "500ms") {
		t.Fatalf("+: interval %v", m.interval)
	}
	if m, _ = send(m, keyMinus, keyMinus); m.interval != 2*time.Second {
		t.Fatalf("-: interval %v", m.interval)
	}
	if m, _ = send(m, slices.Repeat([]tea.Msg{keyPlus}, 10)...); m.interval != minInterval {
		t.Fatalf("lower bound: %v", m.interval)
	}
	if m, _ = send(m, slices.Repeat([]tea.Msg{keyMinus}, 10)...); m.interval != maxInterval {
		t.Fatalf("upper bound: %v", m.interval)
	}

	// Changing the speed while playing restarts the timer and drops the old one.
	m, _ = send(m, keySpace)
	old := tickMsg{m.gen}
	m, cmd := send(m, keyPlus)
	if cmd == nil || !m.playing {
		t.Fatal("no new timer")
	}
	if m, _ = send(m, old); m.pos != 0 {
		t.Fatal("the old timer still works")
	}
}

func TestQuit(t *testing.T) {
	for _, key := range []tea.Msg{keyQ, keyCtrlC} {
		_, cmd := send(load(t, flipKifu, false), key)
		if cmd == nil {
			t.Fatalf("%v: no command", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("%v did not quit", key)
		}
	}
}

func TestFlippedMark(t *testing.T) {
	for _, tc := range []struct {
		ascii         bool
		flipped, kept string
	}{
		{false, "v歩*", "v歩 "},
		{true, "  p*", "  p "},
	} {
		m := load(t, flipKifu, tc.ascii)
		m, _ = send(m, keyRight, keyRight, keyRight)
		if strings.Contains(board(m), "*") {
			t.Errorf("mark before any flip:\n%s", board(m))
		}
		m, _ = send(m, keyRight)
		b := board(m)
		if strings.Count(b, "*") != 1 || !strings.Contains(b, tc.flipped) || strings.Count(b, tc.kept) != 9 {
			t.Errorf("ascii=%v:\n%s", tc.ascii, b)
		}
		if m, _ = send(m, keyLeft); strings.Contains(board(m), "*") {
			t.Errorf("mark left after going back:\n%s", board(m))
		}
	}
}

func TestCaptureIsNotAFlip(t *testing.T) {
	m := load(t, "７六歩(77)\n３四歩(33)\n２二角成(88)", false)
	m, _ = send(m, keyEnd)
	if b := board(m); strings.Contains(b, "*") || !strings.Contains(b, " 馬 ") {
		t.Errorf("board:\n%s", b)
	}
}

func TestViewContents(t *testing.T) {
	m := load(t, flipKifu, false)
	if v := plain(m); !strings.Contains(v, "直前の手: なし") || !strings.Contains(v, "手番: 先手") {
		t.Errorf("start:\n%s", v)
	}
	m, _ = send(m, keyRight)
	if v := plain(m); !strings.Contains(v, "直前の手: 先手 ９六歩(97)") || !strings.Contains(v, "手番: 後手") {
		t.Errorf("after one move:\n%s", v)
	}
	m, _ = send(m, keyEnd)
	v := plain(m)
	for _, want := range []string{"v香", " 玉 ", "v石 ", "先手: 持ち石 10  alice", "後手: 持ち石 9  bob", "手番: 先手", "手数: 4/4", "直前の手: 後手 ９六石打", "結果: 未決着"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
	if n := strings.Count(v, "\n"); n >= 24 {
		t.Errorf("view is %d lines", n+1)
	}
}

func TestLongNamesKeepStoneCounts(t *testing.T) {
	name := strings.Repeat("長", 300)
	m := load(t, "先手："+name+"\n後手："+name, false)
	var shown []string // the rows as an 80-column terminal shows them
	for _, line := range strings.Split(plain(m), "\n") {
		shown = append(shown, ansi.Truncate(line, 80, ""))
	}
	v := strings.Join(shown, "\n")
	for _, want := range []string{"先手: 持ち石 10", "後手: 持ち石 10"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q:\n%s", want, v)
		}
	}
}

func TestBoardAligned(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		m := load(t, flipKifu, ascii)
		m, _ = send(m, keyEnd)
		lines := strings.Split(board(m), "\n")
		width := ansi.StringWidth(lines[1])
		for _, line := range lines[1:] {
			row := line[:strings.LastIndexAny(line, "|+")+1]
			if got := ansi.StringWidth(row); got != width {
				t.Errorf("ascii=%v: width %d, want %d: %q", ascii, got, width, line)
			}
		}
	}
}

func TestASCIIBoard(t *testing.T) {
	m := load(t, "７六歩(77)\n３四歩(33)\n２二角成(88)", true)
	m, _ = send(m, keyEnd)
	b := board(m)
	if regexp.MustCompile(`[^\x00-\x7f]`).MatchString(b) {
		t.Errorf("non-ASCII board:\n%s", b)
	}
	// Black in upper case, white in lower case, promotion with "+".
	for _, want := range []string{" +B ", "  K ", "  k ", "  p "} {
		if !strings.Contains(b, want) {
			t.Errorf("missing %q:\n%s", want, b)
		}
	}
}

func TestEveryCell(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		for kind := engine.King; kind <= engine.Stone; kind++ {
			for _, owner := range []engine.Color{engine.Black, engine.White} {
				for _, flipped := range []bool{false, true} {
					cell := ansi.Strip(model{ascii: ascii}.cell(engine.Piece{Kind: kind, Owner: owner}, flipped))
					if ansi.StringWidth(cell) != 4 || strings.Trim(cell, " v*") == "" {
						t.Errorf("ascii=%v kind=%d: cell %q", ascii, kind, cell)
					}
					if ascii && regexp.MustCompile(`[^\x00-\x7f]`).MatchString(cell) {
						t.Errorf("kind=%d: non-ASCII cell %q", kind, cell)
					}
				}
			}
		}
	}
}

func TestResult(t *testing.T) {
	// The board is undecided: the result line of the record is shown.
	m := load(t, flipKifu+"\nまで4手で後手の勝ち", false)
	if v := plain(m); !strings.Contains(v, "結果: まで4手で後手の勝ち") {
		t.Errorf("view:\n%s", v)
	}
	if v := plain(load(t, "まで0手で先手の勝ち", false)); !strings.Contains(v, "結果: まで0手で先手の勝ち") {
		t.Errorf("no moves:\n%s", v)
	}
	// Decided on the board: at the move limit black has more pieces, whatever
	// the result line says.
	decided := "# 持ち石:10 手数上限:3\n７六歩(77)\n３四歩(33)\n２二角(88)\nまで3手で後手の勝ち"
	if v := plain(load(t, decided, false)); !strings.Contains(v, "結果: まで3手で先手の勝ち") {
		t.Errorf("decided:\n%s", v)
	}
}

func TestControlCharactersRemoved(t *testing.T) {
	m := load(t, "先手：a\x1b]0;x\x07b\nまで\x1b[2J0手", false)
	v := m.View().Content
	if strings.Contains(v, "\x1b]") || strings.Contains(v, "\x1b[2J") || strings.Contains(v, "\x07") {
		t.Errorf("control characters in %q", v)
	}
}
