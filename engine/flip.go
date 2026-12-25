package engine

// dirs8 lists the 8 directions as (dx, dy).
var dirs8 = [8][2]int{
	{0, -1}, {0, 1}, {-1, 0}, {1, 0},
	{-1, -1}, {1, -1}, {-1, 1}, {1, 1},
}

func onBoard(x, y int) bool { return x >= 0 && x < Size && y >= 0 && y < Size }

// rays lists, for each square and each direction of dirs8, the squares up to
// the edge of the board, the nearest first.
var rays = func() (t [NumSq][8][]Square) {
	for q := range Square(NumSq) {
		x0, y0 := q.XY()
		for i, d := range dirs8 {
			for x, y := x0+d[0], y0+d[1]; onBoard(x, y); x, y = x+d[0], y+d[1] {
				t[q][i] = append(t[q][i], sq(x, y))
			}
		}
	}
	return t
}()

// FlipCount returns how many pieces m, a legal move of the player to move,
// would flip. Promotion makes no difference. It does not change s.
func (s *State) FlipCount(m Move) int {
	n := 0
	for d := range dirs8 {
		// From is empty once the move is made; a drop has no From.
		n += s.run(rays[m.To][d], s.turn, m.From)
	}
	return n
}

// run returns how many pieces at the start of ray would flip toward a piece of
// owner: a run of one or more enemy pieces (stones and kings included) closed
// by any piece of owner. The square empty counts as empty.
func (s *State) run(ray []Square, owner Color, empty Square) int {
	for n, q := range ray {
		p := s.board[q]
		if p.Kind == NoPiece || q == empty {
			break
		}
		if p.Owner == owner {
			return n
		}
	}
	return 0
}

// flips appends to out every enemy square that would flip if a piece of owner
// were at square at: in each of 8 directions, the run that run finds. No chains.
func (s *State) flips(at Square, owner Color, out []Square) []Square {
	for d := range dirs8 {
		ray := rays[at][d]
		out = append(out, ray[:s.run(ray, owner, NoSquare)]...)
	}
	return out
}
