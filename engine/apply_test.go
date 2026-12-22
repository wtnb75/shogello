package engine

import (
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"
)

type snap struct {
	board     [NumSq]Piece
	stones    [2]int
	turn      Color
	ply       int
	result    Result
	moveLimit int
}

func snapshot(s *State) snap {
	return snap{s.board, s.stones, s.turn, s.ply, s.result, s.moveLimit}
}

func mustApply(t *testing.T, s *State, m Move) {
	t.Helper()
	if err := s.Apply(m); err != nil {
		t.Fatalf("Apply(%+v): %v", m, err)
	}
}

func mv(fx, fy, tx, ty int) Move { return Move{From: sq(fx, fy), To: sq(tx, ty)} }

// kings returns the two kings placed far from the action.
func kings() []pl {
	return []pl{{0, 8, King, Black}, {8, 0, King, White}}
}

func TestCaptureGivesStone(t *testing.T) {
	s := setup(Black, 3, append(kings(), pl{4, 4, Pawn, Black}, pl{4, 3, Gold, White})...)
	mustApply(t, s, mv(4, 4, 4, 3))
	if s.Stones(Black) != 4 {
		t.Errorf("black stones = %d, want 4 (a captured gold is one stone)", s.Stones(Black))
	}
	if got := s.At(sq(4, 3)); got != (Piece{Pawn, Black}) {
		t.Errorf("target square = %+v", got)
	}
	if s.Stones(White) != 3 {
		t.Errorf("white stones changed: %d", s.Stones(White))
	}
	if s.Turn() != White || s.Ply() != 1 {
		t.Errorf("turn=%v ply=%d", s.Turn(), s.Ply())
	}
}

func TestPromotionChangesKind(t *testing.T) {
	s := setup(Black, 0, append(kings(), pl{4, 3, Pawn, Black})...)
	mustApply(t, s, Move{From: sq(4, 3), To: sq(4, 2), Promote: true})
	if got := s.At(sq(4, 2)); got != (Piece{Tokin, Black}) {
		t.Errorf("promoted piece = %+v, want black tokin", got)
	}
}

func TestFlipKeepsKindAndPromotionNoChain(t *testing.T) {
	s := setup(Black, 0, append(kings(),
		pl{0, 6, Rook, Black},
		pl{1, 4, Dragon, White}, pl{2, 4, Tokin, White}, pl{3, 4, Gold, Black},
		pl{1, 5, Pawn, White}, pl{1, 6, Gold, Black},
	)...)
	mustApply(t, s, mv(0, 6, 0, 4))
	if got := s.At(sq(1, 4)); got != (Piece{Dragon, Black}) {
		t.Errorf("(1,4) = %+v, want black dragon (kind kept)", got)
	}
	if got := s.At(sq(2, 4)); got != (Piece{Tokin, Black}) {
		t.Errorf("(2,4) = %+v, want black tokin (promotion kept)", got)
	}
	if got := s.At(sq(1, 5)); got != (Piece{Pawn, White}) {
		t.Errorf("(1,5) = %+v, a flipped piece must not start a chain", got)
	}
}

func TestStoneDropFlips(t *testing.T) {
	s := setup(Black, 2, append(kings(), pl{0, 4, Gold, Black}, pl{1, 4, Pawn, White})...)
	mustApply(t, s, Move{From: NoSquare, To: sq(2, 4)})
	if got := s.At(sq(2, 4)); got != (Piece{Stone, Black}) {
		t.Errorf("dropped = %+v", got)
	}
	if got := s.At(sq(1, 4)); got != (Piece{Pawn, Black}) {
		t.Errorf("flipped = %+v", got)
	}
	if s.Stones(Black) != 1 {
		t.Errorf("black stones = %d, want 1", s.Stones(Black))
	}
}

func TestKingFlippedWins(t *testing.T) {
	s := setup(Black, 0, pl{4, 8, King, Black}, pl{1, 4, King, White}, pl{0, 6, Rook, Black}, pl{2, 4, Gold, Black})
	mustApply(t, s, mv(0, 6, 0, 4))
	if s.Result() != BlackWin {
		t.Errorf("result = %v, want black win (king flipped)", s.Result())
	}
	if s.Legal() != nil {
		t.Error("Legal() must be empty after the game ended")
	}
}

func TestKingCapturedWins(t *testing.T) {
	s := setup(White, 0, pl{4, 8, King, Black}, pl{0, 0, King, White}, pl{4, 5, Rook, White})
	mustApply(t, s, mv(4, 5, 4, 8))
	if s.Result() != WhiteWin {
		t.Errorf("result = %v, want white win (black king captured)", s.Result())
	}
}

