package engine

import "testing"

// FlipCount of a legal move is the number of pieces that change owner when the
// move is played, and it does not change the state.
func TestFlipCountMatchesApply(t *testing.T) {
	var flipping, drops int
	for seed := range int64(30) {
		for _, plies := range []int{0, 20, 40, 60} {
			s := randomPosition(seed, plies)
			for _, m := range s.Legal() {
				before := s.Position()
				got := s.FlipCount(m)
				if after := s.Position(); after != before {
					t.Fatalf("FlipCount(%+v) changed %q to %q", m, before, after)
				}
				old := s.board
				if err := s.Apply(m); err != nil {
					t.Fatal(err)
				}
				want := 0
				for q := Square(0); q < NumSq; q++ {
					p := s.At(q)
					if q != m.To && p.Kind != NoPiece && old[q].Kind != NoPiece && p.Owner != old[q].Owner {
						want++
					}
				}
				s.Undo()
				if got != want {
					t.Fatalf("%q: FlipCount(%+v) = %d, want %d", before, m, got, want)
				}
				if want > 0 {
					flipping++
				}
				if m.IsDrop() {
					drops++
				}
			}
		}
	}
	if flipping == 0 || drops == 0 {
		t.Errorf("flipping moves %d, drops %d: want both", flipping, drops)
	}
}
