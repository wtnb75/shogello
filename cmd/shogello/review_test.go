package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shogello/client"
	"shogello/engine"
	"shogello/judge"
	"shogello/kifu"
	"shogello/mate"
)

const (
	// Black mates in three: 5一石打, 6一石打, 4一金(42).
	reviewMate3 = "lns2ksnl/1r1g1g1b1/ppppppHpp/9/9/2P5P/PP1PPPPP1/2S4R1/LN1GKGSNL b 11 10 8 100"
	// White threatens to win with 1九石打; it is the turn of Black.
	reviewThreat = "ln1g1gsnl/1rsk5/pppppp1op/7p1/2P6/9/PP1PPPPPL/6R2/bKOGOGSN1 b 13 10 20 100"
	// Two rooks against a lone king: more than one first move mates.
	reviewRooks = "4k4/R8/8R/9/9/9/9/9/4K4 b 0 0 0 100"
	// White can take the escapes of the king with the quiet move ９七と(86):
	// every move of Black is then mated at once.
	reviewHisshi = "4k4/9/9/9/9/1t7/P3r4/2s6/K8 w 0 0 0 100"
	// After ７八龍(67) every move of Black is mated, some of them only by longer
	// lines than ９八玉(99) is.
	reviewDeepHisshi = "7k1/9/9/9/9/9/2td5/2PP5/K8 w 0 0 0 100"
)

// stubAgent answers with the move that choose returns.
type stubAgent func(s *engine.State, legal []engine.Move) (engine.Move, error)

func (a stubAgent) Choose(_ context.Context, s *engine.State, legal []engine.Move) (engine.Move, error) {
	return a(s, legal)
}

func stubFirst(_ *engine.State, legal []engine.Move) (engine.Move, error) { return legal[0], nil }

// reviewOf returns a review of the moves played from a position.
func reviewOf(t *testing.T, position string, moves ...string) reviewModel {
	t.Helper()
	s, err := engine.ParsePosition(position)
	if err != nil {
		t.Fatal(err)
	}
	m := model{
		frames: []frame{snapshot(s)}, states: []*engine.State{s.Clone()},
		interval: defaultInterval,
	}
	for _, text := range moves {
		mv, err := s.ParseMove(text)
		if err != nil {
			t.Fatal(err)
		}
		if err := m.add(s, mv); err != nil {
			t.Fatal(err)
		}
	}
	return newReview(m, "stub", func() client.Agent { return stubAgent(stubFirst) })
}

func reviewLoad(t *testing.T, text string) reviewModel {
	t.Helper()
	return newReview(load(t, text, false), "stub", func() client.Agent { return stubAgent(stubFirst) })
}

func key(k string) tea.KeyPressMsg {
	switch k {
	case "left":
		return keyLeft
	case "right":
		return keyRight
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "end":
		return keyEnd
	case "home":
		return keyHome
	}
	return tea.KeyPressMsg{Code: rune(k[0]), Text: k}
}

// press sends keys and returns the commands without running them.
func press(m reviewModel, keys ...string) (reviewModel, []tea.Cmd) {
	var cmds []tea.Cmd
	for _, k := range keys {
		next, cmd := m.Update(key(k))
		m = next.(reviewModel)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return m, cmds
}

// runSearches runs the commands of searches and gives their results to the model.
func runSearches(m reviewModel, cmds ...tea.Cmd) reviewModel {
	for _, cmd := range cmds {
		if cmd == nil {
			continue
		}
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			m = runSearches(m, batch...)
			continue
		}
		next, _ := m.Update(msg)
		m = next.(reviewModel)
	}
	return m
}

// settle sends keys and finishes the searches that each of them starts.
func settle(m reviewModel, keys ...string) reviewModel {
	for _, k := range keys {
		var cmds []tea.Cmd
		m, cmds = press(m, k)
		m = runSearches(m, cmds...)
	}
	return m
}

func shown(m reviewModel) string { return ansi.Strip(m.View().Content) }

func contains(t *testing.T, m reviewModel, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(shown(m), w) {
			t.Errorf("missing %q:\n%s", w, shown(m))
		}
	}
}

func lacks(t *testing.T, m reviewModel, unwanted ...string) {
	t.Helper()
	for _, w := range unwanted {
		if strings.Contains(shown(m), w) {
			t.Errorf("unexpected %q:\n%s", w, shown(m))
		}
	}
}

