package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"shogello/client"
	"shogello/engine"
	"shogello/kifu"
	"shogello/tui"
)

// playAgents are the AIs that --ai names.
var playAgents = map[string]func(seed int64) client.Agent{
	"alphabeta": func(seed int64) client.Agent { return client.NewAlphaBetaAgent(seed) },
	"greedy":    func(seed int64) client.Agent { return client.NewGreedyAgent(seed) },
	"mcts":      func(seed int64) client.Agent { return client.NewMCTSAgent(seed) },
	"random":    func(seed int64) client.Agent { return client.NewRandomAgent(seed) },
}

// userName is the name of the user in a record.
const userName = "あなた"

const playUsage = "usage: shogello play [--ai name] [--side black|white] [--kifu-dir dir] [--ascii]"

// runPlay runs the play subcommand; it returns the exit code.
func runPlay(args []string, stderr io.Writer, start func(tea.Model) error) int {
	fs := flag.NewFlagSet("shogello play", flag.ContinueOnError)
	fs.SetOutput(stderr)
	ai := fs.String("ai", "alphabeta", "the opponent: random, greedy, alphabeta or mcts")
	side := fs.String("side", "black", "your side: black (moves first) or white")
	kifuDir := fs.String("kifu-dir", "", "save the record of a finished game in this directory")
	ascii := fs.Bool("ascii", false, "show the pieces as ASCII letters instead of kanji")
	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, playUsage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	wrong := func(format string, a ...any) int {
		_, _ = fmt.Fprintf(stderr, "shogello play: "+format+"\n", a...)
		fs.Usage()
		return 2
	}
	newAgent, ok := playAgents[*ai]
	given := false // whether --kifu-dir was
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "kifu-dir" })
	var user engine.Color
	switch {
	case fs.NArg() != 0:
		return wrong("unexpected argument %q", fs.Arg(0))
	case !ok:
		return wrong("unknown AI %q", *ai)
	case *side == "black":
		user = engine.Black
	case *side == "white":
		user = engine.White
	default:
		return wrong("unknown side %q", *side)
	}
	if given && *kifuDir == "" {
		return wrong("--kifu-dir needs a directory")
	}

	fail := func(err error) int {
		_, _ = fmt.Fprintln(stderr, "shogello play:", printable(err.Error()))
		return 1
	}
	path := ""
	now := time.Now()
	if given {
		if err := os.MkdirAll(*kifuDir, 0o755); err != nil {
			return fail(err)
		}
		path = filepath.Join(*kifuDir, now.UTC().Format("20060102-150405.000000")+"-play.kifu")
	}
	// The seed is the time, so that the games differ.
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	if err := start(newPlayModel(newAgent(now.UnixNano()), *ai, user, *ascii, s, path)); err != nil {
		return fail(err)
	}
	return 0
}

// playModel is a game of the user against an AI. The AI is to move whenever the
// game goes on and it is not the turn of the user.
type playModel struct {
	agent  client.Agent
	user   engine.Color
	ascii  bool
	header kifu.Header
	// states[i] and frames[i] are the position after i moves. The states are not
	// modified once added.
	states []*engine.State
	frames []frame
	input  tui.Input

	search int                // number of the last search
	cancel context.CancelFunc // of the running search, nil if none
	first  tea.Cmd            // the search of an AI that moves first

	failure  string // why the AI could not move, "" if it can
	kifuPath string // where to save the record, "" not to
	saved    string // what became of the record of the finished game
}

// aiMsg is the move that the search with the number search chose.
type aiMsg struct {
	search int
	move   engine.Move
	err    error
}

// newPlayModel returns a game from start, the initial position.
func newPlayModel(agent client.Agent, name string, user engine.Color, ascii bool,
	start *engine.State, kifuPath string,
) playModel {
	h := kifu.Header{Stones: start.Stones(engine.Black), MoveLimit: start.MoveLimit(), Black: userName, White: name}
	in := tui.NewInput(start, ascii)
	if user == engine.White {
		h.Black, h.White = name, userName
		// The input starts on the side of Black, who moves first.
		for range 4 {
			in, _, _ = in.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		}
	}
	m := playModel{
		agent: agent, user: user, ascii: ascii, header: h, kifuPath: kifuPath,
		states: []*engine.State{start}, frames: []frame{snapshot(start)}, input: in,
	}
	if start.Turn() != user {
		m.first = m.think()
	}
	return m
}

// cur is the current position.
func (m *playModel) cur() *engine.State { return m.states[len(m.states)-1] }

func (m *playModel) over() bool { return m.cur().Result() != engine.Ongoing }

func (m *playModel) userToMove() bool { return !m.over() && m.cur().Turn() == m.user }

// think starts the search for the move of the AI.
func (m *playModel) think() tea.Cmd {
	m.search++
	// No deadline: there is no time control, and with one the searching agents
	// would go on until it.
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	agent, id, s := m.agent, m.search, m.cur().Clone()
	legal := s.Legal()
	return func() tea.Msg {
		defer cancel()
		mv, err := agent.Choose(ctx, s, legal)
		return aiMsg{id, mv, err}
	}
}

