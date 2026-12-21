package engine

import (
	"math/rand"
	"slices"
	"testing"
)

// checkCandidates verifies that Apply accepts exactly the moves of Legal(),
// trying every From / To / Promote combination, including out-of-range squares.
func checkCandidates(t *testing.T, s *State) {
	t.Helper()
	legal := s.Legal()
	before := snapshot(s)
	accepted := 0
	for from := -2; from <= NumSq; from++ {
		for to := -1; to <= NumSq; to++ {
			for _, promote := range []bool{false, true} {
				m := Move{From: Square(from), To: Square(to), Promote: promote}
				want := slices.Contains(legal, m)
				err := s.Apply(m)
				if (err == nil) != want {
					t.Fatalf("ply %d: Apply(%+v) error = %v, in Legal() = %v", before.ply, m, err, want)
				}
				if err == nil {
					accepted++
					s.Undo()
				}
			}
		}
	}
	if accepted != len(legal) {
		t.Fatalf("ply %d: accepted %d moves, Legal() has %d", before.ply, accepted, len(legal))
	}
	if snapshot(s) != before {
		t.Fatalf("ply %d: the position changed", before.ply)
	}
}

func TestApplyMatchesLegalInRandomGames(t *testing.T) {
	// Short move limits reach the last-move promotion rule often.
	for g, limit := range []int{1, 2, 25, 60, DefaultMoveLimit} {
		rng := rand.New(rand.NewSource(int64(g + 1)))
		s := NewGame(DefaultStones, limit)
		for s.Result() == Ongoing {
			checkCandidates(t, s)
			moves := s.Legal()
			mustApply(t, s, moves[rng.Intn(len(moves))])
		}
		checkCandidates(t, s) // after the end nothing is accepted
	}
}

func TestApplyMatchesLegalOnLastMove(t *testing.T) {
	s := setup(Black, 1, append(kings(), pl{4, 3, Silver, Black}, pl{5, 3, Pawn, Black}, pl{5, 1, Pawn, Black}, pl{6, 2, Knight, Black})...)
	for _, limit := range []int{1, 2} {
		s.moveLimit = limit
		checkCandidates(t, s)
	}
}

func checkHasLegalMove(t *testing.T, s *State) bool {
	t.Helper()
	got, want := s.hasLegalMove(), len(s.Legal()) != 0
	if got != want {
		t.Fatalf("hasLegalMove() = %v, len(Legal()) != 0 is %v: board %v, stones %v, turn %v",
			got, want, s.board, s.stones, s.turn)
	}
	return got
}

func TestHasLegalMoveConstructed(t *testing.T) {
	// White's king is boxed in by its own stones.
	boxed := []pl{{8, 8, King, Black}, {0, 0, King, White}, {1, 0, Stone, White}, {0, 1, Stone, White}, {1, 1, Stone, White}}
	// A white stone and a black pawn: dropping at (6,4) flips the pawn.
	flip := []pl{{4, 4, Stone, White}, {5, 4, Pawn, Black}}
	cases := []struct {
		name   string
		extra  []pl
		stones int
		want   bool
	}{
		{"boxed in without stones", nil, 0, false},
		{"boxed in with stones but no flip", nil, 1, false},
		{"boxed in with a flipping drop", flip, 1, true},
		{"flipping drop without stones", flip, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := setup(White, c.stones, append(slices.Clone(boxed), c.extra...)...)
			if got := checkHasLegalMove(t, s); got != c.want {
				t.Errorf("hasLegalMove() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestHasLegalMoveRandomBoards(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	var seen [2]int
	for i := 0; i < 20000; i++ {
		s := &State{moveLimit: DefaultMoveLimit, turn: Color(rng.Intn(2))}
		s.stones = [2]int{rng.Intn(2), rng.Intn(2)}
		// A crowded board of mostly stones makes positions without moves common.
		for q := range s.board {
			switch n := rng.Intn(100); {
			case n < 85:
				s.board[q] = Piece{Stone, Color(rng.Intn(2))}
			case n < 90:
				s.board[q] = Piece{Kind(1 + rng.Intn(int(Tokin))), Color(rng.Intn(2))}
			}
		}
		if checkHasLegalMove(t, s) {
			seen[1]++
		} else {
			seen[0]++
		}
	}
	if seen[0] == 0 || seen[1] == 0 {
		t.Errorf("positions without / with moves = %v, want both", seen)
	}
}

func TestApplyUndoAllocs(t *testing.T) {
	positions := map[string]*State{
		"initial": NewGame(DefaultStones, DefaultMoveLimit),
		"midgame": randomPosition(1, 40),
		"late":    randomPosition(2, 80),
		// A drop at (4,4) flips in all 8 directions.
		"many flips": setup(Black, 1, manyFlips()...),
		// Many white pieces that cannot move, so the no-moves check scans them all.
		"many blocked": setup(Black, 0, manyBlocked()...),
	}
	for name, s := range positions {
		for _, m := range s.Legal() {
			n := testing.AllocsPerRun(10, func() {
				if err := s.Apply(m); err != nil {
					t.Fatal(err)
				}
				s.Undo()
			})
			if n > 5 {
				t.Errorf("%s: Apply(%+v)+Undo allocates %v times, want <= 5", name, m, n)
				break
			}
		}
	}
}

func manyFlips() []pl {
	ps := []pl{{1, 8, King, Black}, {8, 1, King, White}}
	for _, d := range dirs8 {
		for i := 1; i <= 3; i++ {
			ps = append(ps, pl{4 + d[0]*i, 4 + d[1]*i, Gold, White})
		}
		ps = append(ps, pl{4 + d[0]*4, 4 + d[1]*4, Stone, Black})
	}
	return ps
}

// manyBlocked fills White's two top ranks with pawns behind stones, leaving
// only the last one free to move.
func manyBlocked() []pl {
	ps := []pl{{0, 8, King, Black}, {8, 0, King, White}}
	for x := 0; x < 8; x++ {
		ps = append(ps, pl{x, 0, Pawn, White}, pl{x, 1, Stone, White})
	}
	return append(ps, pl{7, 0, Stone, White}, pl{8, 1, Pawn, White})
}
