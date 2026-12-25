package client

import (
	"sync"

	"shogello/engine"
)

// bound says how the value of an entry relates to the value of its position.
type bound uint8

const (
	exactValue bound = iota
	lowerBound       // the position is worth at least the value
	upperBound       // the position is worth at most the value
)

// entry is what a search has found out about a position. ply is part of what
// identifies it: a game can be decided by the number of moves played. So the
// distance from the root, on which the value of a proven result depends, is the
// same wherever an entry is found.
type entry struct {
	hash  uint64
	value int
	ply   int
	depth int // moves looked ahead; 0 in an unused entry
	move  engine.Move
	bound bound
}

// tableSize is the number of entries of a table, a power of two.
const tableSize = 1 << 16

// table is the transposition table of one search. A new entry replaces the one
// in its place.
type table [tableSize]entry

// tables keeps the tables of finished searches: allocating one for every move
// costs more than the search saves.
var tables = sync.Pool{New: func() any { return new(table) }}

// newTable returns an empty table.
func newTable() *table {
	t := tables.Get().(*table)
	clear(t[:])
	return t
}

// release gives the table of a finished search back.
func (s *alphaBeta) release() {
	if s.table != nil {
		tables.Put(s.table)
		s.table = nil
	}
}

func (t *table) slot(hash uint64, ply int) *entry {
	return &t[(hash+uint64(ply)*0x9e3779b97f4a7c15)%tableSize]
}

// lookup returns the entry of a position, if the table has one.
func (t *table) lookup(hash uint64, ply int) (entry, bool) {
	e := *t.slot(hash, ply)
	return e, e.depth > 0 && e.hash == hash && e.ply == ply
}

func (t *table) store(e entry) { *t.slot(e.hash, e.ply) = e }

// settles reports whether e gives the value of a search depth moves ahead in the
// window (alpha, beta). An entry of another depth does not: the value of a
// search does not depend on what the table holds (without LMR).
func (e entry) settles(depth, alpha, beta int) bool {
	return e.depth == depth && (e.bound == exactValue ||
		e.bound == lowerBound && e.value >= beta ||
		e.bound == upperBound && e.value <= alpha)
}
