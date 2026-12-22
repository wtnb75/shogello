package main

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"shogello/engine"
	"shogello/mate"
	"shogello/tui"
)

type phase int

const (
	attacking phase = iota // the user is to move
	thinking               // the reply is being searched for
	solved
	wrong
	undecided // the search was cut off
)

// challenge is a try of the user to mate, with the defender played by the
// solver. It is not modified once it is in a model; a change makes a copy.
type challenge struct {
	// states[i] and frames[i] are the position after i moves. The states are not
	// modified once added.
	states []*engine.State
	frames []frame
	moves  []engine.Move
	hints  []engine.Move // hints[i] mates from the i-th position of the user
	input  tui.Input
	phase  phase
	note   string // shown in place of the status of the input
	search int    // number of the running search
	cancel context.CancelFunc
}

// replyMsg is the result of the search with the number search.
type replyMsg struct {
	search  int
	defence defence
}

func newChallenge(p *mateProblem, ascii bool) *challenge {
	// A mate has to be reached within the moves of the problem. The limit is one
	// move later, so that a last move that leaves no legal move still wins.
	s := p.start.WithMoveLimit(min(p.start.MoveLimit(), p.start.Ply()+len(p.moves)+1))
	return &challenge{
		states: []*engine.State{s},
		frames: []frame{p.frames[0]},
		hints:  []engine.Move{p.moves[0]},
		input:  tui.NewInput(s, ascii),
	}
}

// clone returns a copy that can be changed without changing c.
func (c *challenge) clone() *challenge {
	d := *c
	d.states, d.frames = slices.Clone(c.states), slices.Clone(c.frames)
	d.moves, d.hints = slices.Clone(c.moves), slices.Clone(c.hints)
	return &d
}

// stop ends the running search, if any.
func (c *challenge) stop() {
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
}

// play adds the position after mv.
func (c *challenge) play(mv engine.Move) {
	s := c.states[len(c.states)-1].Clone()
	f, err := advance(s, &c.frames[len(c.frames)-1], mv)
	if err != nil {
		panic("tsume: " + err.Error()) // mv is legal
	}
	c.states, c.frames = append(c.states, s), append(c.frames, f)
	c.moves = append(c.moves, mv)
}

// showLast sets the last position to the input.
func (c *challenge) showLast() {
	setInput(&c.input, c.states[len(c.states)-1], &c.frames[len(c.frames)-1])
}

// truncate goes back to the position after n moves.
func (c *challenge) truncate(n int) {
	c.states, c.frames, c.moves = c.states[:n+1], c.frames[:n+1], c.moves[:n]
	c.showLast()
}

// undo takes back the last move of the user and the reply to it.
func (c *challenge) undo() {
	n := len(c.moves)
	if n == 0 {
		return
	}
	c.stop()
	n -= 2 - n%2 // an odd number of moves ends with one of the user
	c.truncate(n)
	c.hints = c.hints[:n/2+1]
	c.phase = attacking
}

func (m tsumeModel) updateChallenge(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := m.ch.clone()
	m.ch = c
	k := key.String()
	switch {
	case k == "ctrl+c":
		c.stop()
		return m, tea.Quit
	case c.input.Asking(): // every other key answers the input
	case k == "q":
		c.stop()
		return m, tea.Quit
	case k == "v":
		c.stop()
		m.ch = nil
		return m, nil
	case k == "u":
		c.note = ""
		c.undo()
		return m, nil
	case k == "h":
		if c.phase == attacking {
			c.showHint()
		}
		return m, nil
	}
	if c.phase != attacking {
		// Only the cursor moves; no move can be entered.
		switch k {
		case "left", "right", "up", "down":
			c.input, _, _ = c.input.Update(key)
		}
		return m, nil
	}
	c.note = ""
	in, mv, ok := c.input.Update(key)
	c.input = in
	if !ok {
		return m, nil
	}
	return m.attack(mv)
}

