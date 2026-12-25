package engine

import (
	"math/bits"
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

// The squares that a piece can step to, and the directions of dirs8 in which it
// slides, are built once so that move generation only reads them.
var (
	stepTable = func() (t [2][Stone + 1][NumSq][]Square) {
		for _, c := range []Color{Black, White} {
			for k := range Stone + 1 {
				for q := range Square(NumSq) {
					x, y := q.XY()
					for _, o := range stepOffsets(k, forward(c)) {
						if onBoard(x+o[0], y+o[1]) {
							t[c][k][q] = append(t[c][k][q], sq(x+o[0], y+o[1]))
						}
					}
				}
			}
		}
		return t
	}()
	slideTable = func() (t [2][Stone + 1][]int) {
		for _, c := range []Color{Black, White} {
			for k := range Stone + 1 {
				for _, d := range slideDirs(k, forward(c)) {
					t[c][k] = append(t[c][k], slices.Index(dirs8[:], d))
				}
			}
		}
		return t
	}()
)

// reachTable holds the squares that a piece could move to if the others did not
// matter. It is a quick way to tell that a piece cannot reach any of some squares.
var reachTable = func() (t [2][Stone + 1][NumSq]squareSet) {
	for c := range t {
		for k := range Stone + 1 {
			for q := range Square(NumSq) {
				for _, to := range stepTable[c][k][q] {
					t[c][k][q].add(to)
				}
				for _, d := range slideTable[c][k] {
					for _, to := range rays[q][d] {
						t[c][k][q].add(to)
					}
				}
			}
		}
	}
	return t
}()

// squareSet is a set of squares, one bit per square.
type squareSet [2]uint64

func (b *squareSet) add(q Square)     { b[q>>6&1] |= 1 << (q & 63) }
func (b squareSet) has(q Square) bool { return b[q>>6&1]&(1<<(q&63)) != 0 }
func (b squareSet) len() int          { return bits.OnesCount64(b[0]) + bits.OnesCount64(b[1]) }
func (b squareSet) meets(c squareSet) bool {
	return b[0]&c[0] != 0 || b[1]&c[1] != 0
}

// movable reports whether from holds a piece that the player to move can move.
func (s *State) movable(from Square) bool { return s.movableBy(from, s.turn) }

// movableBy reports whether from holds a piece that c moves on its turns.
func (s *State) movableBy(from Square, c Color) bool {
	p := s.board[from]
	return p.Kind != NoPiece && p.Kind != Stone && p.Owner == c
}

// targetSet returns the squares the piece on from can move to.
func (s *State) targetSet(from Square) (set squareSet) {
	p := s.board[from]
	for _, to := range stepTable[p.Owner][p.Kind][from] {
		if t := s.board[to]; t.Kind == NoPiece || t.Owner != p.Owner {
			set.add(to)
		}
	}
	for _, d := range slideTable[p.Owner][p.Kind] {
		for _, to := range rays[from][d] {
			t := s.board[to]
			if t.Kind == NoPiece {
				set.add(to)
				continue
			}
			if t.Owner != p.Owner {
				set.add(to)
			}
			break
		}
	}
	return set
}

// canDrop reports whether the player to move, holding a stone, may drop it on to.
func (s *State) canDrop(to Square) bool {
	if s.board[to].Kind != NoPiece {
		return false
	}
	for d := range dirs8 {
		if s.run(rays[to][d], s.turn, NoSquare) > 0 {
			return true
		}
	}
	return false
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
	if !s.targetSet(m.From).has(m.To) {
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
		if s.movable(from) && s.targetSet(from) != (squareSet{}) {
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
	// Collect on the stack first so that the result is allocated only once.
	// The moves are generated in their order: drops first, as NoSquare is the
	// smallest From.
	var buf [256]Move
	moves := buf[:0]
	if s.stones[s.turn] > 0 {
		for to := Square(0); to < NumSq; to++ {
			if s.canDrop(to) {
				moves = append(moves, Move{From: NoSquare, To: to})
			}
		}
	}

	for from := Square(0); from < NumSq; from++ {
		if !s.movable(from) {
			continue
		}
		for i, word := range s.targetSet(from) {
			for ; word != 0; word &= word - 1 {
				to := Square(i*64 + bits.TrailingZeros64(word))
				plain, promote := s.promotions(from, to)
				if plain {
					moves = append(moves, Move{From: from, To: to})
				}
				if promote {
					moves = append(moves, Move{From: from, To: to, Promote: true})
				}
			}
		}
	}
	if len(moves) == 0 {
		return nil
	}
	return slices.Clone(moves)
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