func TestKingWinStillOffersPromotionChoice(t *testing.T) {
	// Ludii decides king loss only after the promotion choice (its "Next" player is
	// still the mover during the choice), so the choice is offered and both end the game.
	cases := []struct {
		name   string
		pieces []pl
	}{
		{"king captured", []pl{{4, 3, Silver, Black}, {4, 2, King, White}, {4, 8, King, Black}}},
		{"king flipped", []pl{{4, 3, Silver, Black}, {3, 2, King, White}, {2, 2, Gold, Black}, {4, 8, King, Black}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := setup(Black, 0, c.pieces...)
			want := []Move{mv(4, 3, 4, 2), {From: sq(4, 3), To: sq(4, 2), Promote: true}}
			var got []Move
			for _, m := range s.Legal() {
				if m.From == sq(4, 3) && m.To == sq(4, 2) {
					got = append(got, m)
				}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("moves = %+v, want plain and promoting", got)
			}
			for _, m := range want {
				c := s.Clone()
				mustApply(t, c, m)
				if c.Result() != BlackWin {
					t.Errorf("%+v: result = %v, want black win", m, c.Result())
				}
			}
		})
	}
}

func TestLastMoveOffersNoPromotionChoice(t *testing.T) {
	// The move that reaches the move limit ends the game at once (as in Ludii),
	// so no optional promotion is offered; forced promotion still applies.
	s := setup(Black, 0, append(kings(), pl{4, 3, Silver, Black}, pl{5, 3, Pawn, Black}, pl{5, 1, Pawn, Black})...)
	s.moveLimit = 1
	for _, m := range s.Legal() {
		if m.Promote && m.From == sq(4, 3) {
			t.Errorf("optional promotion offered on the last move: %+v", m)
		}
	}
	var forced bool
	for _, m := range s.Legal() {
		if m.From == sq(5, 1) && m.To == sq(5, 0) {
			forced = m.Promote
		}
	}
	if !forced {
		t.Error("forced promotion must still be applied on the last move")
	}
	// One move earlier the choice exists.
	s.moveLimit = 2
	var both int
	for _, m := range s.Legal() {
		if m.From == sq(4, 3) && m.To == sq(4, 2) {
			both++
		}
	}
	if both != 2 {
		t.Errorf("promotion variants before the last move = %d, want 2", both)
	}
}

func TestMoveLimit(t *testing.T) {
	cases := []struct {
		name   string
		extra  []pl
		stones int
		want   Result
	}{
		{"more pieces wins", []pl{{4, 6, Pawn, Black}, {4, 2, Pawn, White}, {5, 6, Pawn, Black}}, 0, BlackWin},
		{"equal is a draw", []pl{{4, 6, Pawn, Black}, {4, 2, Pawn, White}}, 0, Draw},
		{"stones in hand do not count", []pl{{4, 6, Pawn, Black}, {4, 2, Pawn, White}, {5, 2, Pawn, White}}, 5, WhiteWin},
		{"stones on board count", []pl{{4, 6, Pawn, Black}, {4, 2, Pawn, White}, {5, 6, Stone, Black}}, 0, BlackWin},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := setup(Black, c.stones, append(kings(), c.extra...)...)
			s.moveLimit = 1
			mustApply(t, s, mv(4, 6, 4, 5))
			if s.Result() != c.want {
				t.Errorf("result = %v, want %v", s.Result(), c.want)
			}
		})
	}
}

func TestKingBeatsMoveLimit(t *testing.T) {
	s := setup(Black, 0,
		pl{4, 8, King, Black}, pl{4, 4, Rook, Black},
		pl{4, 0, King, White}, pl{0, 2, Pawn, White}, pl{1, 2, Pawn, White}, pl{2, 2, Pawn, White})
	s.moveLimit = 1
	mustApply(t, s, mv(4, 4, 4, 0))
	if s.Result() != BlackWin {
		t.Errorf("result = %v, want black win by king capture even at the move limit", s.Result())
	}
}

// The last move of the fixture reaches the move limit, takes the black king and
// could optionally promote. Ludii counts the pieces here (tools/ludii/README.md);
// the engine lets the king loss win.
func TestKingBeatsMoveLimitOnOptionalPromotionMove(t *testing.T) {
	data, err := os.ReadFile("testdata/limit_king_capture.txt")
	if err != nil {
		t.Fatal(err)
	}
	s := NewGame(DefaultStones, DefaultMoveLimit)
	for i, line := range strings.Fields(string(data)) {
		m, err := s.ParseMove(line)
		if err != nil {
			t.Fatalf("move %d: %v", i+1, err)
		}
		mustApply(t, s, m)
	}
	if s.Ply() != DefaultMoveLimit || s.Result() != WhiteWin || s.EndReason() != KingLost {
		t.Errorf("ply %d, result %v, reason %v; want ply %d, white win by king loss",
			s.Ply(), s.Result(), s.EndReason(), DefaultMoveLimit)
	}
	var n [2]int
	for q := Square(0); q < NumSq; q++ {
		if p := s.At(q); p.Kind != NoPiece {
			n[p.Owner]++
		}
	}
	if n[Black] <= n[White] {
		t.Errorf("pieces black %d, white %d: counting them must not give white the win", n[Black], n[White])
	}
}

