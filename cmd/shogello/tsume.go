package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"shogello/engine"
	"shogello/tui"
)

// mateProblem is a problem ready to be shown.
type mateProblem struct {
	frames []frame // frames[i] is the position after i moves of the solution
	source string  // file name of the record
	start  *engine.State
	moves  []engine.Move // the solution
}

// tsumeModel is the state of the problem viewer.
type tsumeModel struct {
	problems []mateProblem
	ascii    bool

	cur int // the problem shown
	pos int // moves of its solution played

	ch       *challenge // nil while the solution is viewed
	maxNodes int        // node limit of one search
	searches int        // searches started, to tell their results apart
}

// newTsumeModel reads a file of shogello-tsume, one JSON object per line. One
// bad line fails the whole file, so that a broken file is noticed.
func newTsumeModel(text string, ascii bool) (tsumeModel, error) {
	if text == "" {
		return tsumeModel{}, errors.New("no problem in the file")
	}
	var problems []mateProblem
	for i, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		p, err := readProblem(line)
		if err != nil {
			return tsumeModel{}, fmt.Errorf("line %d: %.200v", i+1, err)
		}
		problems = append(problems, p)
	}
	return tsumeModel{problems: problems, ascii: ascii, maxNodes: defaultMaxNodes}, nil
}

// readProblem reads a line and plays its solution, which has to end in a mate.
// The side to move and the length of the mate are taken from the position and
// the solution; "turn" and "plies" are optional and have to agree with them.
func readProblem(line string) (mateProblem, error) {
	var in struct {
		Position string   `json:"position"`
		Solution []string `json:"solution"`
		Source   string   `json:"source"`
		Turn     *string  `json:"turn"`
		Plies    *int     `json:"plies"`
	}
	if err := json.Unmarshal([]byte(line), &in); err != nil {
		return mateProblem{}, err
	}
	s, err := engine.ParsePosition(in.Position)
	if err != nil {
		return mateProblem{}, err
	}
	attacker := s.Turn()
	if in.Turn != nil && *in.Turn != attacker.String() {
		return mateProblem{}, fmt.Errorf("turn is %q, but %v is to move", *in.Turn, attacker)
	}
	if len(in.Solution) == 0 {
		return mateProblem{}, errors.New("no solution")
	}
	start := s.Clone()
	frames := []frame{snapshot(s)}
	var moves []engine.Move
	for i, text := range in.Solution {
		fail := func(err error) (mateProblem, error) {
			return mateProblem{}, fmt.Errorf("move %d of the solution: %w", i+1, err)
		}
		if s.Result() != engine.Ongoing {
			return fail(errors.New("the game is already over"))
		}
		mv, err := s.ParseMove(text)
		if err != nil {
			return fail(err)
		}
		f, err := advance(s, &frames[i], mv)
		if err != nil {
			// The error of the engine shows the move as numbers of squares.
			return fail(fmt.Errorf("illegal move %q", text))
		}
		frames = append(frames, f)
		moves = append(moves, mv)
	}
	if in.Plies != nil && *in.Plies != len(moves) {
		return mateProblem{}, fmt.Errorf("plies is %d, but the solution has %d moves", *in.Plies, len(moves))
	}
	// A win on pieces at the move limit is not a mate.
	if s.Result() != winOf(attacker) || s.EndReason() == engine.MoveLimitReached {
		return mateProblem{}, errors.New("the solution does not end in a mate")
	}
	return mateProblem{frames: frames, source: printable(in.Source), start: start, moves: moves}, nil
}

// Init implements tea.Model.
func (m tsumeModel) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m tsumeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if r, ok := msg.(replyMsg); ok {
		return m.receive(r), nil
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	if m.ch != nil {
		return m.updateChallenge(key)
	}
	switch key.String() {
	case "c":
		m.ch = newChallenge(&m.problems[m.cur], m.ascii)
	case "left":
		m.pos = max(m.pos-1, 0)
	case "right":
		m.pos = min(m.pos+1, len(m.problems[m.cur].frames)-1)
	case "n":
		if m.cur < len(m.problems)-1 {
			m.cur, m.pos = m.cur+1, 0
		}
	case "p":
		if m.cur > 0 {
			m.cur, m.pos = m.cur-1, 0
		}
	case "q", "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func stonesLine(f *frame, c engine.Color) string {
	return fmt.Sprintf("%s: 持ち石 %d", sideNames[c], f.stones[c])
}

// View implements tea.Model.
func (m tsumeModel) View() tea.View {
	if m.ch != nil {
		return m.challengeView()
	}
	p := &m.problems[m.cur]
	f := &p.frames[m.pos]
	moves := len(p.frames) - 1
	v := tea.NewView(strings.Join([]string{
		fmt.Sprintf("問題 %d/%d  手番: %s  詰みまで %d手", m.cur+1, len(m.problems), sideNames[p.frames[0].turn], moves),
		// The name comes last: a long one is cut at the edge of the terminal.
		"元の棋譜: " + p.source,
		"",
		stonesLine(f, engine.White),
		tui.Board{Pieces: f.board, Flipped: f.flipped, ASCII: m.ascii}.String(),
		stonesLine(f, engine.Black),
		"",
		fmt.Sprintf("解: %d/%d手", m.pos, moves),
		lastMoveLine(f),
		"",
		legend(m.ascii),
		"←/→ 解を追う  c 挑戦する  n/p 次/前の問題  q 終了",
	}, "\n"))
	v.AltScreen = true
	return v
}
