package engine

import "strconv"

// keyLetters are the letters of the kinds in a position key, indexed by Kind.
// Black pieces are written as is and white pieces in lower case.
const keyLetters = ".KRBGSNLPDHAMCTO"

// letter is how p is written in a key and in a position.
func letter(p Piece) byte {
	c := keyLetters[p.Kind]
	if p.Kind != NoPiece && p.Owner == White {
		c += 'a' - 'A'
	}
	return c
}

// Key returns a string that identifies the position: the board (81 squares, "."
// for an empty one), the side to move, and the stones in hand of black and white.
// Positions reached by different move orders have the same key.
//
// The number of moves played and the move limit are not part of the key, although
// they can decide a game that is close to the limit. Anything looked up by key,
// such as an opening book, is meant for the opening only (about 20 moves).
func (s *State) Key() string {
	b := make([]byte, 0, NumSq+12)
	for _, p := range s.board {
		b = append(b, letter(p))
	}
	turn := byte('b')
	if s.turn == White {
		turn = 'w'
	}
	b = append(b, ' ', turn, ' ')
	b = strconv.AppendInt(b, int64(s.stones[Black]), 10)
	b = append(b, ' ')
	b = strconv.AppendInt(b, int64(s.stones[White]), 10)
	return string(b)
}
