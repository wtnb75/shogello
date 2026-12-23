package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"shogello/engine"
	"shogello/kifu"
)

type agentFunc func(context.Context, *engine.State, []engine.Move) (engine.Move, error)

func (f agentFunc) Choose(ctx context.Context, s *engine.State, legal []engine.Move) (engine.Move, error) {
	return f(ctx, s, legal)
}

var firstLegal = agentFunc(func(_ context.Context, _ *engine.State, legal []engine.Move) (engine.Move, error) {
	return legal[0], nil
})

func sendPlay(m playModel, msgs ...tea.Msg) (playModel, tea.Cmd) {
	var cmd tea.Cmd
	for _, msg := range msgs {
		var next tea.Model
		next, cmd = m.Update(msg)
		m = next.(playModel)
	}
	return m, cmd
}

func plainPlay(m playModel) string { return ansi.Strip(m.View().Content) }

func wantPlay(t *testing.T, m playModel, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(plainPlay(m), text) {
			t.Errorf("no %q in:\n%s", text, plainPlay(m))
		}
	}
}

// newPlay returns a game with the move limit and, if the AI moves first, the
// command of its search.
func newPlay(agent agentFunc, user engine.Color, limit int) (playModel, tea.Cmd) {
	m := newPlayModel(agent, "fake", user, false, engine.NewGame(engine.DefaultStones, limit), "")
	return m, m.Init()
}

func plies(m playModel) int { return len(m.states) - 1 }

// enterPlay enters mv with the keys and returns the command of the last one.
func enterPlay(m playModel, mv engine.Move) (playModel, tea.Cmd) {
	moveTo := func(q engine.Square) {
		x, y := q.XY()
		for {
			cx, cy := m.input.Cursor().XY()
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
				return
			}
			m, _ = sendPlay(m, key)
		}
	}
	if mv.IsDrop() {
		m, _ = sendPlay(m, keyS)
	} else {
		moveTo(mv.From)
		m, _ = sendPlay(m, keyEnter)
	}
	moveTo(mv.To)
	m, cmd := sendPlay(m, keyEnter)
	if m.input.Asking() {
		if mv.Promote {
			return sendPlay(m, keyY)
		}
		return sendPlay(m, keyN)
	}
	return m, cmd
}

// userMove enters the first legal move of the position.
func userMove(t *testing.T, m playModel) (playModel, tea.Cmd) {
	t.Helper()
	before := plies(m)
	m, cmd := enterPlay(m, m.cur().Legal()[0])
	if plies(m) != before+1 {
		t.Fatalf("the move was not played:\n%s", plainPlay(m))
	}
	return m, cmd
}

// answer runs the search that cmd starts and hands its result to the model.
func answer(t *testing.T, m playModel, cmd tea.Cmd) playModel {
	t.Helper()
	if cmd == nil {
		t.Fatalf("no search was started:\n%s", plainPlay(m))
	}
	m, _ = sendPlay(m, cmd())
	return m
}

// finish plays the game of m to its end.
func finish(t *testing.T, m playModel, cmd tea.Cmd) playModel {
	t.Helper()
	for m.cur().Result() == engine.Ongoing {
		if cmd == nil {
			m, cmd = userMove(t, m)
		} else {
			m, cmd = answer(t, m, cmd), nil
		}
	}
	if cmd != nil {
		t.Fatal("searched after the game ended")
	}
	return m
}

func TestPlayToTheEnd(t *testing.T) {
	for _, user := range []engine.Color{engine.Black, engine.White} {
		m, cmd := newPlay(firstLegal, user, 5)
		if (cmd != nil) != (user == engine.White) {
			t.Fatalf("%v: first command %v", user, cmd != nil)
		}
		if user == engine.White {
			wantPlay(t, m, "考え中", "先手: 持ち石 10  fake", "後手: 持ち石 10  あなた")
		} else {
			wantPlay(t, m, "駒を選んでください", "先手: 持ち石 10  あなた", "後手: 持ち石 10  fake")
		}
		m = finish(t, m, cmd)
		wantPlay(t, m, "結果: "+kifu.FormatResult(m.cur().Result(), plies(m)), "終局")
		if n := strings.Count(plainPlay(m), "\n"); n >= 24 {
			t.Errorf("view is %d lines", n+1)
		}
		// No move can be entered after the end.
		if after, cmd := sendPlay(m, keyS, keyEnter); plies(after) != plies(m) || cmd != nil {
			t.Errorf("%v: a key played on", user)
		}
	}
}

func TestPlayCursorStartsOnOwnSide(t *testing.T) {
	black, _ := newPlay(firstLegal, engine.Black, 100)
	white, _ := newPlay(firstLegal, engine.White, 100)
	_, by := black.input.Cursor().XY()
	_, wy := white.input.Cursor().XY()
	if by != 6 || wy != 2 {
		t.Errorf("ranks %d and %d", by, wy)
	}
}