// pawn96 enters ９六歩(97) from the initial cursor of Black.
var pawn96 = []string{"left", "left", "left", "left", "enter", "up", "enter"}

func TestBranchUndoAndReturn(t *testing.T) {
	m := reviewLoad(t, flipKifu)
	m = settle(m, "right", "right")
	base := m.cur().Position()
	m = settle(m, "b")
	contains(t, m, "分岐: 本譜 2手目から 0手")
	m = settle(m, "left", "left", "left", "left", "up", "enter", "up", "enter") // ９五歩(96)
	contains(t, m, "分岐: 本譜 2手目から 1手", "直前の手: 先手 ９五歩(96)")
	if m.cur().Position() == base {
		t.Fatal("the move was not played")
	}
	after := m.cur().Position()
	m = settle(m, "u")
	if m.cur().Position() != base {
		t.Fatal("u did not take the move back")
	}
	m = settle(m, "u") // nothing to take back
	contains(t, m, "分岐: 本譜 2手目から 0手")
	m = settle(m, "down", "enter", "up", "enter")
	if m.cur().Position() != after {
		t.Fatalf("not entered again:\n%s", shown(m))
	}
	m = settle(m, "v")
	if m.br != nil || m.pos != 2 || m.cur().Position() != base {
		t.Fatal("v did not go back to the game")
	}
	lacks(t, m, "分岐: ")
	m = settle(m, "right")
	contains(t, m, "手数: 3/4")
}

func TestBranchStopsAutoPlay(t *testing.T) {
	m := reviewLoad(t, flipKifu)
	m, _ = press(m, " ")
	gen := m.gen
	m, _ = press(m, "b")
	next, _ := m.Update(tickMsg{gen})
	if m = next.(reviewModel); m.playing || m.pos != 0 {
		t.Fatalf("playing %v, pos %d", m.playing, m.pos)
	}
}

func TestNoBranchFromAFinishedGame(t *testing.T) {
	m := reviewLoad(t, "# 持ち石:10 手数上限:1\n７六歩(77)")
	m = settle(m, "end", "b")
	if m.br != nil {
		t.Fatal("branched")
	}
	contains(t, m, "終局した局面からは指せません", "詰み: 終局しています")
}

func TestMateShownAndMissedMatePointedOut(t *testing.T) {
	m := reviewOf(t, reviewMate3)
	m = runSearches(m, m.Init())
	contains(t, m, "詰み: 先手に詰みがあります")
	lacks(t, m, "指摘:")
	m = settle(m, append([]string{"b"}, pawn96...)...)
	contains(t, m, "指摘: 詰みを逃した手です", "詰み: 後手に詰みはありません")

	// The same move in the game itself.
	m = settle(reviewOf(t, reviewMate3, "９六歩(97)"), "right")
	contains(t, m, "指摘: 詰みを逃した手です")
}

func TestMatingLineIsNotPointedOut(t *testing.T) {
	m := reviewOf(t, reviewMate3, "５一石打", "６一石打", "４一金(42)")
	m = settle(m, "right")
	contains(t, m, "詰み: 後手に詰みはありません")
	lacks(t, m, "指摘:")
	m = settle(m, "right") // the forced reply does not give a mate
	contains(t, m, "詰み: 先手に詰みがあります")
	lacks(t, m, "指摘:")
	m = settle(m, "right")
	contains(t, m, "詰み: 終局しています")
	lacks(t, m, "指摘:")
}

func TestOtherMatingMoveIsNotMissed(t *testing.T) {
	m := reviewOf(t, reviewRooks)
	start := m.cur()
	var mating []string
	for _, mv := range start.Legal() {
		if judge.StartsMate(t.Context(), &mate.Solver{MaxNodes: defaultMaxNodes}, start, mv) != mate.Mate ||
			slices.Contains(start.WinningMoves(), mv) {
			continue
		}
		text, err := start.FormatMove(mv)
		if err != nil {
			t.Fatal(err)
		}
		mating = append(mating, text)
	}
	if len(mating) < 2 {
		t.Fatalf("mating moves %v, want two or more", mating)
	}
	for _, text := range mating[:2] {
		m := settle(reviewOf(t, reviewRooks, text), "right")
		lacks(t, m, "逃した")
	}
}

