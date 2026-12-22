package main

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"shogello/engine"
	"shogello/kifu"
)

// Bounds of the automatic replay interval; + and - halve and double it.
const (
	defaultInterval = time.Second
	minInterval     = 125 * time.Millisecond
	maxInterval     = 4 * time.Second
)

// frame is the position after a number of moves.
type frame struct {
	board   [engine.NumSq]engine.Piece
	flipped [engine.NumSq]bool // pieces that changed sides by the last move
	stones  [2]int
	turn    engine.Color
	last    string // text of the last move, "" at the start
}

// model is the state of the replay.
type model struct {
	frames []frame // frames[i] is the position after i moves
	// states[i] is the position after i moves and moves[i] the move played in it.
	// The states are not modified.
	states               []*engine.State
	moves                []engine.Move
	black, white, result string
	ascii                bool

	pos      int
	playing  bool
	interval time.Duration
	gen      int // identifies the running timer; ticks of older ones are ignored
}

type tickMsg struct{ gen int }

// newModel reads a record and prepares every position of it.
func newModel(text string, ascii bool) (model, error) {
	final, h, moves, err := kifu.Parse(text)
	if err != nil {
		return model{}, err
	}

	s := engine.NewGame(h.Stones, h.MoveLimit)
	m := model{
		frames:   []frame{snapshot(s)},
		states:   []*engine.State{s.Clone()},
		black:    printable(h.Black),
		white:    printable(h.White),
		result:   resultText(final.Result(), len(moves), text),
		ascii:    ascii,
		interval: defaultInterval,
	}
	for i, mv := range moves {
		if err := m.add(s, mv); err != nil {
			return model{}, fmt.Errorf("move %d: %w", i+1, err)
		}
	}
	return m, nil
}

// add plays mv on s, the last position of the replay, and keeps the new one.
func (m *model) add(s *engine.State, mv engine.Move) error {
	f, err := advance(s, &m.frames[len(m.frames)-1], mv)
	if err != nil {
		return err
	}
	m.frames = append(m.frames, f)
	m.states = append(m.states, s.Clone())
	m.moves = append(m.moves, mv)
	return nil
}

func snapshot(s *engine.State) frame {
	f := frame{turn: s.Turn(), stones: [2]int{s.Stones(engine.Black), s.Stones(engine.White)}}
	for q := range f.board {
		f.board[q] = s.At(engine.Square(q))
	}
	return f
}

// advance plays mv on s, whose position is prev, and returns the new frame.
func advance(s *engine.State, prev *frame, mv engine.Move) (frame, error) {
	moveText, err := s.FormatMove(mv)
	if err == nil {
		err = s.Apply(mv)
	}
	if err != nil {
		return frame{}, err
	}
	f := snapshot(s)
	f.last = moveText
	for q := range f.board {
		// The destination is left out: an owner change there is a capture.
		f.flipped[q] = engine.Square(q) != mv.To &&
			prev.board[q].Kind != engine.NoPiece && f.board[q].Kind != engine.NoPiece &&
			prev.board[q].Owner != f.board[q].Owner
	}
	return f, nil
}

// resultText prefers the result of the board. A game that ended for another
// reason is undecided on the board, and only the record tells how it ended.
func resultText(res engine.Result, plies int, text string) string {
	if line := kifu.FormatResult(res, plies); line != "" {
		return line
	}
	if line := kifu.ResultLine(text); line != "" {
		return printable(line)
	}
	return "未決着"
}

// printable drops control and format characters, so that text from a record
// cannot send escape sequences to the terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsGraphic(r) {
			return -1
		}
		return r
	}, s)
}

// Init implements tea.Model.
func (m model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	last := len(m.frames) - 1
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "left":
			m.pos = max(m.pos-1, 0)
		case "right":
			m.pos = min(m.pos+1, last)
		case "home":
			m.pos = 0
		case "end":
			m.pos = last
		case "space":
			if m.playing {
				m.playing = false
			} else if m.pos < last {
				m.playing = true
				cmd = m.startTimer()
			}
		case "+", "=": // "=" is "+" without shift
			cmd = m.setInterval(max(m.interval/2, minInterval))
		case "-":
			cmd = m.setInterval(min(m.interval*2, maxInterval))
		case "q", "ctrl+c":
			return m, tea.Quit
		}
	case tickMsg:
		if m.playing && msg.gen == m.gen {
			m.pos = min(m.pos+1, last)
			if m.pos < last {
				cmd = m.tick()
			}
		}
	}
	if m.pos == last {
		m.playing = false
	}
	return m, cmd
}

// startTimer replaces the running timer, if any, with a new one.
func (m *model) startTimer() tea.Cmd {
	m.gen++
	return m.tick()
}

func (m *model) tick() tea.Cmd {
	gen := m.gen
	return tea.Tick(m.interval, func(time.Time) tea.Msg { return tickMsg{gen} })
}

func (m *model) setInterval(d time.Duration) tea.Cmd {
	if d == m.interval {
		return nil
	}
	m.interval = d
	if !m.playing {
		return nil
	}
	return m.startTimer()
}