// stop ends the running search, if any.
func (m *playModel) stop() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
}

// play adds the position after mv, a legal move, and saves a finished game.
func (m *playModel) play(mv engine.Move) {
	s := m.cur().Clone()
	f, err := advance(s, &m.frames[len(m.frames)-1], mv)
	if err != nil {
		panic("play: " + err.Error()) // mv is legal
	}
	// Clipped, so that an older model keeps its positions.
	m.states = append(slices.Clip(m.states), s)
	m.frames = append(slices.Clip(m.frames), f)
	m.input.SetPosition(s)
	if m.over() {
		m.save()
	}
}

// undo goes back to the position before the last move of the user. If there is
// none and the AI has failed to move first, it asks the AI again.
func (m *playModel) undo() tea.Cmd {
	i := len(m.states) - 2 // the position before the last move
	for i >= 0 && m.states[i].Turn() != m.user {
		i--
	}
	if i < 0 {
		if m.failure == "" {
			return nil // a running search goes on
		}
		m.failure = ""
		return m.think()
	}
	m.stop()
	m.states, m.frames = m.states[:i+1], m.frames[:i+1]
	m.input.SetPosition(m.states[i])
	m.failure, m.saved = "", ""
	return nil
}

// save writes the record of the finished game. A game that is finished again
// after an undo replaces it.
func (m *playModel) save() {
	if m.kifuPath == "" {
		return
	}
	var moves []string
	for _, f := range m.frames[1:] {
		moves = append(moves, f.last)
	}
	text := kifu.Write(m.header, moves, m.cur().Result())
	if err := replaceFile(m.kifuPath, []byte(text)); err != nil {
		m.saved = "棋譜を保存できません: " + printable(err.Error())
		return
	}
	m.saved = "棋譜を保存しました: " + printable(m.kifuPath)
}

// replaceFile writes data to path through a temporary file, so that a failed
// write leaves the old file as it was.
func replaceFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".play-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() // there is none after the rename
	_, err = f.Write(data)
	if err := errors.Join(err, f.Chmod(0o644), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Init implements tea.Model.
func (m playModel) Init() tea.Cmd { return m.first }

// Update implements tea.Model.
func (m playModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case aiMsg:
		return m.receive(msg), nil
	case tea.KeyPressMsg:
		return m.press(msg)
	}
	return m, nil
}

// receive plays the move of the AI, unless the search is out of date.
func (m playModel) receive(msg aiMsg) playModel {
	if m.cancel == nil || msg.search != m.search {
		return m
	}
	m.cancel = nil
	switch {
	case msg.err != nil:
		m.failure = printable(msg.err.Error())
	case !slices.Contains(m.cur().Legal(), msg.move):
		m.failure = "反則の手を返しました"
	default:
		m.play(msg.move)
	}
	return m
}

func (m playModel) press(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := key.String()
	switch {
	case k == "ctrl+c":
		m.stop()
		return m, tea.Quit
	case m.input.Asking(): // every other key answers the input
	case k == "q":
		m.stop()
		return m, tea.Quit
	case k == "u":
		cmd := m.undo()
		return m, cmd
	}
	if !m.userToMove() {
		// Only the cursor moves; no move can be entered.
		switch k {
		case "left", "right", "up", "down":
			m.input, _, _ = m.input.Update(key)
		}
		return m, nil
	}
	in, mv, ok := m.input.Update(key)
	m.input = in
	if !ok {
		return m, nil
	}
	m.play(mv)
	if m.over() {
		return m, nil
	}
	cmd := m.think()
	return m, cmd
}

func (m *playModel) status() string {
	switch {
	case m.over():
		return "終局（u で待った）"
	case m.failure != "":
		return "AI が指せません: " + m.failure
	case !m.userToMove():
		return "考え中…"
	}
	return m.input.Status()
}

// View implements tea.Model.
func (m playModel) View() tea.View {
	f := &m.frames[len(m.frames)-1]
	plies := len(m.frames) - 1
	player := func(c engine.Color, name string) string {
		// The name comes last: a long one is cut at the edge of the terminal.
		return stonesLine(f, c) + "  " + name
	}
	result := ""
	if m.over() {
		result = "結果: " + kifu.FormatResult(m.cur().Result(), plies)
	}
	v := tea.NewView(strings.Join([]string{
		player(engine.White, m.header.White),
		m.input.Board(),
		player(engine.Black, m.header.Black),
		fmt.Sprintf("手数: %d/%d", plies, m.header.MoveLimit),
		lastMoveLine(f),
		m.status(),
		result,
		m.saved,
		tui.InputHelp + "  " + ownerLegend(m.ascii),
		"u 待った  q 終了",
	}, "\n"))
	v.AltScreen = true
	return v
}
