package engine

import "slices"

// WinningMoves returns the moves of Legal() that win at once by capturing or
// flipping the opponent's king, in the order of Legal(). A promoting move and
// its non-promoting variant are both listed when both are legal. It returns nil
// if there is none, or once the game has ended.
func (s *State) WinningMoves() []Move {
	// Work on a copy: takesKing edits the board while it looks for flips.
	t := *s
	moves := slices.DeleteFunc(s.Legal(), func(m Move) bool { return !t.takesKing(m) })
	if len(moves) == 0 {
		return nil
	}
	return moves
}

// KingThreatened reports whether the opponent of c could win with its next move
// by capturing or flipping c's king. It always assumes that the opponent of c is
// to move: when it is really c's turn, the answer is for the same board and
// stones with the turn passed to the opponent. It returns false once the game
// has ended.
func (s *State) KingThreatened(c Color) bool {
	if s.result != Ongoing {
		return false
	}
	king := Square(slices.Index(s.board[:], Piece{King, c}))
	if king < 0 {
		return false
	}
	// Instead of computing the flips of every move, mark once the squares on
	// which an arriving piece of the opponent would capture or flip the king.
	var takes [NumSq]bool
	takes[king] = true
	kx, ky := king.XY()
	for _, d := range dirs8 {
		// A flip needs a piece of the opponent behind the king, after nothing
		// but pieces of c. The arriving piece cannot be that one: none can move
		// from there to the other side of the king.
		x, y := kx-d[0], ky-d[1]
		for onBoard(x, y) && s.board[sq(x, y)].Kind != NoPiece && s.board[sq(x, y)].Owner == c {
			x, y = x-d[0], y-d[1]
		}
		if !onBoard(x, y) || s.board[sq(x, y)].Kind == NoPiece {
			continue
		}
		// In front of the king, it can capture any piece of the run of c, or
		// arrive on the empty square that ends the run.
		for x, y = kx+d[0], ky+d[1]; onBoard(x, y); x, y = x+d[0], y+d[1] {
			p := s.board[sq(x, y)]
			if p.Kind == NoPiece {
				// A drop that flips a king flips something, so it is legal.
				if s.stones[c.Opp()] > 0 {
					return true
				}
				takes[sq(x, y)] = true
				break
			}
			if p.Owner != c {
				break
			}
			takes[sq(x, y)] = true
		}
	}

	t := *s // shallow copy to change the turn; the history is not used
	t.turn = c.Opp()
	for from := Square(0); from < NumSq; from++ {
		// targets returns false when the callback stopped it at such a square.
		if t.movable(from) && !t.targets(from, func(to Square) bool { return !takes[to] }) {
			return true
		}
	}
	return false
}

// takesKing reports whether m, a move of the player to move, captures or flips
// the opponent's king. Promotion makes no difference. It empties m.From while
// it computes the flips and restores it before returning.
func (s *State) takesKing(m Move) bool {
	enemyKing := Piece{King, s.turn.Opp()}
	if s.board[m.To] == enemyKing {
		return true
	}
	var moved Piece
	if !m.IsDrop() {
		moved = s.board[m.From]
		s.board[m.From] = Piece{}
	}
	var buf [NumSq]Square
	found := slices.ContainsFunc(s.flips(m.To, s.turn, buf[:0]), func(q Square) bool {
		return s.board[q] == enemyKing
	})
	if !m.IsDrop() {
		s.board[m.From] = moved
	}
	return found
}
