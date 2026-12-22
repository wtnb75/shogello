package main

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"shogello/engine"
	"shogello/mate"
)

// Black wins in 1 by leaving White without a legal move: the pieces of White
// block each other.
const noMoves1 = `{"position":"9/9/9/9/9/9/8P/pp7/kp2K4 b 0 0 0 100","solution":["１六歩(17)"],"source":"c.kifu"}`

// A position in which a search of one node cannot tell what follows ４二石打.
// The solution only gives the number of moves: it is not a mate.
const deepLine = `{"position":"lns1g1snl/r2kg2b1/1pp1pppp1/p2p3Pp/3P5/6PR1/PPP1PP2P/1B2G4/LNSGK1SNL b 10 10 24 100","solution":["４二石打","４一石打","６三石打"],"source":"d.kifu"}`

var (
	keyC     = tea.KeyPressMsg{Code: 'c', Text: "c"}
	keyU     = tea.KeyPressMsg{Code: 'u', Text: "u"}
	keyH     = tea.KeyPressMsg{Code: 'h', Text: "h"}
	keyV     = tea.KeyPressMsg{Code: 'v', Text: "v"}
	keyS     = tea.KeyPressMsg{Code: 's', Text: "s"}
	keyY     = tea.KeyPressMsg{Code: 'y', Text: "y"}
	keyUp    = tea.KeyPressMsg{Code: tea.KeyUp}
	keyDown  = tea.KeyPressMsg{Code: tea.KeyDown}
	keyEnter = tea.KeyPressMsg{Code: tea.KeyEnter}
)

func startChallenge(t *testing.T, line string) tsumeModel {
	t.Helper()
	m, cmd := sendTsume(loadTsume(t, line), keyC)
	if m.ch == nil || cmd != nil {
		t.Fatalf("c did not start a challenge:\n%s", plainTsume(m))
	}
	return m
}

// position is the current position of the challenge.
func position(m tsumeModel) *engine.State { return m.ch.states[len(m.ch.states)-1] }

func moveTo(m tsumeModel, q engine.Square) tsumeModel {
	x, y := q.XY()
	for {
		cx, cy := m.ch.input.Cursor().XY()
		var key tea.KeyPressMsg
		switch {
		case cx < x:
			key = keyRight
		case cx > x:
			key = keyLeft
		case cy < y:
			key = keyDown
		case cy > y:
			key = keyUp
		default:
			return m
		}
		m, _ = sendTsume(m, key)
	}
}

// enterMove enters mv with the keys and returns the command of the last one.
func enterMove(m tsumeModel, mv engine.Move) (tsumeModel, tea.Cmd) {
	if mv.IsDrop() {
		m, _ = sendTsume(m, keyS)
	} else {
		m = moveTo(m, mv.From)
		m, _ = sendTsume(m, keyEnter)
	}
	m = moveTo(m, mv.To)
	m, cmd := sendTsume(m, keyEnter)
	if m.ch.input.Asking() {
		if mv.Promote {
			return sendTsume(m, keyY)
		}
		return sendTsume(m, keyN)
	}
	return m, cmd
}

func enterText(t *testing.T, m tsumeModel, text string) (tsumeModel, tea.Cmd) {
	t.Helper()
	mv, err := position(m).ParseMove(text)
	if err != nil {
		t.Fatal(err)
	}
	return enterMove(m, mv)
}

// deliver runs the search that cmd starts and hands its result to the model.
func deliver(t *testing.T, m tsumeModel, cmd tea.Cmd) tsumeModel {
	t.Helper()
	if cmd == nil {
		t.Fatalf("no search was started:\n%s", plainTsume(m))
	}
	m, _ = sendTsume(m, cmd())
	return m
}

// firstMove returns a legal move other than the given one that threatens the
// king, or does not, as threat says.
func firstMove(t *testing.T, m tsumeModel, not string, threat bool) engine.Move {
	t.Helper()
	s := position(m)
	for _, mv := range s.Legal() {
		if text, _ := s.FormatMove(mv); text == not {
			continue
		}
		next := s.Clone()
		if err := next.Apply(mv); err != nil {
			t.Fatal(err)
		}
		if next.Result() == engine.Ongoing && next.KingThreatened(next.Turn()) == threat {
			return mv
		}
	}
	t.Fatal("no such move")
	return engine.Move{}
}

