package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"shogello/client"
	"shogello/engine"
	"shogello/judge"
	"shogello/kifu"
	"shogello/mate"
	"shogello/tui"
)

// reviewModel is the replay with what helps to look back on a game: branches
// with other moves, the search for mates and the moves that an AI suggests. It
// searches in the background, and the result of a search is dropped once the
// position has changed.
type reviewModel struct {
	model
	aiName   string
	newAgent func() client.Agent // one for each request: an old one may still run
	maxNodes int                 // node limit of one search for a mate
	br       *branch             // nil while the game itself is shown

	search int                // number of the last search for mates
	cancel context.CancelFunc // of the running one, nil if none
	report *judge.Report      // about the position shown, nil while searching
	first  tea.Cmd            // the search for the first position

	asked      int                // number of the last request to the AI
	cancelAI   context.CancelFunc // of the running one, nil if none
	suggestion *engine.Move       // the move that the AI suggests here
	note       string             // shown in place of the suggestion
}

// branch is a line of other moves from a position of the game. It is not
// modified once it is in a model; a change makes a copy.
type branch struct {
	// line[i] and frames[i] are the position after i moves of the branch.
	line   []judge.Ply
	frames []frame
	input  tui.Input
}

// mateMsg is the result of the search for mates with the number search.
type mateMsg struct {
	search int
	report judge.Report
}

// suggestMsg is the move that the AI chose for the request with the number asked.
type suggestMsg struct {
	asked int
	move  engine.Move
	err   error
}

// newReview returns the review of the replay m with the AI that newAgent makes.
func newReview(m model, aiName string, newAgent func() client.Agent) reviewModel {
	r := reviewModel{model: m, aiName: aiName, newAgent: newAgent, maxNodes: defaultMaxNodes}
	r.first = r.examine()
	return r
}

// Init implements tea.Model.
func (m reviewModel) Init() tea.Cmd { return m.first }

// cur is the position shown.
func (m *reviewModel) cur() *engine.State {
	if m.br != nil {
		return m.br.line[len(m.br.line)-1].State
	}
	return m.states[m.pos]
}

// recent returns the position shown and up to two before it.
func (m *reviewModel) recent() []judge.Ply {
	var line []judge.Ply
	for i := max(m.pos-2, 0); i <= m.pos; i++ {
		p := judge.Ply{State: m.states[i]}
		if i > 0 {
			p.Move = m.moves[i-1]
		}
		line = append(line, p)
	}
	if m.br != nil {
		line = append(line, m.br.line[1:]...)
	}
	return line[max(len(line)-3, 0):]
}

// examine starts the search for mates in the position shown.
func (m *reviewModel) examine() tea.Cmd {
	m.search++
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	line := m.recent()
	for i := range line {
		line[i].State = line[i].State.Clone()
	}
	id, maxNodes := m.search, m.maxNodes
	return func() tea.Msg {
		defer cancel()
		return mateMsg{id, judge.Examine(ctx, maxNodes, line)}
	}
}

// stop ends the running searches.
func (m *reviewModel) stop() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	if m.cancelAI != nil {
		m.cancelAI()
		m.cancelAI = nil
	}
}

// suggest asks the AI for its move in the position shown.
func (m *reviewModel) suggest() tea.Cmd {
	switch {
	case m.cur().Result() != engine.Ongoing:
		m.note = "終局した局面には候補手がありません"
		return nil
	case m.cancelAI != nil || m.suggestion != nil:
		return nil
	}
	m.note = ""
	m.asked++
	// No deadline: the searching agents stop at their own depth or playouts.
	ctx, cancel := context.WithCancel(context.Background())
	m.cancelAI = cancel
	agent, id, s := m.newAgent(), m.asked, m.cur().Clone()
	legal := s.Legal()
	return func() tea.Msg {
		defer cancel()
		mv, err := agent.Choose(ctx, s, legal)
		return suggestMsg{id, mv, err}
	}
}

// Update implements tea.Model.
func (m reviewModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case mateMsg:
		if m.cancel != nil && msg.search == m.search {
			m.cancel = nil
			m.report = &msg.report
		}
		return m, nil
	case suggestMsg:
		return m.receive(msg), nil
	}

	before := m.cur()
	var cmd tea.Cmd
	if key, ok := msg.(tea.KeyPressMsg); ok {
		m, cmd = m.press(key)
	} else {
		m, cmd = m.replay(msg)
	}
	if m.cur() == before {
		return m, cmd
	}
	m.stop()
	m.report, m.suggestion, m.note = nil, nil, ""
	examine := m.examine()
	return m, tea.Batch(cmd, examine)
}

// receive keeps the move of the AI, unless the request is out of date.
func (m reviewModel) receive(msg suggestMsg) reviewModel {
	if m.cancelAI == nil || msg.asked != m.asked {
		return m
	}
	m.cancelAI = nil
	switch {
	case msg.err != nil:
		m.note = "AI が指せません: " + printable(msg.err.Error())
	case !slices.Contains(m.cur().Legal(), msg.move):
		m.note = "AI が指せません: 反則の手を返しました"
	default:
		m.suggestion = &msg.move
	}
	return m
}

// replay passes msg to the replay of the game.
func (m reviewModel) replay(msg tea.Msg) (reviewModel, tea.Cmd) {
	var cmd tea.Cmd
	m.model, cmd = m.model.Update(msg)
	return m, cmd
}

