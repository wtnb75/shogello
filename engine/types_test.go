package engine

import "testing"

func TestInitialPosition(t *testing.T) {
	s := NewGame(10, 100)

	for x := 0; x < 9; x++ {
		if got := s.At(sq(x, 6)); got != (Piece{Pawn, Black}) {
			t.Errorf("black pawn at (%d,6) = %+v", x, got)
		}
		if got := s.At(sq(x, 2)); got != (Piece{Pawn, White}) {
			t.Errorf("white pawn at (%d,2) = %+v", x, got)
		}
	}

	cases := []struct {
		x, y int
		want Piece
	}{
		{7, 7, Piece{Rook, Black}},
		{1, 7, Piece{Bishop, Black}},
		{1, 1, Piece{Rook, White}},
		{7, 1, Piece{Bishop, White}},
		{4, 8, Piece{King, Black}},
		{4, 0, Piece{King, White}},
		{3, 8, Piece{Gold, Black}},
		{5, 8, Piece{Gold, Black}},
		{2, 8, Piece{Silver, Black}},
		{6, 8, Piece{Silver, Black}},
		{1, 8, Piece{Knight, Black}},
		{7, 8, Piece{Knight, Black}},
		{0, 8, Piece{Lance, Black}},
		{8, 8, Piece{Lance, Black}},
		{3, 0, Piece{Gold, White}},
		{0, 0, Piece{Lance, White}},
		{4, 4, Piece{}},
	}
	for _, c := range cases {
		if got := s.At(sq(c.x, c.y)); got != c.want {
			t.Errorf("At(%d,%d) = %+v, want %+v", c.x, c.y, got, c.want)
		}
	}

	if s.Stones(Black) != 10 || s.Stones(White) != 10 {
		t.Errorf("stones = %d/%d, want 10/10", s.Stones(Black), s.Stones(White))
	}
	if s.Turn() != Black {
		t.Errorf("Turn = %v, want Black", s.Turn())
	}
	if s.Ply() != 0 {
		t.Errorf("Ply = %d, want 0", s.Ply())
	}
	if s.MoveLimit() != 100 {
		t.Errorf("MoveLimit = %d, want 100", s.MoveLimit())
	}
	if s.Result() != Ongoing {
		t.Errorf("Result = %v, want Ongoing", s.Result())
	}
}
