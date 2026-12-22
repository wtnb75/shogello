package engine

import (
	"fmt"
	"strconv"
	"strings"
)

// Position writes the position as one line, in a form close to the SFEN of
// shogi: the board, the side to move, the stones in hand of black and white,
// the number of moves played and the move limit. See docs/position.md. The
// history is not part of it.
func (s *State) Position() string {
	var b strings.Builder
	for y := range Size {
		if y > 0 {
			b.WriteByte('/')
		}
		empty := 0
		for x := range Size {
			p := s.board[sq(x, y)]
			if p.Kind == NoPiece {
				empty++
				continue
			}
			if empty > 0 {
				b.WriteString(strconv.Itoa(empty))
				empty = 0
			}
			b.WriteByte(letter(p))
		}
		if empty > 0 {
			b.WriteString(strconv.Itoa(empty))
		}
	}
	turn := "b"
	if s.turn == White {
		turn = "w"
	}
	fmt.Fprintf(&b, " %s %d %d %d %d", turn, s.stones[Black], s.stones[White], s.ply, s.moveLimit)
	return b.String()
}

// WithMoveLimit returns a copy of the state with another move limit, which
// must be above the number of moves played. A solver given the copy only finds
// wins that are reached within that limit.
func (s *State) WithMoveLimit(limit int) *State {
	c := s.Clone()
	c.moveLimit = limit
	return c
}

// ParsePosition reads a line written by Position and returns a state without
// history. It checks only the form of the line: nine ranks of nine squares,
// known pieces, one king for each side, no negative number and fewer moves
// played than the move limit. It does not check that a game can reach the
// position. If the side to move has no legal move, the game is over.
func ParsePosition(text string) (*State, error) {
	fields := strings.Split(text, " ")
	if len(fields) != 6 {
		return nil, fmt.Errorf("position: want 6 fields separated by spaces, got %d", len(fields))
	}
	s := &State{}
	if err := s.parseBoard(fields[0]); err != nil {
		return nil, fmt.Errorf("position: %w", err)
	}
	switch fields[1] {
	case "b":
		s.turn = Black
	case "w":
		s.turn = White
	default:
		return nil, fmt.Errorf("position: the side to move must be b or w, not %q", fields[1])
	}
	for _, n := range []struct {
		name  string
		text  string
		value *int
	}{
		{"stones of black", fields[2], &s.stones[Black]},
		{"stones of white", fields[3], &s.stones[White]},
		{"moves played", fields[4], &s.ply},
		{"move limit", fields[5], &s.moveLimit},
	} {
		v, err := strconv.Atoi(n.text)
		if err != nil || v < 0 {
			return nil, fmt.Errorf("position: the %s must be a number of 0 or more, not %q", n.name, n.text)
		}
		*n.value = v
	}
	if s.ply >= s.moveLimit {
		return nil, fmt.Errorf("position: the moves played (%d) must be fewer than the move limit (%d)", s.ply, s.moveLimit)
	}
	if !s.hasLegalMove() {
		s.result, s.reason = BlackWin, NoMoves
		if s.turn == Black {
			s.result = WhiteWin
		}
	}
	return s, nil
}

func (s *State) parseBoard(text string) error {
	ranks := strings.Split(text, "/")
	if len(ranks) != Size {
		return fmt.Errorf("want %d ranks separated by /, got %d", Size, len(ranks))
	}
	var kings [2]int
	for y, rank := range ranks {
		x := 0
		for _, r := range rank {
			if r >= '1' && r <= '9' {
				x += int(r - '0')
				continue
			}
			owner := Black
			letter := r
			if r >= 'a' && r <= 'z' {
				owner, letter = White, r-('a'-'A')
			}
			// Index 0 is the "." of an empty square, which is written as a number.
			k := strings.IndexRune(keyLetters, letter)
			if k <= 0 {
				return fmt.Errorf("rank %d: unknown piece %q", y+1, r)
			}
			if x < Size {
				s.board[sq(x, y)] = Piece{Kind(k), owner}
				if Kind(k) == King {
					kings[owner]++
				}
			}
			x++
		}
		if x != Size {
			return fmt.Errorf("rank %d has %d squares, want %d", y+1, x, Size)
		}
	}
	for _, c := range []Color{Black, White} {
		if kings[c] != 1 {
			return fmt.Errorf("%s must have one king, not %d", c, kings[c])
		}
	}
	return nil
}
