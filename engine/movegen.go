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

type offsets [2][Stone + 1][][2]int // indexed by owner and kind

// The tables are built once so that move generation does not allocate them.
var (
	stepTable  = offsetTable(stepOffsets)
	slideTable = offsetTable(slideDirs)
)

func offsetTable(gen func(Kind, int) [][2]int) (t offsets) {
	for _, c := range []Color{Black, White} {
		for k := range Stone + 1 {
			t[c][k] = gen(k, forward(c))
		}
	}
	return t
}

// movable reports whether from holds a piece that the player to move can move.
func (s *State) movable(from Square) bool {
	p := s.board[from]
	return p.Kind != NoPiece && p.Kind != Stone && p.Owner == s.turn
}

// targets calls yield for each square the piece on from can move to, until
// yield returns false. It reports whether every target was visited.
func (s *State) targets(from Square, yield func(to Square) bool) bool {
	p := s.board[from]
	fx, fy := from.XY()
	for _, o := range stepTable[p.Owner][p.Kind] {
		tx, ty := fx+o[0], fy+o[1]
		if !onBoard(tx, ty) {
			continue
		}
		if t := s.board[sq(tx, ty)]; t.Kind == NoPiece || t.Owner != p.Owner {
			if !yield(sq(tx, ty)) {
				return false
			}
		}
	}
	for _, d := range slideTable[p.Owner][p.Kind] {
		tx, ty := fx+d[0], fy+d[1]
		for onBoard(tx, ty) {
			t := s.board[sq(tx, ty)]
			if t.Kind != NoPiece && t.Owner == p.Owner {
				break
			}
			if !yield(sq(tx, ty)) {
				return false
			}
			if t.Kind != NoPiece {
				break
			}
			tx, ty = tx+d[0], ty+d[1]
		}
	}
	return true
}

// canDrop reports whether the player to move, holding a stone, may drop it on to.
func (s *State) canDrop(to Square) bool {
	if s.board[to].Kind != NoPiece {
		return false
	}
	var buf [NumSq]Square
	return len(s.flips(to, s.turn, buf[:0])) > 0
}

// isLegal reports whether m is one of Legal(), without listing all moves.
func (s *State) isLegal(m Move) bool {
	if s.result != Ongoing || m.To < 0 || m.To >= NumSq {
		return false
	}
	if m.IsDrop() {
		return !m.Promote && s.stones[s.turn] > 0 && s.canDrop(m.To)
	}
	if m.From < 0 || m.From >= NumSq || !s.movable(m.From) {
		return false
	}
	if s.targets(m.From, func(to Square) bool { return to != m.To }) {
		return false // m.To is not a target
	}
	plain, promote := s.promotions(m.From, m.To)
	if m.Promote {
		return promote
	}
	return plain
}

// hasLegalMove reports whether Legal() is not empty, stopping at the first move.
func (s *State) hasLegalMove() bool {
	if s.result != Ongoing {
		return false
	}
	for from := Square(0); from < NumSq; from++ {
		// Every target gives at least one move.
		if s.movable(from) && !s.targets(from, func(Square) bool { return false }) {
			return true
		}
	}
	if s.stones[s.turn] > 0 {
		for to := Square(0); to < NumSq; to++ {
			if s.canDrop(to) {
				return true
			}
		}
	}
	return false
}

// Legal returns the legal moves of the player to move, sorted by From, To, Promote.
// It returns nil once the game has ended.
func (s *State) Legal() []Move {
	if s.result != Ongoing {
		return nil
	}
	var moves []Move

	for from := Square(0); from < NumSq; from++ {
		if !s.movable(from) {
			continue
		}
		s.targets(from, func(to Square) bool {
			plain, promote := s.promotions(from, to)
			if plain {
				moves = append(moves, Move{From: from, To: to})
			}
			if promote {
				moves = append(moves, Move{From: from, To: to, Promote: true})
			}
			return true
		})
	}

	if s.stones[s.turn] > 0 {
		for to := Square(0); to < NumSq; to++ {
			if s.canDrop(to) {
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

// promotions reports which variants of the piece move from->to are allowed:
// without promotion, with promotion, or both.
func (s *State) promotions(from, to Square) (plain, promote bool) {
	p := s.board[from]
	_, fy := from.XY()
	_, ty := to.XY()
	if !promotable(p.Kind) || (!inZone(p.Owner, ty) && !inZone(p.Owner, fy)) {
		return true, false
	}
	forced := false
	switch p.Kind {
	case Pawn, Lance:
		forced = isLastRank(p.Owner, ty)
	case Knight:
		forced = isTwoFurthest(p.Owner, ty)
	}
	if forced {
		return false, true
	}
	// As in Ludii, the move that reaches the move limit ends the game before
	// the promotion choice. (King loss is decided only after the choice.)
	return true, s.ply+1 < s.moveLimit
}