func TestChallengeSolved(t *testing.T) {
	m := startChallenge(t, mate3Black)
	wantShown(t, m, "挑戦", "手数: 0/3手", "駒を選んでください")
	m, cmd := enterText(t, m, "５一石打")
	m = deliver(t, m, cmd)
	wantShown(t, m, "手数: 2/3手", "直前の手: 後手 ６一石打", "駒を選んでください")
	m, cmd = enterText(t, m, "４一金(42)")
	if cmd != nil {
		t.Error("searched after the game ended")
	}
	wantShown(t, m, "正解", "手数: 3/3手", "直前の手: 先手 ４一金(42)")
	if strings.Contains(plainTsume(m), "不正解") {
		t.Errorf("shown as wrong:\n%s", plainTsume(m))
	}
	if n := strings.Count(plainTsume(m), "\n"); n >= 24 {
		t.Errorf("view is %d lines", n+1)
	}
}

func TestChallengeWinByNoMovesOnTheLastPly(t *testing.T) {
	m := startChallenge(t, noMoves1)
	m, _ = enterText(t, m, "１六歩(17)")
	wantShown(t, m, "正解")
	if strings.Contains(plainTsume(m), "不正解") || position(m).EndReason() != engine.NoMoves {
		t.Errorf("end reason %v:\n%s", position(m).EndReason(), plainTsume(m))
	}
}

func TestChallengeNoMate(t *testing.T) {
	m := startChallenge(t, mate3Black)
	m, cmd := enterMove(m, firstMove(t, m, "５一石打", true))
	m = deliver(t, m, cmd)
	// The defender has replied, and no more move can be entered.
	wantShown(t, m, "不正解", "手数: 2/3手", "直前の手: 後手 ")
	if m, _ = sendTsume(m, keyS, keyEnter); len(m.ch.states) != 3 {
		t.Errorf("%d positions after keys of a finished challenge", len(m.ch.states))
	}
}

// A move that mates, but only with more moves than the problem has, is wrong.
func TestChallengeMateBeyondTheLimit(t *testing.T) {
	line := strings.Replace(mate3Black, `,"６一石打","４一金(42)"`, "", 1)
	m := startChallenge(t, line)
	m, cmd := enterText(t, m, "５一石打")
	m = deliver(t, m, cmd)
	wantShown(t, m, "不正解")
}

func TestChallengeNotAThreat(t *testing.T) {
	m := startChallenge(t, mate3Black)
	mv := firstMove(t, m, "", false)
	m, cmd := enterMove(m, mv)
	if cmd != nil {
		t.Error("searched")
	}
	wantShown(t, m, "詰めになっていません", "手数: 0/3手")
	// The move was taken back, and another one can be entered.
	m, cmd = enterText(t, m, "５一石打")
	if len(m.ch.states) != 2 || cmd == nil {
		t.Errorf("%d positions after the next move", len(m.ch.states))
	}
}

func TestChallengeCutOff(t *testing.T) {
	m := startChallenge(t, deepLine)
	m.maxNodes = 1
	m, cmd := enterText(t, m, "４二石打")
	m = deliver(t, m, cmd)
	wantShown(t, m, "分かりません", "手数: 1/3手")
	if strings.Contains(plainTsume(m), "不正解") {
		t.Errorf("shown as wrong:\n%s", plainTsume(m))
	}
	if m, _ = sendTsume(m, keyU); len(m.ch.states) != 1 {
		t.Errorf("u left %d positions", len(m.ch.states))
	}
	wantShown(t, m, "駒を選んでください")
}

func TestChallengeUndoAndHint(t *testing.T) {
	m := startChallenge(t, mate3Black)
	start := plainTsume(m)
	if m, _ = sendTsume(m, keyU); plainTsume(m) != start {
		t.Error("u changed the start")
	}
	m, _ = sendTsume(m, keyH)
	wantShown(t, m, "解の手: ５一石打")
	if len(m.ch.states) != 1 {
		t.Error("h played the move")
	}
	m, cmd := enterText(t, m, "５一石打")
	m = deliver(t, m, cmd)
	m, _ = sendTsume(m, keyH)
	wantShown(t, m, "解の手: ４一金(42)")
	// u takes back the move and the reply.
	m, _ = sendTsume(m, keyU)
	wantShown(t, m, "手数: 0/3手", "直前の手: なし")
	m, _ = sendTsume(m, keyH)
	wantShown(t, m, "解の手: ５一石打")

	// After the win no reply was played, and u takes back one move.
	m, cmd = enterText(t, m, "５一石打")
	m = deliver(t, m, cmd)
	m, _ = enterText(t, m, "４一金(42)")
	m, _ = sendTsume(m, keyU)
	wantShown(t, m, "手数: 2/3手", "駒を選んでください")
}