func TestGivenMatePointedOut(t *testing.T) {
	m := settle(reviewOf(t, reviewThreat, "９六歩(97)"), "right")
	contains(t, m, "詰み: 後手に詰みがあります", "指摘: 相手に詰みを与えた手です")
}

func TestUnavoidableMateIsNotPointedOut(t *testing.T) {
	m := reviewOf(t, reviewHisshi, "９七と(86)")
	start, quiet := m.states[0], m.moves[0]
	if judge.StartsMate(t.Context(), &mate.Solver{MaxNodes: defaultMaxNodes}, start, quiet) == mate.Mate {
		t.Fatal("the move of White threatens the king")
	}
	for _, game := range []reviewModel{
		reviewOf(t, reviewHisshi, "９七と(86)", "９八玉(99)"),
		reviewOf(t, reviewDeepHisshi, "７八龍(67)", "９八玉(99)"),
	} {
		m := settle(game, "right", "right")
		contains(t, m, "詰み: 後手に詰みがあります")
		lacks(t, m, "与えた")
	}
}

// With one node, only a mate at once is found, and only for the move played.
func TestCutOffSearchOfOtherMovesIsUnknown(t *testing.T) {
	m := reviewOf(t, reviewDeepHisshi, "７八龍(67)", "９八玉(99)")
	m.maxNodes = 1
	m = settle(m, "right", "right")
	contains(t, m, "詰み: 後手に詰みがあります", "指摘: 詰みを与えたかは分かりません")
	lacks(t, m, "与えた手です")
}

func TestCutOffSearchIsUnknown(t *testing.T) {
	m := reviewOf(t, reviewMate3, "９六歩(97)")
	m.maxNodes = 1
	m = settle(m, "right", "left")
	contains(t, m, "詰み: 分かりません（探索が上限の 1 節点に達しました）")
	m = settle(m, "right")
	contains(t, m, "指摘: 詰みを逃したかは分かりません")
	lacks(t, m, "逃した手です")
}

func TestCandidateShownPlayedAndCleared(t *testing.T) {
	m := reviewLoad(t, flipKifu)
	first := m.cur().Legal()[0]
	want, err := m.cur().FormatMove(first)
	if err != nil {
		t.Fatal(err)
	}
	m = settle(m, "a")
	contains(t, m, "AI の候補手（stub）: "+want)
	m = settle(m, "p") // only in a branch
	if m.pos != 0 {
		t.Fatal("p moved the replay")
	}
	m = settle(m, "right")
	lacks(t, m, "AI の候補手（")

	m = settle(m, "left", "a", "b")
	contains(t, m, "AI の候補手（stub）: "+want) // the position is the same
	m = settle(m, "p")
	contains(t, m, "分岐: 本譜 0手目から 1手", "直前の手: 先手 "+want)
	lacks(t, m, "AI の候補手（")
}

func TestAgentFailure(t *testing.T) {
	for name, choose := range map[string]stubAgent{
		"error": func(*engine.State, []engine.Move) (engine.Move, error) {
			return engine.Move{}, errors.New("broken")
		},
		"illegal": func(*engine.State, []engine.Move) (engine.Move, error) { return engine.Move{}, nil },
	} {
		m := reviewLoad(t, flipKifu)
		m.newAgent = func() client.Agent { return choose }
		m = settle(m, "a", "b", "p")
		contains(t, m, "AI が指せません")
		if len(m.br.line) != 1 {
			t.Errorf("%s: a move was played", name)
		}
	}
}

func TestKeysWorkWhileSearchingAndStaleResultsAreDropped(t *testing.T) {
	for _, branch := range []bool{false, true} {
		m := reviewOf(t, reviewMate3, "９六歩(97)")
		if branch {
			m, _ = press(m, "b")
		}
		old := []tea.Cmd{m.Init()}
		m, asked := press(m, "a")
		old = append(old, asked...)
		contains(t, m, "詰み: 調べています", "AI の候補手（stub）: 考え中")

		var fresh []tea.Cmd
		if branch {
			m, fresh = press(m, pawn96...)
			contains(t, m, "分岐: 本譜 0手目から 1手")
		} else {
			m, fresh = press(m, "right")
			contains(t, m, "手数: 1/1")
		}
		m = runSearches(m, old...)
		contains(t, m, "詰み: 調べています")
		lacks(t, m, "AI の候補手（", "詰みがあります")
		m = runSearches(m, fresh...)
		contains(t, m, "詰み: 後手に詰みはありません")
	}
}

