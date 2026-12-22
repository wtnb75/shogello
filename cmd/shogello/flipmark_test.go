package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shogello/engine"
	"shogello/mate"
	"shogello/tui"
)

// flipPairs has six pairs of pawns, so that each side has drops that flip.
// The rook threatens the white king along the 9th file.
const flipPairs = "k8/9/2Pp1Pp2/9/2Pp1Pp2/9/2Pp1Pp2/9/R7K b 10 10 0 100"

const flipLegend = "*: 直前の手で寝返った駒"

// flipDrop returns the first drop of s that flips a piece.
func flipDrop(t *testing.T, s *engine.State) engine.Move {
	t.Helper()
	prev := snapshot(s)
	for _, mv := range s.Legal() {
		if !mv.IsDrop() {
			continue
		}
		f, err := advance(s.Clone(), &prev, mv)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(f.flipped[:], true) {
			return mv
		}
	}
	t.Fatal("no drop flips")
	return engine.Move{}
}

// dropKeys enters the drop mv with the cursor on from.
func dropKeys(from engine.Square, mv engine.Move) []tea.Msg {
	x, y := from.XY()
	tx, ty := mv.To.XY()
	keys := []tea.Msg{keyS}
	for ; x < tx; x++ {
		keys = append(keys, keyRight)
	}
	for ; x > tx; x-- {
		keys = append(keys, keyLeft)
	}
	for ; y < ty; y++ {
		keys = append(keys, keyDown)
	}
	for ; y > ty; y-- {
		keys = append(keys, keyUp)
	}
	return append(keys, keyEnter)
}

// marked lists the squares of the input board that have the flip mark.
func marked(in tui.Input) []engine.Square {
	lines := strings.Split(ansi.Strip(in.Board()), "\n")
	var qs []engine.Square
	for y := range engine.Size {
		col := 0
		for _, r := range lines[y+2][1:] { // after the left border
			if r == '*' {
				qs = append(qs, engine.Square(y*engine.Size+col/6))
			}
			col += ansi.StringWidth(string(r))
		}
	}
	return qs
}

func flippedSquares(f frame) []engine.Square {
	var qs []engine.Square
	for q, flipped := range f.flipped {
		if flipped {
			qs = append(qs, engine.Square(q))
		}
	}
	return qs
}

// wantMarks checks that the board marks the flips of f, except under the cursor,
// whose bracket takes the place of the mark.
func wantMarks(t *testing.T, in tui.Input, f frame) {
	t.Helper()
	want := slices.DeleteFunc(flippedSquares(f), func(q engine.Square) bool { return q == in.Cursor() })
	if got := marked(in); len(want) == 0 && len(flippedSquares(f)) > 0 || !slices.Equal(got, want) {
		t.Errorf("marks on %v, want %v:\n%s", got, want, ansi.Strip(in.Board()))
	}
}

// wantFlips fails unless every frame flipped something, each unlike the one
// before, so that a mark that is not updated is noticed.
func wantFlips(t *testing.T, frames ...frame) {
	t.Helper()
	for i, f := range frames {
		if len(flippedSquares(f)) == 0 || i > 0 && f.flipped == frames[i-1].flipped {
			t.Fatalf("frame %d of the fixture: flips %v", i, flippedSquares(f))
		}
	}
}

func TestPlayFlippedMarks(t *testing.T) {
	agent := agentFunc(func(_ context.Context, s *engine.State, _ []engine.Move) (engine.Move, error) {
		return flipDrop(t, s), nil
	})
	m := newPlayModel(agent, "fake", engine.Black, false, parsePosition(t, flipPairs, 100), "")
	wantPlay(t, m, flipLegend)
	for range 2 {
		var cmd tea.Cmd
		m, cmd = sendPlay(m, dropKeys(m.input.Cursor(), flipDrop(t, m.cur()))...)
		wantMarks(t, m.input, m.frames[len(m.frames)-1])
		m = answer(t, m, cmd)
		wantMarks(t, m.input, m.frames[len(m.frames)-1])
	}
	if plies(m) != 4 {
		t.Fatalf("%d moves", plies(m))
	}
	wantFlips(t, m.frames[1:]...)

	after := m.frames[2]
	m, _ = sendPlay(m, keyU)
	wantMarks(t, m.input, after)
	m, _ = sendPlay(m, keyU)
	wantMarks(t, m.input, m.frames[0])
}

func TestChallengeFlippedMarks(t *testing.T) {
	s := parsePosition(t, flipPairs, 100)
	// The solution is not one of the position: it only gives the move limit.
	p := mateProblem{start: s, frames: []frame{snapshot(s)}, moves: make([]engine.Move, 9)}
	m := tsumeModel{problems: []mateProblem{p}, maxNodes: defaultMaxNodes}
	m.ch = newChallenge(&m.problems[0], false)
	wantShown(t, m, flipLegend)

	attack := func() {
		t.Helper()
		m, _ = sendTsume(m, dropKeys(m.ch.input.Cursor(), flipDrop(t, position(m)))...)
		if m.ch.phase != thinking {
			t.Fatalf("phase %v:\n%s", m.ch.phase, plainTsume(m))
		}
		wantMarks(t, m.ch.input, m.ch.frames[len(m.ch.frames)-1])
	}
	// The reply is given here rather than searched for, so that it flips.
	reply := func() {
		t.Helper()
		d := defence{verdict: mate.Mate, reply: flipDrop(t, position(m))}
		m, _ = sendTsume(m, replyMsg{m.ch.search, d})
		wantMarks(t, m.ch.input, m.ch.frames[len(m.ch.frames)-1])
	}
	attack()
	reply()
	after := m.ch.frames[2]

	// A move that does not threaten the king is taken back.
	m, _ = enterMove(m, firstMove(t, m, "", false))
	wantShown(t, m, "詰めになっていません", "手数: 2/9手")
	wantMarks(t, m.ch.input, after)

	attack()
	wantFlips(t, m.ch.frames[1:]...)
	m, _ = sendTsume(m, keyU) // while thinking
	wantMarks(t, m.ch.input, after)

	attack()
	reply()
	wantFlips(t, m.ch.frames[1:]...)
	m, _ = sendTsume(m, keyU)
	wantMarks(t, m.ch.input, after)
	m, _ = sendTsume(m, keyU)
	wantMarks(t, m.ch.input, m.ch.frames[0])
}

func TestBranchFlippedMarks(t *testing.T) {
	s := parsePosition(t, flipPairs, 100)
	first, err := s.FormatMove(flipDrop(t, s))
	if err != nil {
		t.Fatal(err)
	}
	m := settle(reviewOf(t, flipPairs, first), "right", "b")
	contains(t, m, flipLegend)
	wantMarks(t, m.br.input, m.frames[1])

	for _, msg := range dropKeys(m.br.input.Cursor(), flipDrop(t, m.cur())) {
		next, _ := m.Update(msg)
		m = next.(reviewModel)
	}
	if len(m.br.frames) != 2 {
		t.Fatalf("%d positions:\n%s", len(m.br.frames), shown(m))
	}
	wantFlips(t, m.br.frames...)
	wantMarks(t, m.br.input, m.br.frames[1])
	m = settle(m, "u")
	wantMarks(t, m.br.input, m.br.frames[0])
}