func TestChallengeKeysWhileThinking(t *testing.T) {
	m := startChallenge(t, mate3Black)
	m, cmd := enterText(t, m, "５一石打")
	wantShown(t, m, "考え中", "手数: 1/3手", "直前の手: 先手 ５一石打")
	before := m.ch.input.Cursor()
	if m, _ = sendTsume(m, keyDown); m.ch.input.Cursor() == before {
		t.Error("the cursor did not move")
	}
	// No move of the defender can be entered.
	if m, _ = sendTsume(m, keyS, keyEnter, keyH); len(m.ch.states) != 2 {
		t.Fatalf("%d positions", len(m.ch.states))
	}
	wantShown(t, m, "考え中")

	// The result of a search that was taken back is ignored.
	m, _ = sendTsume(m, keyU)
	m = deliver(t, m, cmd)
	wantShown(t, m, "手数: 0/3手", "駒を選んでください")

	// So is the one of a challenge that was left.
	m, cmd = enterText(t, m, "５一石打")
	m, _ = sendTsume(m, keyV)
	if m.ch != nil {
		t.Fatal("v did not leave the challenge")
	}
	wantShown(t, m, "解: 0/3手")
	m, _ = sendTsume(m, keyC)
	m, _ = enterText(t, m, "５一石打")
	m = deliver(t, m, cmd)
	wantShown(t, m, "考え中", "手数: 1/3手")

	for _, key := range []tea.Msg{keyQ, keyCtrlC} {
		_, quit := sendTsume(m, key)
		if quit == nil {
			t.Fatalf("%v: no command", key)
		}
		if _, ok := quit().(tea.QuitMsg); !ok {
			t.Fatalf("%v did not quit", key)
		}
	}
}

// The reply of the solution is chosen among those that hold out equally long.
func TestChooseReplyPrefersTheSolution(t *testing.T) {
	m := startChallenge(t, mate3Black)
	m, _ = enterText(t, m, "５一石打")
	s := position(m)
	solution := m.problems[0].moves
	got := chooseReply(t.Context(), s, defaultMaxNodes, solution[1])
	if got.reply != solution[1] || got.next != solution[2] {
		t.Errorf("got %+v, want %+v then %+v", got, solution[1], solution[2])
	}
	// Without the preference a legal reply is still chosen.
	other := chooseReply(t.Context(), s, defaultMaxNodes, engine.Move{})
	if !slices.Contains(s.Legal(), other.reply) || other.verdict != mate.Mate {
		t.Errorf("got %+v", other)
	}
}

// A mate in 5 whose first reply can be mated sooner than others.
const mate5White = `{"position":"1nsg1gsnl/l3k1r2/1pp2p1pp/p2pp4/9/4P1pP1/PPhP1P2P/Lb2RKS1L/oNSG1G1N1 w 10 11 23 100","solution":["５九馬(77)","５九飛(58)","３九石打","２五石打","４六石打"],"source":"e.kifu"}`

func TestChooseReplyHoldsOutLongest(t *testing.T) {
	m := startChallenge(t, mate5White)
	m, _ = enterText(t, m, "５九馬(77)")
	s := position(m)

	// plies is the length of the shortest mate after the reply.
	plies := func(reply engine.Move) int {
		after := s.Clone()
		if err := after.Apply(reply); err != nil {
			t.Fatal(err)
		}
		for n := 1; after.Ply()+n < after.MoveLimit(); n += 2 {
			sv := &mate.Solver{MaxNodes: defaultMaxNodes}
			if sv.Solve(t.Context(), after.WithMoveLimit(after.Ply()+n+1)).Verdict == mate.Mate {
				return n
			}
		}
		t.Fatalf("no mate after %+v", reply)
		return 0
	}
	shortest, longest := plies(s.Legal()[0]), 0
	for _, reply := range s.Legal() {
		n := plies(reply)
		shortest, longest = min(shortest, n), max(longest, n)
	}
	if shortest == longest {
		t.Fatal("every reply of the fixture holds out equally long")
	}

	got := chooseReply(t.Context(), s, defaultMaxNodes, s.Legal()[0])
	if got.verdict != mate.Mate || plies(got.reply) != longest {
		t.Errorf("got %+v, which holds out %d moves, not %d", got, plies(got.reply), longest)
	}
}
