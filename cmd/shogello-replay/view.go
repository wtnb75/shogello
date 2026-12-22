package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"shogello/engine"
)

// Colors are only an addition: the owner and a flip are also shown by characters.
// Bubble Tea drops them on terminals without color.
const (
	whiteStyle   = "\x1b[31m"   // red
	flippedStyle = "\x1b[1;33m" // bold yellow
	resetStyle   = "\x1b[m"
)

var kanji = map[engine.Kind]string{
	engine.King: "玉", engine.Rook: "飛", engine.Bishop: "角", engine.Gold: "金",
	engine.Silver: "銀", engine.Knight: "桂", engine.Lance: "香", engine.Pawn: "歩",
	engine.Dragon: "龍", engine.Horse: "馬", engine.PromSilver: "全",
	engine.PromKnight: "圭", engine.PromLance: "杏", engine.Tokin: "と",
	engine.Stone: "石",
}

// letters are the ASCII names of black pieces; white ones are in lower case.
var letters = map[engine.Kind]string{
	engine.King: "K", engine.Rook: "R", engine.Bishop: "B", engine.Gold: "G",
	engine.Silver: "S", engine.Knight: "N", engine.Lance: "L", engine.Pawn: "P",
	engine.Dragon: "+R", engine.Horse: "+B", engine.PromSilver: "+S",
	engine.PromKnight: "+N", engine.PromLance: "+L", engine.Tokin: "+P",
	engine.Stone: "O",
}

var sideNames = [2]string{engine.Black: "先手", engine.White: "後手"}

// cell renders a square in four columns: "v歩*" or " +p*", where "*" marks a
// piece that the last move flipped. Kanji of white pieces have a "v" in front.
func (m model) cell(p engine.Piece, flipped bool) string {
	if p.Kind == engine.NoPiece {
		if m.ascii {
			return "  . "
		}
		return " .  "
	}
	lead := " "
	var name string
	if m.ascii {
		name = letters[p.Kind]
		if p.Owner == engine.White {
			name = strings.ToLower(name)
		}
		name = fmt.Sprintf("%2s", name)
	} else {
		name = kanji[p.Kind]
		if p.Owner == engine.White {
			lead = "v"
		}
	}
	mark := " "
	if flipped {
		mark = "*"
	}
	text := lead + name + mark
	switch {
	case flipped:
		return flippedStyle + text + resetStyle
	case p.Owner == engine.White:
		return whiteStyle + text + resetStyle
	}
	return text
}

// board renders the position with file numbers above and rank numbers on the right.
func (m model) board() string {
	f := &m.frames[m.pos]
	files := []string{"９", "８", "７", "６", "５", "４", "３", "２", "１"}
	ranks := []string{"一", "二", "三", "四", "五", "六", "七", "八", "九"}
	if m.ascii {
		files = []string{" 9", " 8", " 7", " 6", " 5", " 4", " 3", " 2", " 1"}
		ranks = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}
	}
	border := "+" + strings.Repeat("-", 4*engine.Size) + "+"

	var sb strings.Builder
	sb.WriteString(" ")
	for _, file := range files {
		sb.WriteString(" " + file + " ")
	}
	sb.WriteString("\n" + border)
	for y := range engine.Size {
		sb.WriteString("\n|")
		for x := range engine.Size {
			q := y*engine.Size + x
			sb.WriteString(m.cell(f.board[q], f.flipped[q]))
		}
		sb.WriteString("|" + ranks[y])
	}
	sb.WriteString("\n" + border)
	return sb.String()
}

// View implements tea.Model.
func (m model) View() tea.View {
	f := &m.frames[m.pos]
	player := func(c engine.Color, name string) string {
		// The name comes last: a long one is cut at the edge of the terminal.
		return fmt.Sprintf("%s: 持ち石 %d  %s", sideNames[c], f.stones[c], name)
	}
	last := "なし"
	if m.pos > 0 {
		last = sideNames[f.turn.Opp()] + " " + f.last
	}
	auto := "停止"
	if m.playing {
		auto = "再生中"
	}
	owner := "v: 後手"
	if m.ascii {
		owner = "小文字: 後手"
	}

	v := tea.NewView(strings.Join([]string{
		player(engine.White, m.white),
		m.board(),
		player(engine.Black, m.black),
		"",
		fmt.Sprintf("手数: %d/%d  手番: %s", m.pos, len(m.frames)-1, sideNames[f.turn]),
		"直前の手: " + last,
		"結果: " + m.result,
		fmt.Sprintf("自動再生: %s（間隔 %s）", auto, m.interval),
		"",
		owner + "  *: 直前の手で寝返った駒",
		"←/→ 1手  Home/End 最初/最後  Space 自動再生  +/- 速度  q 終了",
	}, "\n"))
	v.AltScreen = true
	return v
}
