package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"

	"shogello/book"
	"shogello/engine"
	"shogello/kifu"
)

// options select the games and moves of the book.
type options struct {
	depth, minCount int
	minScore        float64
	only            map[string]bool // player names; nil selects every game
}

// played is a move in a position.
type played struct{ key, move string }

// stats counts the moves of the records added to it.
type stats struct {
	opt   options
	moves map[played]*book.Move

	used, unreadable, undecided, excluded int // records
}

func newStats(opt options) *stats {
	return &stats{opt: opt, moves: map[played]*book.Move{}}
}

// addFile counts the record of a file, or leaves it out: a game that the board
// does not decide (ended by an illegal move, a timeout or a disconnection, for
// example) says nothing about the strength of its moves. It returns an error,
// and counts nothing but the failure, if the record cannot be read.
func (st *stats) addFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		st.unreadable++
		return err
	}
	final, h, moves, err := kifu.Parse(string(data))
	if err != nil {
		st.unreadable++
		return err
	}
	res := final.Result()
	switch {
	case res == engine.Ongoing:
		st.undecided++
		return nil
	case st.opt.only != nil && (!st.opt.only[h.Black] || !st.opt.only[h.White]):
		st.excluded++
		return nil
	}

	s := engine.NewGame(h.Stones, h.MoveLimit)
	// A position can come back in a game; the game still counts once for a move.
	seen := map[played]bool{}
	for _, m := range moves[:min(len(moves), st.opt.depth)] {
		text, err := s.FormatMove(m)
		if err != nil {
			return fmt.Errorf("replaying a parsed record: %w", err)
		}
		p, mover := played{s.Key(), text}, s.Turn()
		if err := s.Apply(m); err != nil {
			return fmt.Errorf("replaying a parsed record: %w", err)
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		st.count(p, res, mover)
	}
	st.used++
	return nil
}

// count adds a game that ended with res to a move of mover.
func (st *stats) count(p played, res engine.Result, mover engine.Color) {
	m := st.moves[p]
	if m == nil {
		m = &book.Move{Move: p.move}
		st.moves[p] = m
	}
	m.Games++
	switch {
	case res == engine.Draw:
		m.Draws++
	case (res == engine.BlackWin) == (mover == engine.Black):
		m.Wins++
	default:
		m.Losses++
	}
}

// book returns the book of the moves that are good enough, and their number.
// The moves of a position are in the order of their games, the most played first.
func (st *stats) book() (*book.Book, int) {
	b := &book.Book{Positions: map[string][]book.Move{}}
	n := 0
	for p, m := range st.moves {
		score := (float64(m.Wins) + 0.5*float64(m.Draws)) / float64(m.Games)
		if m.Games < st.opt.minCount || score < st.opt.minScore {
			continue
		}
		b.Positions[p.key] = append(b.Positions[p.key], *m)
		n++
	}
	for _, moves := range b.Positions {
		slices.SortFunc(moves, func(x, y book.Move) int {
			return cmp.Or(cmp.Compare(y.Games, x.Games), cmp.Compare(x.Move, y.Move))
		})
	}
	return b, n
}
