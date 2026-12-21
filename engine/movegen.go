package engine

import (
	"cmp"
	"slices"
)

func forward(c Color) int {
	if c == Black {
		return -1
	}
	return 1
}

// inZone reports whether row y is in the promotion zone (3 rows) of c.
func inZone(c Color, y int) bool {
	if c == Black {
		return y <= 2
	}
	return y >= 6
}

func isLastRank(c Color, y int) bool {
	if c == Black {
		return y == 0
	}
	return y == Size-1
}

func isTwoFurthest(c Color, y int) bool {
	if c == Black {
		return y <= 1
	}
	return y >= Size-2
}

func promotable(k Kind) bool {
	switch k {
	case Rook, Bishop, Silver, Knight, Lance, Pawn:
		return true
	}
	return false
}

// step offsets (dx, dy) relative to the mover's forward direction f.
func stepOffsets(k Kind, f int) [][2]int {
	switch k {
	case King:
		return dirs8[:]
	case Pawn:
		return [][2]int{{0, f}}
	case Silver:
		return [][2]int{{0, f}, {-1, f}, {1, f}, {-1, -f}, {1, -f}}
	case Gold, Tokin, PromSilver, PromKnight, PromLance:
		return [][2]int{{0, f}, {-1, f}, {1, f}, {-1, 0}, {1, 0}, {0, -f}}
	case Knight:
		return [][2]int{{-1, 2 * f}, {1, 2 * f}}
	case Dragon: // diagonal steps
		return [][2]int{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}}
	case Horse: // orthogonal steps
		return [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
	}
	return nil
}

// slide directions (dx, dy) relative to forward direction f.
func slideDirs(k Kind, f int) [][2]int {
	switch k {
	case Rook, Dragon:
		return [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
	case Bishop, Horse:
		return [][2]int{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}}
	case Lance:
		return [][2]int{{0, f}}
	}
	return nil
}

// Legal returns the legal moves of the player to move, sorted by From, To, Promote.
// It returns nil once the game has ended.
func (s *State) Legal() []Move {
	if s.result != Ongoing {
		return nil
	}
	me := s.turn
	f := forward(me)
	var moves []Move

	for from := Square(0); from < NumSq; from++ {
		p := s.board[from]
		if p.Kind == NoPiece || p.Kind == Stone || p.Owner != me {
			continue
		}
		fx, fy := from.XY()
		add := func(tx, ty int) {
			to := sq(tx, ty)
			moves = s.appendPromotions(moves, from, to, p, fy, ty)
		}
		for _, o := range stepOffsets(p.Kind, f) {
			tx, ty := fx+o[0], fy+o[1]
			if !onBoard(tx, ty) {
				continue
			}
			if t := s.board[sq(tx, ty)]; t.Kind == NoPiece || t.Owner != me {
				add(tx, ty)
			}
		}
		for _, d := range slideDirs(p.Kind, f) {
			tx, ty := fx+d[0], fy+d[1]
			for onBoard(tx, ty) {
				t := s.board[sq(tx, ty)]
				if t.Kind != NoPiece && t.Owner == me {
					break
				}
				add(tx, ty)
				if t.Kind != NoPiece {
					break
				}
				tx, ty = tx+d[0], ty+d[1]
			}
		}
	}

	if s.stones[me] > 0 {
		var buf []Square
		for to := Square(0); to < NumSq; to++ {
			if s.board[to].Kind != NoPiece {
				continue
			}
			if buf = s.flips(to, me, buf[:0]); len(buf) > 0 {
				moves = append(moves, Move{From: NoSquare, To: to})
			}
		}
	}

	slices.SortFunc(moves, func(a, b Move) int {
		if c := cmp.Compare(a.From, b.From); c != 0 {
			return c
		}
		if c := cmp.Compare(a.To, b.To); c != 0 {
			return c
		}
		switch {
		case a.Promote == b.Promote:
			return 0
		case !a.Promote:
			return -1
		}
		return 1
	})
	return moves
}

// appendPromotions appends the move from->to, with promotion variants when allowed.
func (s *State) appendPromotions(moves []Move, from, to Square, p Piece, fy, ty int) []Move {
	if !promotable(p.Kind) || (!inZone(p.Owner, ty) && !inZone(p.Owner, fy)) {
		return append(moves, Move{From: from, To: to})
	}
	forced := false
	switch p.Kind {
	case Pawn, Lance:
		forced = isLastRank(p.Owner, ty)
	case Knight:
		forced = isTwoFurthest(p.Owner, ty)
	}
	if !forced {
		moves = append(moves, Move{From: from, To: to})
		// As in Ludii, the move that reaches the move limit ends the game before
		// the promotion choice. (King loss is decided only after the choice.)
		if s.ply+1 >= s.moveLimit {
			return moves
		}
	}
	return append(moves, Move{From: from, To: to, Promote: true})
}
