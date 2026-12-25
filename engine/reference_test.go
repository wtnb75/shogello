package engine

import (
	"cmp"
	"math/rand"
	"slices"
	"testing"
)

// The straightforward versions of the move generation, as a reference for the
// table driven ones: they walk the board square by square.

func refFlips(s *State, at Square, owner Color) []Square {
	var out []Square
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

// refTargets returns the squares the piece on from can move to, in the order
// of the step offsets and then the slide directions.
func refTargets(s *State, from Square) []Square {
	var out []Square
	p := s.board[from]
	fx, fy := from.XY()
	for _, o := range stepOffsets(p.Kind, forward(p.Owner)) {
		tx, ty := fx+o[0], fy+o[1]
		if onBoard(tx, ty) {
			if t := s.board[sq(tx, ty)]; t.Kind == NoPiece || t.Owner != p.Owner {
				out = append(out, sq(tx, ty))
			}
		}
	}
	for _, d := range slideDirs(p.Kind, forward(p.Owner)) {
		for tx, ty := fx+d[0], fy+d[1]; onBoard(tx, ty); tx, ty = tx+d[0], ty+d[1] {
			t := s.board[sq(tx, ty)]
			if t.Kind != NoPiece && t.Owner == p.Owner {
				break
			}
			out = append(out, sq(tx, ty))
			if t.Kind != NoPiece {
				break
			}
		}
	}
	return out
}

func refLegal(s *State) []Move {
	if s.result != Ongoing {
		return nil
	}
	var moves []Move
	for from := Square(0); from < NumSq; from++ {
		if !s.movable(from) {
			continue
		}
		for _, to := range refTargets(s, from) {
			plain, promote := s.promotions(from, to)
			if plain {
				moves = append(moves, Move{From: from, To: to})
			}
			if promote {
				moves = append(moves, Move{From: from, To: to, Promote: true})
			}
		}
	}
	if s.stones[s.turn] > 0 {
		for to := Square(0); to < NumSq; to++ {
			if s.board[to].Kind == NoPiece && len(refFlips(s, to, s.turn)) > 0 {
				moves = append(moves, Move{From: NoSquare, To: to})
			}
		}
	}
	rank := func(m Move) int {
		n := (int(m.From)+1)*NumSq*2 + int(m.To)*2
		if m.Promote {
			n++
		}
		return n
	}
	slices.SortFunc(moves, func(a, b Move) int { return cmp.Compare(rank(a), rank(b)) })
	return moves
}

// randomBoard fills about half of the board with any pieces of both sides.
func randomBoard(rng *rand.Rand) *State {
	s := &State{moveLimit: DefaultMoveLimit, turn: Color(rng.Intn(2)), ply: DefaultMoveLimit - 1 - rng.Intn(2)}
	s.stones = [2]int{rng.Intn(2), rng.Intn(2)}
	for q := range s.board {
		if rng.Intn(2) == 0 {
			s.board[q] = Piece{Kind(1 + rng.Intn(int(Stone))), Color(rng.Intn(2))}
		}
	}
	return s
}

func TestMoveGenerationMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	for i := range 5000 {
		s := randomBoard(rng)
		if got, want := s.Legal(), refLegal(s); !slices.Equal(got, want) {
			t.Fatalf("board %d: Legal() = %v, want %v", i, got, want)
		}
		var buf [NumSq]Square
		for q := range Square(NumSq) {
			for _, c := range []Color{Black, White} {
				if got, want := s.flips(q, c, buf[:0]), refFlips(s, q, c); !slices.Equal(got, want) {
					t.Fatalf("board %d: flips(%d, %v) = %v, want %v", i, q, c, got, want)
				}
			}
			if got, want := s.canDrop(q), s.board[q].Kind == NoPiece && len(refFlips(s, q, s.turn)) > 0; got != want {
				t.Fatalf("board %d: canDrop(%d) = %v", i, q, got)
			}
		}
		for _, c := range []Color{Black, White} {
			other := *s
			other.turn = c
			n := 0
			for from := range Square(NumSq) {
				if other.movable(from) {
					n += len(refTargets(&other, from))
				}
			}
			if got := s.Mobility(c); got != n {
				t.Fatalf("board %d: Mobility(%v) = %d, want %d", i, c, got, n)
			}
		}
		for _, m := range s.Legal() {
			after := *s
			if !m.IsDrop() {
				after.board[m.From] = Piece{}
			}
			if got, want := s.FlipCount(m), len(refFlips(&after, m.To, s.turn)); got != want {
				t.Fatalf("board %d: FlipCount(%+v) = %d, want %d", i, m, got, want)
			}
		}
	}
}
