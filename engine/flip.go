package engine

// dirs8 lists the 8 directions as (dx, dy).
var dirs8 = [8][2]int{
	{0, -1}, {0, 1}, {-1, 0}, {1, 0},
	{-1, -1}, {1, -1}, {-1, 1}, {1, 1},
}

func onBoard(x, y int) bool { return x >= 0 && x < Size && y >= 0 && y < Size }

// FlipCount returns how many pieces m, a legal move of the player to move,
// would flip. Promotion makes no difference. It does not change s.
func (s *State) FlipCount(m Move) int {
	var buf [NumSq]Square
	if m.IsDrop() {
		return len(s.flips(m.To, s.turn, buf[:0]))
	}
	t := *s // a copy: From must be empty while the flips are computed
	t.board[m.From] = Piece{}
	return len(t.flips(m.To, t.turn, buf[:0]))
}

// flips appends to out every enemy square that would flip if a piece of owner
// were at square at: in each of 8 directions, a run of one or more enemy
// pieces (stones and kings included) closed by any piece of owner. No chains.
func (s *State) flips(at Square, owner Color, out []Square) []Square {
	x0, y0 := at.XY()
	for _, d := range dirs8 {
		n := 0
		x, y := x0+d[0], y0+d[1]
		for onBoard(x, y) {
			p := s.board[sq(x, y)]
			if p.Kind == NoPiece {
				n = 0
				break
			}
			if p.Owner == owner {
				break
			}
			n++
			x, y = x+d[0], y+d[1]
		}
		if n == 0 || !onBoard(x, y) {
			continue
		}
		for i := 1; i <= n; i++ {
			out = append(out, sq(x0+d[0]*i, y0+d[1]*i))
		}
	}
	return out
}
