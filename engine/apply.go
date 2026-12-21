package engine

import (
	"errors"
	"fmt"
	"slices"
)

// undoRec holds what Undo needs to revert one Apply.
type undoRec struct {
	move     Move
	moved    Piece    // piece on From before the move (unused for drops)
	captured Piece    // piece on To before the move
	flipped  []Square // squares whose owner changed
	result   Result   // result before the move
}

var promoted = map[Kind]Kind{
	Pawn: Tokin, Silver: PromSilver, Knight: PromKnight,
	Lance: PromLance, Rook: Dragon, Bishop: Horse,
}

// Apply plays m for the player to move. It returns an error (and changes nothing)
// if m is not one of Legal().
func (s *State) Apply(m Move) error {
	if s.result != Ongoing {
		return errors.New("game is over")
	}
	if !s.isLegal(m) {
		return fmt.Errorf("illegal move %+v", m)
	}
	me := s.turn
	rec := undoRec{move: m, result: s.result, captured: s.board[m.To]}

	if m.IsDrop() {
		s.stones[me]--
		s.board[m.To] = Piece{Stone, me}
	} else {
		p := s.board[m.From]
		rec.moved = p
		if rec.captured.Kind != NoPiece {
			s.stones[me]++
		}
		s.board[m.From] = Piece{}
		if m.Promote {
			p.Kind = promoted[p.Kind]
		}
		s.board[m.To] = p
	}

	// Collect on the stack first so that the history entry allocates only once.
	var buf [NumSq]Square
	if f := s.flips(m.To, me, buf[:0]); len(f) > 0 {
		rec.flipped = slices.Clone(f)
	}
	for _, q := range rec.flipped {
		s.board[q].Owner = me
	}

	s.ply++
	s.turn = me.Opp()
	s.result, s.reason = s.judge(me)
	s.hist = append(s.hist, rec)
	return nil
}

// judge decides the result after mover has just moved (s.turn is already the opponent).
// Priority: king lost, then move limit, then no moves.
func (s *State) judge(mover Color) (Result, EndReason) {
	win := BlackWin
	if mover == White {
		win = WhiteWin
	}
	if !s.hasKing(mover.Opp()) {
		return win, KingLost
	}
	if s.ply >= s.moveLimit {
		var n [2]int
		for _, p := range s.board {
			if p.Kind != NoPiece {
				n[p.Owner]++
			}
		}
		switch {
		case n[Black] > n[White]:
			return BlackWin, MoveLimitReached
		case n[Black] < n[White]:
			return WhiteWin, MoveLimitReached
		}
		return Draw, MoveLimitReached
	}
	if !s.hasLegalMove() {
		return win, NoMoves
	}
	return Ongoing, NotEnded
}

func (s *State) hasKing(c Color) bool {
	for _, p := range s.board {
		if p.Kind == King && p.Owner == c {
			return true
		}
	}
	return false
}

// Undo reverts the last Apply. It does nothing if no move has been played.
func (s *State) Undo() {
	if len(s.hist) == 0 {
		return
	}
	rec := s.hist[len(s.hist)-1]
	s.hist = s.hist[:len(s.hist)-1]
	me := s.turn.Opp()

	for _, q := range rec.flipped {
		s.board[q].Owner = me.Opp()
	}
	if rec.move.IsDrop() {
		s.board[rec.move.To] = Piece{}
		s.stones[me]++
	} else {
		s.board[rec.move.From] = rec.moved
		s.board[rec.move.To] = rec.captured
		if rec.captured.Kind != NoPiece {
			s.stones[me]--
		}
	}
	s.ply--
	s.turn = me
	s.result = rec.result
	s.reason = NotEnded
}

// Clone returns an independent copy of the state, history included.
func (s *State) Clone() *State {
	c := *s
	c.hist = make([]undoRec, len(s.hist))
	copy(c.hist, s.hist)
	return &c
}