func TestPlayKeysWhileThinking(t *testing.T) {
	release := make(chan struct{})
	slow := agentFunc(func(_ context.Context, _ *engine.State, legal []engine.Move) (engine.Move, error) {
		<-release
		return legal[0], nil
	})
	m, _ := newPlay(slow, engine.Black, 100)
	m, cmd := userMove(t, m)
	result := make(chan tea.Msg)
	go func() { result <- cmd() }()

	wantPlay(t, m, "考え中")
	before := m.input.Cursor()
	if m, _ = sendPlay(m, keyDown); m.input.Cursor() == before {
		t.Error("the cursor did not move")
	}
	// No move of the AI can be entered.
	for _, mv := range m.cur().Legal() {
		if !mv.IsDrop() {
			if m, _ = enterPlay(m, mv); plies(m) != 1 {
				t.Fatalf("%d moves", plies(m))
			}
			break
		}
	}
	wantPlay(t, m, "考え中")
	for _, key := range []tea.Msg{keyQ, keyCtrlC} {
		_, quit := sendPlay(m, key)
		if quit == nil {
			t.Fatalf("%v: no command", key)
		}
		if _, ok := quit().(tea.QuitMsg); !ok {
			t.Fatalf("%v did not quit", key)
		}
	}

	close(release)
	m, _ = sendPlay(m, <-result)
	if plies(m) != 2 {
		t.Fatalf("%d moves", plies(m))
	}
	wantPlay(t, m, "駒を選んでください", "直前の手: 後手 ")
}

func TestPlayUndo(t *testing.T) {
	m, _ := newPlay(firstLegal, engine.Black, 100)
	if same, _ := sendPlay(m, keyU); plainPlay(same) != plainPlay(m) {
		t.Error("u changed the start")
	}

	// While the AI is thinking, u takes back the move of the user.
	m, old := userMove(t, m)
	m, _ = sendPlay(m, keyU)
	if plies(m) != 0 {
		t.Fatalf("%d moves", plies(m))
	}
	wantPlay(t, m, "駒を選んでください", "直前の手: なし")

	// The reply to the move taken back is ignored, even while the AI thinks
	// about another one.
	m, cmd := userMove(t, m)
	m = answer(t, m, old)
	if plies(m) != 1 {
		t.Fatalf("an old reply was played: %d moves", plies(m))
	}
	wantPlay(t, m, "考え中")
	m = answer(t, m, cmd)
	if plies(m) != 2 {
		t.Fatalf("%d moves", plies(m))
	}

	// After the reply u takes back both.
	m, _ = userMove(t, m)
	if plies(m) != 3 {
		t.Fatalf("%d moves", plies(m))
	}
	m, _ = sendPlay(m, keyU)
	m, _ = sendPlay(m, keyU)
	if plies(m) != 0 {
		t.Fatalf("%d moves", plies(m))
	}
}

// q and u answer the question of the promotion, so they neither quit nor undo.
func TestPlayKeysWhileAskingPromotion(t *testing.T) {
	s, err := engine.ParsePosition("4k4/9/9/S8/9/9/9/9/4K4 b 10 10 0 100")
	if err != nil {
		t.Fatal(err)
	}
	m := newPlayModel(firstLegal, "fake", engine.Black, false, s, "")
	// A turn is played first, so that u has something to take back. The king
	// moves, and the silver stays where it can promote.
	king, err := s.ParseMove("５八玉(59)")
	if err != nil {
		t.Fatal(err)
	}
	m, cmd := enterPlay(m, king)
	m = answer(t, m, cmd)
	var mv engine.Move
	for _, legal := range m.cur().Legal() {
		if legal.Promote {
			mv = legal
			break
		}
	}
	// Stop at the question, which enterPlay would answer.
	for _, q := range []engine.Square{mv.From, mv.To} {
		x, y := q.XY()
		for cx, cy := m.input.Cursor().XY(); cx != x || cy != y; cx, cy = m.input.Cursor().XY() {
			key := keyUp
			switch {
			case cx < x:
				key = keyRight
			case cx > x:
				key = keyLeft
			case cy < y:
				key = keyDown
			}
			m, _ = sendPlay(m, key)
		}
		m, _ = sendPlay(m, keyEnter)
	}
	if !m.input.Asking() {
		t.Fatalf("no question:\n%s", plainPlay(m))
	}
	for _, key := range []tea.Msg{keyQ, keyU} {
		after, cmd := sendPlay(m, key)
		if cmd != nil || !after.input.Asking() || plies(after) != 2 {
			t.Errorf("%v did not leave the question:\n%s", key, plainPlay(after))
		}
	}
	if m, _ = sendPlay(m, keyY); plies(m) != 3 {
		t.Errorf("y did not play the move:\n%s", plainPlay(m))
	}
}

