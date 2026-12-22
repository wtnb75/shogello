package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"shogello/engine"
)

// InputHelp describes the keys and the marks of Input.
const InputHelp = "矢印 移動  Enter 選ぶ・指す  s 石を打つ  Esc 取り消し\n" +
	"[ ]: カーソル  #: 行ける場所  =: 選んだ駒"

type inputMode int

const (
	choosingPiece  inputMode = iota
	choosingSquare           // a piece is selected
	choosingDrop             // a stone is to be dropped
	askingPromotion
)

// Input lets a player enter one of the legal moves of a position: the arrow
// keys move a cursor, Enter selects a piece and its destination, and "s" drops
// a stone. It does not play the move; the caller does, and then sets the next
// position; until then no other move can be entered. Keys other than those are
// left to the caller. While Asking, the caller must pass every key to Update
// except ctrl+c, which it handles first so that the screen can always be left.
type Input struct {
	board Board
	turn  engine.Color
	legal []engine.Move

	cursor   engine.Square
	mode     inputMode
	from, to engine.Square // the selected piece, and the destination while asking
	note     string        // why the last key did nothing
}

// NewInput returns an input for the position, with the cursor on the side of
// the player to move.
func NewInput(s *engine.State, ascii bool) Input {
	in := Input{board: Board{ASCII: ascii}, cursor: 6*engine.Size + 4} // 5七
	if s.Turn() == engine.White {
		in.cursor = 2*engine.Size + 4 // 5三
	}
	in.SetPosition(s)
	return in
}

// SetPosition replaces the position and drops any selection and the marks of
// SetFlipped; the cursor stays. It copies what it needs, so s may change
// afterwards.
func (in *Input) SetPosition(s *engine.State) {
	for q := range in.board.Pieces {
		in.board.Pieces[q] = s.At(engine.Square(q))
	}
	in.board.Flipped = [engine.NumSq]bool{}
	in.turn = s.Turn()
	in.legal = s.Legal()
	in.mode, in.note = choosingPiece, ""
}

// SetFlipped marks the pieces that changed sides by the last move. A position
// does not tell them, so the caller gives them after SetPosition.
func (in *Input) SetFlipped(flipped [engine.NumSq]bool) { in.board.Flipped = flipped }

// Cursor returns the square under the cursor.
func (in Input) Cursor() engine.Square { return in.cursor }

// Asking reports whether the input waits for the answer on a promotion.
func (in Input) Asking() bool { return in.mode == askingPromotion }

// Update handles a key. It returns true with the move that the key completed.
func (in Input) Update(key tea.KeyPressMsg) (Input, engine.Move, bool) {
	k := key.String()
	if in.mode == askingPromotion {
		switch k {
		case "y", "n":
			return in.play(engine.Move{From: in.from, To: in.to, Promote: k == "y"})
		case "esc":
			in.mode = choosingPiece
		}
		return in, engine.Move{}, false
	}

	x, y := in.cursor.XY()
	switch k {
	case "left":
		x = max(x-1, 0)
	case "right":
		x = min(x+1, engine.Size-1)
	case "up":
		y = max(y-1, 0)
	case "down":
		y = min(y+1, engine.Size-1)
	case "enter":
		return in.enter()
	case "s":
		in.toggleDrop()
		return in, engine.Move{}, false
	case "esc":
		in.mode = choosingPiece
	default:
		return in, engine.Move{}, false
	}
	in.cursor, in.note = engine.Square(y*engine.Size+x), ""
	return in, engine.Move{}, false
}

func (in *Input) toggleDrop() {
	in.note = ""
	switch {
	case in.mode == choosingDrop:
		in.mode = choosingPiece
	case slices.ContainsFunc(in.legal, engine.Move.IsDrop):
		in.mode = choosingDrop
	default:
		in.note = "石を打てる場所がありません"
	}
}

// enter acts on the square under the cursor.
func (in Input) enter() (Input, engine.Move, bool) {
	q := in.cursor
	in.note = ""

	var moves []engine.Move // the moves that end on q with the current selection
	for _, m := range in.legal {
		if m.To == q && in.selects(m) {
			moves = append(moves, m)
		}
	}
	switch {
	case len(moves) == 1:
		return in.play(moves[0])
	case len(moves) > 1: // with and without promotion
		in.mode, in.to = askingPromotion, q
	case in.mode == choosingSquare && q == in.from:
		in.mode = choosingPiece
	case slices.ContainsFunc(in.legal, func(m engine.Move) bool { return m.From == q }):
		in.mode, in.from = choosingSquare, q
	case in.mode == choosingSquare:
		in.note = "そこには指せません"
	case in.mode == choosingDrop:
		in.note = "そこには打てません"
	case in.board.Pieces[q].Kind != engine.NoPiece && in.board.Pieces[q].Owner == in.turn:
		in.note = "その駒は動かせません"
	}
	return in, engine.Move{}, false
}

// selects reports whether m is a move of the selected piece or stone.
func (in *Input) selects(m engine.Move) bool {
	switch in.mode {
	case choosingSquare:
		return m.From == in.from
	case choosingDrop:
		return m.IsDrop()
	}
	return false
}

func (in Input) play(m engine.Move) (Input, engine.Move, bool) {
	in.mode, in.note = choosingPiece, ""
	in.legal = nil // they belong to the position before the move
	return in, m, true
}

// Status tells what the input waits for, or why the last key did nothing.
func (in Input) Status() string {
	switch {
	case in.note != "":
		return in.note
	case in.mode == choosingSquare:
		return "行き先を選んでください"
	case in.mode == choosingDrop:
		return "石を打つ場所を選んでください"
	case in.mode == askingPromotion:
		return "成りますか？ (y/n)"
	}
	return "駒を選んでください"
}

// Board renders the position in cells of six columns: the four of a replay cell
// between the brackets of the cursor. The fourth column of those four marks the
// selected piece and the squares that it can go to. The column of the right
// bracket has "*" on a flipped piece, unless the cursor is there.
func (in Input) Board() string {
	var targets [engine.NumSq]bool
	for _, m := range in.legal {
		if in.selects(m) {
			targets[m.To] = true
		}
	}
	return in.board.draw(6, func(q engine.Square) string {
		mark := " "
		switch {
		case targets[q]:
			mark = "#"
		case (in.mode == choosingSquare || in.mode == askingPromotion) && q == in.from:
			mark = "="
		}
		text := in.board.piece(q) + mark
		switch {
		case q == in.cursor:
			return "[" + in.board.styled(q, text) + "]"
		case in.board.Flipped[q] && in.board.Pieces[q].Kind != engine.NoPiece:
			return " " + in.board.styled(q, text+"*")
		}
		return " " + in.board.styled(q, text) + " "
	})
}
