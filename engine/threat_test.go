package engine

import (
	"math/rand"
	"slices"
	"testing"
)

// naiveWins reports whether applying the legal move m wins by taking a king.
func naiveWins(s *State, m Move) bool {
	win := BlackWin
	if s.turn == White {
		win = WhiteWin
	}
	if err := s.Apply(m); err != nil {
		panic(err)
	}
	won := s.EndReason() == KingLost && s.Result() == win
	s.Undo()
	return won
}

func naiveWinningMoves(s *State) []Move {
	var moves []Move
	for _, m := range s.Legal() {
		if naiveWins(s, m) {
			moves = append(moves, m)
		}
	}
	return moves
}

// naiveKingThreatened applies every move of c's opponent until one wins.
func naiveKingThreatened(s *State, c Color) bool {
	if s.result != Ongoing {
		return false
	}
	t := s.Clone()
	t.turn = c.Opp()
	return slices.ContainsFunc(t.Legal(), func(m Move) bool { return naiveWins(t, m) })
}

// threatCounts counts the winning moves seen by kind, so that the comparisons
// cannot pass without ever meeting a threat.
type threatCounts struct{ capture, moveFlip, dropFlip, threatened int }

func checkThreats(t *testing.T, s *State, n *threatCounts) {
	t.Helper()
	before := snapshot(s)
	got, want := s.WinningMoves(), naiveWinningMoves(s)
	if !slices.Equal(got, want) {
		t.Fatalf("ply %d: WinningMoves() = %v, want %v: board %v, stones %v, turn %v",
			s.ply, got, want, s.board, s.stones, s.turn)
	}
	for _, m := range got {
		switch {
		case m.IsDrop():
			n.dropFlip++
		case s.board[m.To].Kind == King:
			n.capture++
		default:
			n.moveFlip++
		}
	}
	for _, c := range []Color{Black, White} {
		got, want := s.KingThreatened(c), naiveKingThreatened(s, c)
		if got != want {
			t.Fatalf("ply %d: KingThreatened(%v) = %v, want %v: board %v, stones %v, turn %v",
				s.ply, c, got, want, s.board, s.stones, s.turn)
		}
		if got {
			n.threatened++
		}
	}
	if snapshot(s) != before {
		t.Fatalf("ply %d: the position changed", s.ply)
	}
}

func checkAllKinds(t *testing.T, n threatCounts) {
	t.Helper()
	if n.capture == 0 || n.moveFlip == 0 || n.dropFlip == 0 || n.threatened == 0 {
		t.Errorf("threats seen = %+v, want every kind", n)
	}
}

func TestThreatsMatchNaiveInRandomGames(t *testing.T) {
	var n threatCounts
	// Short move limits reach the last-move promotion rule often.
	limits := []int{1, 2, 25, 60, DefaultMoveLimit}
	for g := range 100 {
		rng := rand.New(rand.NewSource(int64(g + 1)))
		s := NewGame(DefaultStones, limits[g%len(limits)])
		for s.Result() == Ongoing {
			checkThreats(t, s, &n)
			moves := s.Legal()
			mustApply(t, s, moves[rng.Intn(len(moves))])
		}
		checkThreats(t, s, &n) // after the end there is no threat
	}
	checkAllKinds(t, n)
}

func TestThreatsMatchNaiveOnRandomBoards(t *testing.T) {
	var n threatCounts
	rng := rand.New(rand.NewSource(5))
	for range 20000 {
		s := &State{moveLimit: 1 + rng.Intn(3), turn: Color(rng.Intn(2))}
		s.stones = [2]int{rng.Intn(2), rng.Intn(2)}
		// Sparse to nearly full boards: long and short lines to the kings.
		density := 10 + rng.Intn(80)
		for q := range s.board {
			if rng.Intn(100) < density {
				// Any piece but a king: each side gets exactly one below.
				s.board[q] = Piece{Kind(int(Rook) + rng.Intn(int(Stone-Rook)+1)), Color(rng.Intn(2))}
			}
		}
		black := rng.Intn(NumSq)
		white := (black + 1 + rng.Intn(NumSq-1)) % NumSq
		s.board[black] = Piece{King, Black}
		s.board[white] = Piece{King, White}
		checkThreats(t, s, &n)
	}
	checkAllKinds(t, n)
}

func TestWinningMovesConstructed(t *testing.T) {
	// A black pawn closes the line behind the white king on (3,4).
	line := []pl{{8, 8, King, Black}, {3, 4, King, White}, {2, 4, Pawn, Black}}
	drop := Move{From: NoSquare, To: sq(4, 4)}
	promote := mv(4, 4, 4, 0)
	promote.Promote = true
	cases := []struct {
		name   string
		stones int
		pieces []pl
		want   []Move
	}{
		{"capture", 0, []pl{{8, 8, King, Black}, {4, 0, King, White}, {4, 4, Rook, Black}},
			[]Move{mv(4, 4, 4, 0), promote}},
		{"flip by a piece move", 0, append(slices.Clone(line), pl{4, 8, Rook, Black}),
			[]Move{mv(4, 8, 4, 4)}},
		{"flip by a stone drop", 1, line, []Move{drop}},
		{"no stone in hand", 0, line, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The answer for White's king is the same whoever is to move.
			for _, turn := range []Color{Black, White} {
				s := setup(turn, c.stones, c.pieces...)
				if got := s.KingThreatened(White); got != (c.want != nil) {
					t.Errorf("%v to move: KingThreatened(White) = %v, want %v", turn, got, c.want != nil)
				}
				if s.KingThreatened(Black) {
					t.Errorf("%v to move: KingThreatened(Black) = true", turn)
				}
			}
			s := setup(Black, c.stones, c.pieces...)
			if got := s.WinningMoves(); !slices.Equal(got, c.want) {
				t.Fatalf("WinningMoves() = %v, want %v", got, c.want)
			}
			if c.want == nil {
				if got := s.WinningMoves(); got != nil {
					t.Errorf("WinningMoves() = %#v, want nil", got)
				}
				return
			}
			mustApply(t, s, c.want[0])
			if got := s.WinningMoves(); got != nil {
				t.Errorf("after the end: WinningMoves() = %v, want nil", got)
			}
			if s.KingThreatened(Black) || s.KingThreatened(White) {
				t.Error("after the end: KingThreatened() = true")
			}
		})
	}
}

type namedState struct {
	name string
	s    *State
}

// threatPositions are the positions of the benchmarks. Neither has a winning
// move, which is the worst case: every move has to be examined.
func threatPositions() []namedState {
	return []namedState{
		{"initial", NewGame(DefaultStones, DefaultMoveLimit)},
		{"midgame", randomPosition(1, 40)},
	}
}

func BenchmarkWinningMoves(b *testing.B) {
	for _, p := range threatPositions() {
		for _, c := range []struct {
			name string
			f    func(*State) []Move
		}{{"fast", (*State).WinningMoves}, {"naive", naiveWinningMoves}} {
			b.Run(p.name+"/"+c.name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					c.f(p.s)
				}
			})
		}
	}
}

func BenchmarkKingThreatened(b *testing.B) {
	for _, p := range threatPositions() {
		for _, c := range []struct {
			name string
			f    func(*State, Color) bool
		}{{"fast", (*State).KingThreatened}, {"naive", naiveKingThreatened}} {
			b.Run(p.name+"/"+c.name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					c.f(p.s, p.s.Turn().Opp())
				}
			})
		}
	}
}
