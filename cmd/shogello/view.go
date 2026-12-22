package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"shogello/engine"
	"shogello/tui"
)

var sideNames = [2]string{engine.Black: "先手", engine.White: "後手"}

// board renders the current position.
func (m model) board() string {
	f := &m.frames[m.pos]
	return tui.Board{Pieces: f.board, Flipped: f.flipped, ASCII: m.ascii}.String()
}

// lastMoveLine tells the move that led to f.
func lastMoveLine(f *frame) string {
	if f.last == "" {
		return "直前の手: なし"
	}
	return "直前の手: " + sideNames[f.turn.Opp()] + " " + f.last
}

// ownerLegend explains how the board shows the pieces of white.
func ownerLegend(ascii bool) string {
	if ascii {
		return "小文字: 後手"
	}
	return "v: 後手"
}

// legend explains the marks of the board.
func legend(ascii bool) string {
	return ownerLegend(ascii) + "  *: 直前の手で寝返った駒"
}

// The keys of the replay.
const replayHelp = "←/→ 1手  Home/End 最初/最後  Space 自動再生  +/- 速度  q 終了"

// lines returns the board with the players, and the lines that tell the state of
// the replay.
func (m model) lines() (board, status []string) {
	f := &m.frames[m.pos]
	auto := "停止"
	if m.playing {
		auto = "再生中"
	}
	board = []string{playerLine(f, engine.White, m.white), m.board(), playerLine(f, engine.Black, m.black)}
	status = []string{
		fmt.Sprintf("手数: %d/%d  手番: %s", m.pos, len(m.frames)-1, sideNames[f.turn]),
		lastMoveLine(f),
		"結果: " + m.result,
		fmt.Sprintf("自動再生: %s（間隔 %s）", auto, m.interval),
	}
	return board, status
}

// playerLine tells the stones and the name of a player.
func playerLine(f *frame, c engine.Color, name string) string {
	// The name comes last: a long one is cut at the edge of the terminal.
	return stonesLine(f, c) + "  " + name
}

// View implements tea.Model.
func (m model) View() tea.View {
	board, status := m.lines()
	lines := append(append(board, ""), status...)
	v := tea.NewView(strings.Join(append(lines, "", legend(m.ascii), replayHelp), "\n"))
	v.AltScreen = true
	return v
}
