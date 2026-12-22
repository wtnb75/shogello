package main

import (
	"encoding/json"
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

// startUnchecked starts a challenge of a line that the loading refuses, because
// its solution is not a mate.
func startUnchecked(t *testing.T, line string) tsumeModel {
	t.Helper()
	var in struct {
		Position string
		Solution []string
	}
	if err := json.Unmarshal([]byte(line), &in); err != nil {
		t.Fatal(err)
	}
	s := parsePosition(t, in.Position, 100)
	p := mateProblem{start: s.Clone(), frames: []frame{snapshot(s)}}
	for _, text := range in.Solution {
		mv, err := s.ParseMove(text)
		if err != nil {
			t.Fatal(err)
		}
		f, err := advance(s, &p.frames[len(p.frames)-1], mv)
		if err != nil {
			t.Fatal(err)
		}
		p.frames, p.moves = append(p.frames, f), append(p.moves, mv)
	}
	m := tsumeModel{problems: []mateProblem{p}, maxNodes: defaultMaxNodes}
	m, _ = sendTsume(m, keyC)
	return m
}

// The reply that escapes the last move of the problem is not counted.
func TestChallengeEscapeAfterTheLastMove(t *testing.T) {
	m := startChallenge(t, mate1White)
	m, cmd := enterMove(m, firstMove(t, m, "１九石打", true))
	m = deliver(t, m, cmd)
	if len(m.ch.moves) != 2 {
		t.Fatalf("%d moves:\n%s", len(m.ch.moves), plainTsume(m))
	}
	wantShown(t, m, "不正解", "手数: 1/1手", "直前の手: 先手 ")
	if m, _ = sendTsume(m, keyU); len(m.ch.moves) != 0 {
		t.Errorf("u left %d moves", len(m.ch.moves))
	}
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
	m := startUnchecked(t, cut(mate3Black))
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
	m := startUnchecked(t, deepLine)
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
	wantLongest(t, s, chooseReply(t.Context(), s, defaultMaxNodes, s.Legal()[0]))
}

// wantLongest checks that the reply of got holds out as long as any reply to s.
func wantLongest(t *testing.T, s *engine.State, got defence) {
	t.Helper()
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
	if got.verdict != mate.Mate {
		t.Fatalf("got %+v", got)
	}
	if n := plies(got.reply); n != longest {
		t.Errorf("got %+v, which holds out %d moves, not %d", got, n, longest)
	}
}

// parsePosition reads a position and sets its move limit.
func parsePosition(t *testing.T, text string, limit int) *engine.State {
	t.Helper()
	s, err := engine.ParsePosition(text)
	if err != nil {
		t.Fatal(err)
	}
	return s.WithMoveLimit(limit)
}

// The line that the search finds for a reply can be longer than the shortest
// mate. Taken as it is, it would pick a reply that is mated sooner than others.
func TestChooseReplyComparesShortestMates(t *testing.T) {
	s := parsePosition(t, "1ns2gb2/l2grk2l/pppp1s1pn/3o1O2p/3oPppp1/PP1O1pp2/L1PPKo2P/1B1S1S1RL/1NG1G2N1 b 7 9 48 100", 55)
	wantLongest(t, s, chooseReply(t.Context(), s, 20000, engine.Move{}))
}

func TestShortest(t *testing.T) {
	// White mates in 1.
	s := parsePosition(t, "ln1g1gsnl/1rsk5/pppppp1op/7p1/2P6/9/PP1PPPPPL/6R2/bKOGOGSN1 w 13 10 21 100", 100)
	sv := &mate.Solver{MaxNodes: defaultMaxNodes}
	if got := shortest(t.Context(), sv, s, make([]engine.Move, 3)); len(got) != 1 {
		t.Errorf("got a mate in %d, want 1", len(got))
	}
}

// Black has left its king to the rook of White, which White takes rather than
// move its own king out of the rook's way.
func TestChooseReplyWinsAtOnce(t *testing.T) {
	s := parsePosition(t, "R7k/9/9/9/4r4/9/9/9/4K4 w 0 0 1 100", 4)
	got := chooseReply(t.Context(), s, defaultMaxNodes, engine.Move{})
	if got.verdict != mate.NoMate || !slices.Contains(s.WinningMoves(), got.reply) {
		t.Errorf("got %+v, want one of %+v", got, s.WinningMoves())
	}
}

func TestChallengeSolvedByWhite(t *testing.T) {
	m := startChallenge(t, mate1White)
	m, _ = enterText(t, m, "１九石打")
	wantShown(t, m, "正解", "手数: 1/1手")
	if strings.Contains(plainTsume(m), "不正解") || position(m).Result() != engine.WhiteWin {
		t.Errorf("result %v:\n%s", position(m).Result(), plainTsume(m))
	}
}