// The other moves are searched only for a move that may be pointed out.
func TestStaleSearchOfOtherMovesIsDropped(t *testing.T) {
	m := reviewOf(t, reviewThreat, "９六歩(97)")
	m, old := press(m, "right")
	contains(t, m, "詰み: 調べています")
	m, fresh := press(m, "left")
	m = runSearches(m, old...)
	contains(t, m, "手数: 0/1", "詰み: 調べています")
	lacks(t, m, "与えた")
	m = runSearches(m, fresh...)
	lacks(t, m, "与えた", "調べています")
}

func TestReviewKeepsReplayKeys(t *testing.T) {
	m := reviewLoad(t, flipKifu)
	m = settle(m, "right", "right", "left")
	contains(t, m, "手数: 1/4")
	m = settle(m, "end")
	contains(t, m, "手数: 4/4")
	m = settle(m, "home")
	contains(t, m, "手数: 0/4")

	m, cmds := press(m, " ")
	if !m.playing || len(cmds) != 1 {
		t.Fatal("space did not start")
	}
	search := m.search
	next, cmd := m.Update(tickMsg{m.gen})
	if m = next.(reviewModel); m.pos != 1 || cmd == nil || m.search == search {
		t.Fatalf("a tick: pos %d, search %d", m.pos, m.search)
	}
	m, _ = press(m, " ", "+")
	if m.playing || m.interval != defaultInterval/2 {
		t.Fatalf("playing %v, interval %v", m.playing, m.interval)
	}
	_, cmds = press(m, "q")
	if len(cmds) != 1 {
		t.Fatal("q: no command")
	}
	if _, ok := cmds[0]().(tea.QuitMsg); !ok {
		t.Fatal("q did not quit")
	}
}

func TestReviewViewFits(t *testing.T) {
	m := settle(reviewOf(t, reviewMate3, "９六歩(97)"), "right", "a")
	for _, keys := range [][]string{nil, {"b"}} {
		m = settle(m, keys...)
		lines := strings.Split(shown(m), "\n")
		if len(lines) > 24 {
			t.Errorf("view is %d lines:\n%s", len(lines), shown(m))
		}
		for _, line := range lines {
			if w := ansi.StringWidth(line); w > 80 {
				t.Errorf("width %d: %q", w, line)
			}
		}
	}
}

// A branch that ends the game tells the result, counted from the start.
func TestBranchShowsTheResult(t *testing.T) {
	m := settle(reviewLoad(t, "# 持ち石:10 手数上限:3\n７六歩(77)\n３四歩(33)"), "end", "b")
	m = settle(m, pawn96...)
	res := m.cur().Result()
	if res == engine.Ongoing {
		t.Fatalf("the game goes on:\n%s", shown(m))
	}
	want := "結果: " + kifu.FormatResult(res, 3)
	contains(t, m, want+"（u で 1 手戻す）")
	m = settle(m, "u")
	lacks(t, m, want)
}

// A move that wins on pieces at the move limit gave up nothing, although the
// king could have been taken.
func TestWinAtTheMoveLimitIsNotMissed(t *testing.T) {
	m := settle(reviewOf(t, "4k4/9/4R4/R8/9/9/9/9/4K4 b 0 0 0 1", "９五飛(94)"), "right")
	contains(t, m, "詰み: 終局しています")
	lacks(t, m, "指摘:")
}

func TestPromotionInBranchTakesEveryKey(t *testing.T) {
	m := settle(reviewLoad(t, "７六歩(77)\n３四歩(33)"), "end", "b",
		"left", "left", "left", "down", "enter",
		"right", "right", "right", "right", "right", "right",
		"up", "up", "up", "up", "up", "up", "enter")
	contains(t, m, "成りますか")
	m, cmds := press(m, "q", "a", "v")
	if len(cmds) != 0 || m.br == nil {
		t.Fatalf("a key was not left to the question:\n%s", shown(m))
	}
	m = settle(m, "y")
	contains(t, m, "直前の手: 先手 ２二角成(88)")
}