func TestPlayUndoBeforeTheFirstMoveOfWhite(t *testing.T) {
	m, cmd := newPlay(firstLegal, engine.White, 100)
	// There is nothing to take back, and the search goes on.
	m, _ = sendPlay(m, keyU)
	m = answer(t, m, cmd)
	if plies(m) != 1 {
		t.Fatalf("%d moves", plies(m))
	}
	if m, _ = sendPlay(m, keyU); plies(m) != 1 {
		t.Fatalf("u took back the move of the AI: %d moves", plies(m))
	}
	m, _ = userMove(t, m)
	if m, _ = sendPlay(m, keyU); plies(m) != 1 {
		t.Fatalf("%d moves", plies(m))
	}
	wantPlay(t, m, "駒を選んでください")
}

func TestPlayUndoCancelsTheSearch(t *testing.T) {
	var canceled error
	m, _ := newPlay(func(ctx context.Context, _ *engine.State, legal []engine.Move) (engine.Move, error) {
		canceled = ctx.Err()
		if _, ok := ctx.Deadline(); ok {
			t.Error("the search has a deadline")
		}
		return legal[0], nil
	}, engine.Black, 100)
	m, cmd := userMove(t, m)
	sendPlay(m, keyU)
	cmd()
	if !errors.Is(canceled, context.Canceled) {
		t.Errorf("err %v", canceled)
	}
}

func TestPlayUndoAfterTheEnd(t *testing.T) {
	// The last move is one of the AI with a limit of 4 and one of the user with
	// a limit of 5; u goes back to the last turn of the user.
	for _, tc := range []struct{ limit, want int }{{4, 2}, {5, 4}} {
		m, _ := newPlay(firstLegal, engine.Black, tc.limit)
		m = finish(t, m, nil)
		if plies(m) != tc.limit {
			t.Fatalf("limit %d: ended after %d moves", tc.limit, plies(m))
		}
		m, cmd := sendPlay(m, keyU)
		if plies(m) != tc.want || cmd != nil {
			t.Errorf("limit %d: %d moves, want %d", tc.limit, plies(m), tc.want)
		}
		wantPlay(t, m, "駒を選んでください")
		if strings.Contains(plainPlay(m), "結果") {
			t.Errorf("limit %d: still over:\n%s", tc.limit, plainPlay(m))
		}
	}
}

func TestPlayAgentFailure(t *testing.T) {
	for name, agent := range map[string]agentFunc{
		"error": func(context.Context, *engine.State, []engine.Move) (engine.Move, error) {
			return engine.Move{}, errors.New("broken")
		},
		"illegal move": func(context.Context, *engine.State, []engine.Move) (engine.Move, error) {
			return engine.Move{}, nil
		},
	} {
		m, _ := newPlay(agent, engine.Black, 100)
		m, cmd := userMove(t, m)
		m = answer(t, m, cmd)
		if plies(m) != 1 {
			t.Fatalf("%s: %d moves", name, plies(m))
		}
		wantPlay(t, m, "AI が指せません")
		if m, _ = sendPlay(m, keyU); plies(m) != 0 {
			t.Errorf("%s: %d moves after u", name, plies(m))
		}
		wantPlay(t, m, "駒を選んでください")
	}
}

// u asks again for a first move that the AI failed to make, as there is no move
// of the user to take back.
func TestPlayRetriesTheFirstMoveOfTheAI(t *testing.T) {
	calls := 0
	m, cmd := newPlay(func(_ context.Context, _ *engine.State, legal []engine.Move) (engine.Move, error) {
		if calls++; calls == 1 {
			return engine.Move{}, errors.New("broken")
		}
		return legal[0], nil
	}, engine.White, 100)
	m = answer(t, m, cmd)
	wantPlay(t, m, "AI が指せません")
	m, cmd = sendPlay(m, keyU)
	wantPlay(t, m, "考え中")
	if m = answer(t, m, cmd); plies(m) != 1 {
		t.Fatalf("%d moves", plies(m))
	}
}

// A record that cannot be replaced is left as it was.
func TestPlayKeepsTheRecordOnAWriteError(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes to a read-only directory")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "a.kifu")
	m := newPlayModel(firstLegal, "fake", engine.Black, false, engine.NewGame(3, 3), path)
	m = finish(t, m, m.Init())
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	m, _ = sendPlay(m, keyU)
	m, cmd := enterPlay(m, m.cur().Legal()[1])
	m = finish(t, m, cmd)
	wantPlay(t, m, "棋譜を保存できません")
	if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
		t.Errorf("record changed: %v\n%s", err, after)
	}
}

