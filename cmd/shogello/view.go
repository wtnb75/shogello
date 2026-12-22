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

// View implements tea.Model.
func (m model) View() tea.View {
	f := &m.frames[m.pos]
	player := func(c engine.Color, name string) string {
		// The name comes last: a long one is cut at the edge of the terminal.
		return fmt.Sprintf("%s: 持ち石 %d  %s", sideNames[c], f.stones[c], name)
	}
	auto := "停止"
	if m.playing {
		auto = "再生中"
	}

	v := tea.NewView(strings.Join([]string{
		player(engine.White, m.white),
		m.board(),
		player(engine.Black, m.black),
		"",
		fmt.Sprintf("手数: %d/%d  手番: %s", m.pos, len(m.frames)-1, sideNames[f.turn]),
		lastMoveLine(f),
		"結果: " + m.result,
		fmt.Sprintf("自動再生: %s（間隔 %s）", auto, m.interval),
		"",
		legend(m.ascii),
		"←/→ 1手  Home/End 最初/最後  Space 自動再生  +/- 速度  q 終了",
	}, "\n"))
	v.AltScreen = true
	return v
}