func TestNoMovesLoses(t *testing.T) {
	// White's king is boxed in by its own stones and White has no stones in hand.
	s := setup(Black, 0, pl{8, 8, King, Black},
		pl{0, 0, King, White}, pl{1, 0, Stone, White}, pl{0, 1, Stone, White}, pl{1, 1, Stone, White})
	mustApply(t, s, mv(8, 8, 7, 8))
	if s.Result() != BlackWin {
		t.Errorf("result = %v, want black win (white has no moves)", s.Result())
	}
}

func TestApplyIllegal(t *testing.T) {
	s := NewGame(10, 100)
	before := snapshot(s)
	for _, m := range []Move{mv(4, 4, 4, 3), mv(4, 6, 4, 4), {From: sq(4, 6), To: sq(4, 5), Promote: true}, {From: NoSquare, To: sq(4, 4)}} {
		if err := s.Apply(m); err == nil {
			t.Errorf("Apply(%+v) = nil, want error", m)
		}
	}
	if snapshot(s) != before {
		t.Error("state changed after illegal moves")
	}
}

func TestApplyAfterGameEnd(t *testing.T) {
	s := setup(Black, 0, pl{4, 8, King, Black}, pl{1, 4, King, White}, pl{0, 6, Rook, Black}, pl{2, 4, Gold, Black})
	mustApply(t, s, mv(0, 6, 0, 4))
	if err := s.Apply(mv(4, 8, 4, 7)); err == nil {
		t.Error("Apply after game end must fail")
	}
}

func TestUndoEveryMove(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for g := 0; g < 100; g++ {
		s := NewGame(10, 100)
		for s.Result() == Ongoing {
			moves := s.Legal()
			m := moves[rng.Intn(len(moves))]
			before := snapshot(s)
			mustApply(t, s, m)
			after := snapshot(s)
			s.Undo()
			if snapshot(s) != before {
				t.Fatalf("game %d ply %d: Undo did not restore the position after %+v", g, before.ply, m)
			}
			mustApply(t, s, m)
			if snapshot(s) != after {
				t.Fatalf("game %d: replay after Undo differs", g)
			}
		}
	}
}

func TestUndoRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	s := NewGame(10, 100)
	start := snapshot(s)
	n := 0
	for ; n < 50 && s.Result() == Ongoing; n++ {
		moves := s.Legal()
		mustApply(t, s, moves[rng.Intn(len(moves))])
	}
	for i := 0; i < n; i++ {
		s.Undo()
	}
	if snapshot(s) != start {
		t.Error("undoing all moves did not restore the initial position")
	}
}

func TestCloneIsIndependent(t *testing.T) {
	s := NewGame(10, 100)
	c := s.Clone()
	mustApply(t, c, c.Legal()[0])
	if s.Ply() != 0 || snapshot(s) == snapshot(c) {
		t.Error("Clone shares state with the original")
	}
	c.Undo()
	if snapshot(c) != snapshot(s) {
		t.Error("Undo on a clone must work")
	}
}

func TestEndReason(t *testing.T) {
	s := NewGame(10, 100)
	if s.EndReason() != NotEnded {
		t.Errorf("new game reason = %v", s.EndReason())
	}

	s = setup(Black, 0, pl{4, 8, King, Black}, pl{1, 4, King, White}, pl{0, 6, Rook, Black}, pl{2, 4, Gold, Black})
	mustApply(t, s, mv(0, 6, 0, 4))
	if s.EndReason() != KingLost {
		t.Errorf("king flipped: reason = %v, want KingLost", s.EndReason())
	}

	s = setup(Black, 0, append(kings(), pl{4, 6, Pawn, Black})...)
	s.moveLimit = 1
	mustApply(t, s, mv(4, 6, 4, 5))
	if s.EndReason() != MoveLimitReached {
		t.Errorf("move limit: reason = %v, want MoveLimitReached", s.EndReason())
	}

	s = setup(Black, 0, pl{8, 8, King, Black},
		pl{0, 0, King, White}, pl{1, 0, Stone, White}, pl{0, 1, Stone, White}, pl{1, 1, Stone, White})
	mustApply(t, s, mv(8, 8, 7, 8))
	if s.EndReason() != NoMoves {
		t.Errorf("no moves: reason = %v, want NoMoves", s.EndReason())
	}
	s.Undo()
	if s.EndReason() != NotEnded {
		t.Errorf("after Undo reason = %v, want NotEnded", s.EndReason())
	}
}