func TestPlaySavesKifu(t *testing.T) {
	for _, tc := range []struct {
		user         engine.Color
		black, white string
	}{
		{engine.Black, "あなた", "fake"},
		{engine.White, "fake", "あなた"},
	} {
		path := filepath.Join(t.TempDir(), "a.kifu")
		m := newPlayModel(firstLegal, "fake", tc.user, false, engine.NewGame(3, 5), path)
		cmd := m.Init()
		if _, err := os.Stat(path); err == nil {
			t.Fatal("saved before the end")
		}
		check := func(m playModel) {
			t.Helper()
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			s, h, moves, err := kifu.Parse(string(data))
			if err != nil {
				t.Fatal(err)
			}
			want := kifu.Header{Stones: 3, MoveLimit: 5, Black: tc.black, White: tc.white}
			if h != want || len(moves) != plies(m) || s.Key() != m.cur().Key() {
				t.Errorf("header %+v, %d moves:\n%s", h, len(moves), data)
			}
			wantPlay(t, m, "棋譜を保存しました")
			if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
				t.Errorf("%v, %v, want mode 0644", info, err)
			}
		}
		m = finish(t, m, cmd)
		check(m)
		// A game finished again after u replaces its record.
		m, _ = sendPlay(m, keyU)
		m, cmd = enterPlay(m, m.cur().Legal()[1])
		m = finish(t, m, cmd)
		check(m)
		if files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*")); len(files) != 1 {
			t.Errorf("files %v", files)
		}
	}
}

func TestPlayKifuWriteError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "none", "a.kifu")
	m := newPlayModel(firstLegal, "fake", engine.Black, false, engine.NewGame(3, 3), path)
	m = finish(t, m, m.Init())
	wantPlay(t, m, "棋譜を保存できません")
}

func TestRunPlay(t *testing.T) {
	var got playModel
	start := func(m tea.Model) error {
		got = m.(playModel)
		return nil
	}
	var stderr strings.Builder
	if code := run([]string{"play"}, &stderr, start); code != 0 {
		t.Fatalf("code %d: %s", code, stderr.String())
	}
	if got.user != engine.Black || got.ascii || got.kifuPath != "" {
		t.Errorf("defaults: %v %v %q", got.user, got.ascii, got.kifuPath)
	}
	wantPlay(t, got, "alphabeta")

	for name := range playAgents {
		dir := filepath.Join(t.TempDir(), "kifu")
		args := []string{"play", "--ai", name, "--side", "white", "--kifu-dir", dir, "--ascii"}
		if code := run(args, &stderr, start); code != 0 {
			t.Fatalf("%s: code %d: %s", name, code, stderr.String())
		}
		if got.user != engine.White || !got.ascii || filepath.Dir(got.kifuPath) != dir ||
			filepath.Ext(got.kifuPath) != ".kifu" {
			t.Errorf("%s: %v %v %q", name, got.user, got.ascii, got.kifuPath)
		}
		if _, err := os.Stat(dir); err != nil {
			t.Error(err)
		}
		wantPlay(t, got, name)
		// The agent answers.
		if after := answer(t, got, got.Init()); plies(after) != 1 {
			t.Errorf("%s: %d moves", name, plies(after))
		}
	}
}

func TestRunPlayErrors(t *testing.T) {
	start := func(tea.Model) error {
		t.Error("started")
		return nil
	}
	dir := filepath.Join(t.TempDir(), "kifu")
	for _, args := range [][]string{
		{"--ai", "nope"},
		{"--ai", "\x1b[2J"},
		{"--ai", ""},
		{"--side", "red"},
		{"--side", ""},
		{"--kifu-dir", ""},
		{"--nope"},
		{"extra"},
		{"--kifu-dir", dir, "--ai", "nope"},
	} {
		var stderr strings.Builder
		if code := run(append([]string{"play"}, args...), &stderr, start); code != 2 {
			t.Errorf("%q: code %d, want 2", args, code)
		}
		if got := stderr.String(); !strings.Contains(got, "usage: shogello play") || strings.Contains(got, "\x1b") {
			t.Errorf("%q: stderr %q", args, got)
		}
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("made a directory for a wrong command line")
	}

	var stderr strings.Builder
	if code := run([]string{"play", "--kifu-dir", writeFile(t, "")}, &stderr, start); code != 1 {
		t.Errorf("a file as --kifu-dir: code %d", code)
	}
	if code := run([]string{"play", "-h"}, &stderr, nil); code != 0 {
		t.Errorf("-h: code %d", code)
	}
}
