package engine

// Mobility returns the number of squares that the pieces of c on the board can
// move to, counted per piece: drops are not counted, and a move with and without
// promotion counts once. It is for either player, whoever is to move, and is
// much cheaper than Legal. It returns 0 once the game has ended.
func (s *State) Mobility(c Color) int {
	if s.result != Ongoing {
		return 0
	}
	n := 0
	for from := range Square(NumSq) {
		if s.movableBy(from, c) {
			n += s.targetSet(from).len()
		}
	}
	return n
}
