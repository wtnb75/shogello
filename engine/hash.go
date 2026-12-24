package engine

// zobristPiece and zobristWhite are fixed pseudo-random numbers for Hash.
var zobristPiece, zobristWhite = func() (t [NumSq][Stone + 1][2]uint64, white uint64) {
	var n uint64
	next := func() uint64 {
		n++
		return mix(n)
	}
	for q := range t {
		for k := King; k <= Stone; k++ {
			t[q][k] = [2]uint64{next(), next()}
		}
	}
	return t, next()
}()

// mix is the finalizer of splitmix64: close inputs give unrelated outputs.
func mix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	return x ^ x>>31
}

// Hash returns a 64-bit hash of what Key identifies: the board, the side to
// move and the stones in hand. Like Key, it does not cover the number of moves
// played. Different positions can have the same hash, which is very unlikely.
func (s *State) Hash() uint64 {
	// The stones are not looked up in a table, as a game can have any number.
	// The top bit keeps the inputs apart from those of the tables.
	h := mix(1<<63|uint64(s.stones[Black])<<1) ^ mix(1<<63|uint64(s.stones[White])<<1|1)
	if s.turn == White {
		h ^= zobristWhite
	}
	for q, p := range s.board {
		if p.Kind != NoPiece {
			h ^= zobristPiece[q][p.Kind][p.Owner]
		}
	}
	return h
}