func (m reviewModel) press(key tea.KeyPressMsg) (reviewModel, tea.Cmd) {
	k := key.String()
	switch {
	case k == "ctrl+c":
		m.stop()
		return m, tea.Quit
	case m.br != nil && m.br.input.Asking(): // every other key answers the input
		m.enter(key)
		return m, nil
	case k == "q":
		m.stop()
		return m, tea.Quit
	case k == "a":
		cmd := m.suggest()
		return m, cmd
	case m.br != nil:
		m.pressBranch(key)
		return m, nil
	case k == "b":
		m.fork()
		return m, nil
	}
	return m.replay(key)
}

// fork starts a branch at the position shown.
func (m *reviewModel) fork() {
	s := m.states[m.pos]
	if s.Result() != engine.Ongoing {
		m.note = "終局した局面からは指せません"
		return
	}
	m.playing = false
	in := tui.NewInput(s, m.ascii)
	in.SetFlipped(m.frames[m.pos].flipped)
	m.br = &branch{
		line:   []judge.Ply{{State: s}},
		frames: []frame{m.frames[m.pos]},
		input:  in,
	}
}

func (m *reviewModel) pressBranch(key tea.KeyPressMsg) {
	switch key.String() {
	case "v":
		m.br = nil
	case "u":
		if n := len(m.br.line) - 1; n > 0 {
			b := *m.br
			b.line, b.frames = b.line[:n], b.frames[:n]
			setInput(&b.input, b.line[n-1].State, &b.frames[n-1])
			m.br = &b
		}
	case "p":
		if m.suggestion != nil {
			m.play(*m.suggestion)
		}
	default:
		m.enter(key)
	}
}

// enter passes a key to the input of the branch and plays the move it completes.
func (m *reviewModel) enter(key tea.KeyPressMsg) {
	b := *m.br
	in, mv, ok := b.input.Update(key)
	b.input = in
	m.br = &b
	if ok {
		m.play(mv)
	}
}

// play adds mv, a legal move, to the branch.
func (m *reviewModel) play(mv engine.Move) {
	b := *m.br
	s := m.cur().Clone()
	f, err := advance(s, &b.frames[len(b.frames)-1], mv)
	if err != nil {
		panic("replay: " + err.Error()) // mv is legal
	}
	// Clipped, so that an older model keeps its positions.
	b.line = append(slices.Clip(b.line), judge.Ply{State: s, Move: mv})
	b.frames = append(slices.Clip(b.frames), f)
	setInput(&b.input, s, &f)
	m.br = &b
}

// mateLines tells what the searches found about the position shown.
func (m *reviewModel) mateLines() []string {
	r := m.report
	if r == nil {
		return []string{"詰み: 調べています…", ""}
	}
	side := sideNames[m.cur().Turn()]
	text := "詰み: " + side + "に詰みはありません"
	switch {
	case r.Over:
		text = "詰み: 終局しています"
	case r.Mate == mate.Mate:
		text = "詰み: " + side + "に詰みがあります"
	case r.Mate == mate.Unknown:
		text = fmt.Sprintf("詰み: 分かりません（探索が上限の %d 節点に達しました）", m.maxNodes)
	}
	var points []string
	switch r.Missed {
	case judge.Yes:
		points = append(points, "詰みを逃した手です")
	case judge.Unsure:
		points = append(points, "詰みを逃したかは分かりません")
	}
	switch r.Gave {
	case judge.Yes:
		points = append(points, "相手に詰みを与えた手です")
	case judge.Unsure:
		points = append(points, "詰みを与えたかは分かりません")
	}
	point := ""
	if len(points) > 0 {
		point = "指摘: " + strings.Join(points, "、")
	}
	return []string{text, point}
}

// suggestionLine tells the move that the AI suggests.
func (m *reviewModel) suggestionLine() string {
	head := "AI の候補手（" + m.aiName + "）: "
	switch {
	case m.note != "":
		return m.note
	case m.cancelAI != nil:
		return head + "考え中…"
	case m.suggestion == nil:
		return ""
	}
	text, err := m.cur().FormatMove(*m.suggestion)
	if err != nil {
		panic("replay: " + err.Error()) // the suggestion is a legal move
	}
	return head + text
}

// View implements tea.Model.
func (m reviewModel) View() tea.View {
	var lines []string
	if m.br == nil {
		board, status := m.lines()
		lines = slices.Concat(board, status, m.mateLines(), []string{
			m.suggestionLine(), legend(m.ascii), replayHelp, "b 分岐して指す  a AI の候補手",
		})
	} else {
		lines = m.branchLines()
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	return v
}

func (m *reviewModel) branchLines() []string {
	f := &m.br.frames[len(m.br.frames)-1]
	status := m.br.input.Status()
	if res := m.cur().Result(); res != engine.Ongoing {
		plies := m.pos + len(m.br.line) - 1 // from the start of the game
		status = "結果: " + kifu.FormatResult(res, plies) + "（u で 1 手戻す）"
	}
	return slices.Concat([]string{
		playerLine(f, engine.White, m.white),
		m.br.input.Board(),
		playerLine(f, engine.Black, m.black),
		fmt.Sprintf("分岐: 本譜 %d手目から %d手  手番: %s", m.pos, len(m.br.line)-1, sideNames[f.turn]),
		lastMoveLine(f),
		status,
	}, m.mateLines(), []string{
		m.suggestionLine(),
		tui.InputHelp + "  " + legend(m.ascii),
		"u 1手戻す  a 候補手  p 候補手を指す  v 本譜に戻る  q 終了",
	})
}