// attack judges a move of the user and, if it threatens the king, starts the
// search for the reply. m.ch is a copy that may be changed.
func (m tsumeModel) attack(mv engine.Move) (tea.Model, tea.Cmd) {
	c := m.ch
	attacker := c.states[len(c.states)-1].Turn()
	c.play(mv)
	s := c.states[len(c.states)-1]
	switch {
	case s.Result() != engine.Ongoing:
		c.phase = wrong
		// A win on pieces at the move limit is not a mate.
		if s.Result() == winOf(attacker) && s.EndReason() != engine.MoveLimitReached {
			c.phase = solved
		}
	case !s.KingThreatened(s.Turn()):
		c.truncate(len(c.moves) - 1)
		c.note = "詰めになっていません"
		return m, nil
	default:
		c.phase = thinking
	}
	c.showLast()
	if c.phase != thinking {
		return m, nil
	}

	m.searches++
	c.search = m.searches
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	prefer, _ := nextOfSolution(c.moves, m.problems[m.cur].moves)
	id, after, maxNodes := c.search, s.Clone(), m.maxNodes
	return m, func() tea.Msg {
		defer cancel()
		return replyMsg{id, chooseReply(ctx, after, maxNodes, prefer)}
	}
}

// nextOfSolution returns the move of the solution that follows moves. It
// reports false, with the zero Move, if moves left the solution or ended it.
func nextOfSolution(moves, solution []engine.Move) (engine.Move, bool) {
	if len(moves) >= len(solution) || !slices.Equal(moves, solution[:len(moves)]) {
		return engine.Move{}, false
	}
	return solution[len(moves)], true
}

// receive plays the reply that a search found, unless the search is out of date.
func (m tsumeModel) receive(msg replyMsg) tsumeModel {
	if m.ch == nil || m.ch.phase != thinking || m.ch.search != msg.search {
		return m
	}
	c := m.ch.clone()
	m.ch = c
	c.cancel = nil
	d := msg.defence
	if d.verdict == mate.Unknown {
		c.phase = undecided
		return m
	}
	c.play(d.reply)
	c.showLast()
	if d.verdict == mate.NoMate {
		c.phase = wrong
		return m
	}
	c.phase = attacking
	hint := d.next
	if mv, ok := nextOfSolution(c.moves, m.problems[m.cur].moves); ok {
		hint = mv
	}
	c.hints = append(c.hints, hint)
	return m
}

func (c *challenge) showHint() {
	text, err := c.states[len(c.states)-1].FormatMove(c.hints[len(c.hints)-1])
	if err != nil {
		panic("tsume: " + err.Error()) // the hint is a move of the position
	}
	c.note = "解の手: " + text
}

func (c *challenge) status() string {
	switch c.phase {
	case thinking:
		return "考え中…"
	case solved:
		return "正解"
	case wrong:
		return "不正解（u で 1 手戻す）"
	case undecided:
		return "分かりません: 探索が上限に達しました（u で 1 手戻す）"
	}
	if c.note != "" {
		return c.note
	}
	return c.input.Status()
}

func (m tsumeModel) challengeView() tea.View {
	p, c := &m.problems[m.cur], m.ch
	f := &c.frames[len(c.frames)-1]
	v := tea.NewView(strings.Join([]string{
		fmt.Sprintf("問題 %d/%d  挑戦  手番: %s  詰みまで %d手",
			m.cur+1, len(m.problems), sideNames[p.frames[0].turn], len(p.moves)),
		// The name comes last: a long one is cut at the edge of the terminal.
		"元の棋譜: " + p.source,
		stonesLine(f, engine.White),
		c.input.Board(),
		stonesLine(f, engine.Black),
		// A reply that escapes the last move of the problem is not counted.
		fmt.Sprintf("手数: %d/%d手", min(len(c.moves), len(p.moves)), len(p.moves)),
		lastMoveLine(f),
		c.status(),
		"",
		tui.InputHelp + "  " + legend(m.ascii),
		"u 1手戻す  h 解を見る  v 閲覧に戻る  q 終了",
	}, "\n"))
	v.AltScreen = true
	return v
}
