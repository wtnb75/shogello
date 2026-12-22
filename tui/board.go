// Package tui has the parts that the terminal screens share: drawing the board
// and entering a move.
package tui

import (
	"fmt"
	"strings"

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

// Board is the pieces to draw.
type Board struct {
	Pieces  [engine.NumSq]engine.Piece
	Flipped [engine.NumSq]bool // pieces that changed sides by the last move
	ASCII   bool               // ASCII letters instead of kanji
}

// piece returns a square in three columns, "v歩" or " +p". Kanji of white pieces
// have a "v" in front.
func (b *Board) piece(q engine.Square) string {
	p := b.Pieces[q]
	if p.Kind == engine.NoPiece {
		if b.ASCII {
			return "  ."
		}
		return " . "
	}
	if b.ASCII {
		name := letters[p.Kind]
		if p.Owner == engine.White {
			name = strings.ToLower(name)
		}
		return fmt.Sprintf(" %2s", name)
	}
	if p.Owner == engine.White {
		return "v" + kanji[p.Kind]
	}
	return " " + kanji[p.Kind]
}

// styled colors the text of a square by its piece.
func (b *Board) styled(q engine.Square, text string) string {
	p := b.Pieces[q]
	switch {
	case p.Kind == engine.NoPiece:
		return text
	case b.Flipped[q]:
		return flippedStyle + text + resetStyle
	case p.Owner == engine.White:
		return whiteStyle + text + resetStyle
	}
	return text
}

// cell renders a square in four columns: "v歩*" or " +p*", where "*" marks a
// piece that the last move flipped.
func (b *Board) cell(q engine.Square) string {
	mark := " "
	if b.Flipped[q] && b.Pieces[q].Kind != engine.NoPiece {
		mark = "*"
	}
	return b.styled(q, b.piece(q)+mark)
}

// String renders the position with file numbers above and rank numbers on the right.
func (b Board) String() string { return b.draw(4, b.cell) }

// draw renders the board with cells of the given even width.
func (b *Board) draw(width int, cell func(engine.Square) string) string {
	files := []string{"９", "８", "７", "６", "５", "４", "３", "２", "１"}
	ranks := []string{"一", "二", "三", "四", "五", "六", "七", "八", "九"}
	if b.ASCII {
		files = []string{" 9", " 8", " 7", " 6", " 5", " 4", " 3", " 2", " 1"}
		ranks = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}
	}
	border := "+" + strings.Repeat("-", width*engine.Size) + "+"
	pad := strings.Repeat(" ", (width-2)/2) // around a file number of two columns

	var sb strings.Builder
	sb.WriteString(" ")
	for _, file := range files {
		sb.WriteString(pad + file + pad)
	}
	sb.WriteString("\n" + border)
	for y := range engine.Size {
		sb.WriteString("\n|")
		for x := range engine.Size {
			sb.WriteString(cell(engine.Square(y*engine.Size + x)))
		}
		sb.WriteString("|" + ranks[y])
	}
	sb.WriteString("\n" + border)
	return sb.String()
}
