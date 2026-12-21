// Package book is an opening book for Shogello: the moves known for a position,
// with their results, looked up by the key of the position (engine.State.Key).
//
// A book is meant for the opening only (about 20 moves): the key leaves out the
// number of moves played, which decides games that are close to the move limit.
package book

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"

	"shogello/engine"
)

// DefaultMinGames is the number of games below which a move is not worth playing.
const DefaultMinGames = 5

// Move is one move of a position in the book. Wins and Losses are those of the
// side that plays the move.
type Move struct {
	Move   string   `json:"move"`  // kifu notation (docs/kifu.md)
	Games  int      `json:"games"` // Wins + Losses + Draws
	Wins   int      `json:"wins"`
	Losses int      `json:"losses"`
	Draws  int      `json:"draws"`
	Eval   *float64 `json:"eval,omitempty"` // optional evaluation, not used to select
}

// Book maps position keys to their moves. It is safe for concurrent use as long
// as nobody changes it.
type Book struct {
	Positions map[string][]Move `json:"positions"`
}

// Read reads a book in JSON. It rejects data without positions, negative counts,
// counts that do not add up and a move listed twice in a position. It does not
// check that the moves are legal; Candidates ignores those that are not.
func Read(r io.Reader) (*Book, error) {
	dec := json.NewDecoder(r)
	var b Book
	if err := dec.Decode(&b); err != nil {
		return nil, fmt.Errorf("book: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("book: data after the book")
	}
	if b.Positions == nil {
		return nil, errors.New("book: no positions")
	}
	if err := b.validate(); err != nil {
		return nil, err
	}
	return &b, nil
}

// validate checks the counts and that no position lists a move twice.
func (b *Book) validate() error {
	for key, moves := range b.Positions {
		seen := map[string]bool{}
		for _, m := range moves {
			switch {
			case m.Wins < 0 || m.Losses < 0 || m.Draws < 0 || m.Games != m.Wins+m.Losses+m.Draws:
				return fmt.Errorf("book: bad counts of %q in position %q", m.Move, key)
			case seen[m.Move]:
				return fmt.Errorf("book: %q is listed twice in position %q", m.Move, key)
			}
			seen[m.Move] = true
		}
	}
	return nil
}

// Write writes the book as indented JSON, positions in key order. It writes
// nothing and returns an error if Read would reject the result.
func (b *Book) Write(w io.Writer) error {
	data, err := b.encode()
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func (b *Book) encode() ([]byte, error) {
	if err := b.validate(); err != nil {
		return nil, err
	}
	out := *b
	if out.Positions == nil {
		out.Positions = map[string][]Move{}
	}
	data, err := json.MarshalIndent(&out, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("book: %w", err)
	}
	return append(data, '\n'), nil
}

// Load reads a book file (see Read).
func Load(path string) (*Book, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return Read(f)
}

// Save writes the book to a file, replacing it. The file is replaced only once
// the whole book has been written, so a failure leaves the old file as it was.
func (b *Book) Save(path string) (err error) {
	data, err := b.encode()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".book-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Candidate is a book move that can be played in a position.
type Candidate struct {
	Move  engine.Move
	Stats Move
	// LowerBound is the lower end of the 95% Wilson confidence interval of the
	// win rate, a draw counting as half a win.
	LowerBound float64
}

// Candidates returns the legal moves of the book for the position of s that have
// at least minGames games, the highest LowerBound first.
func (b *Book) Candidates(s *engine.State, minGames int) []Candidate {
	moves := b.Positions[s.Key()]
	if len(moves) == 0 {
		return nil
	}
	legal := s.Legal()
	var out []Candidate
	for _, bm := range moves {
		if bm.Games < minGames {
			continue
		}
		m, err := s.ParseMove(bm.Move)
		if err != nil || !slices.Contains(legal, m) {
			continue // the file is stale or broken
		}
		out = append(out, Candidate{Move: m, Stats: bm, LowerBound: lowerBound(bm)})
	}
	slices.SortFunc(out, func(x, y Candidate) int {
		return cmp.Or(
			cmp.Compare(y.LowerBound, x.LowerBound),
			cmp.Compare(y.Stats.Games, x.Stats.Games),
			cmp.Compare(x.Stats.Move, y.Stats.Move),
		)
	})
	return out
}

// Pick chooses one of the Candidates at random, each with a weight of its
// LowerBound: moves with a better record are preferred, and of two moves with the
// same win rate the one with more games. A move that never won or drew is not
// picked. It reports false if there is no move to pick. The same book and rng
// state give the same move.
func (b *Book) Pick(s *engine.State, minGames int, rng *rand.Rand) (engine.Move, bool) {
	candidates := b.Candidates(s, minGames)
	total := 0.0
	for _, c := range candidates {
		total += c.LowerBound
	}
	if total <= 0 {
		return engine.Move{}, false
	}
	x := rng.Float64() * total
	var picked engine.Move
	for _, c := range candidates {
		if c.LowerBound <= 0 {
			break // the rest have no weight either
		}
		picked = c.Move
		if x -= c.LowerBound; x < 0 {
			break
		}
	}
	return picked, true
}

// z95 is the two-sided 95% quantile of the normal distribution.
const z95 = 1.959963984540054

func lowerBound(m Move) float64 {
	points := float64(m.Wins) + 0.5*float64(m.Draws)
	if points <= 0 {
		return 0 // exactly, whatever the rounding of the formula would give
	}
	n := float64(m.Wins + m.Losses + m.Draws)
	p := points / n
	z2 := z95 * z95
	center := (p + z2/(2*n)) / (1 + z2/n)
	half := z95 / (1 + z2/n) * math.Sqrt(p*(1-p)/n+z2/(4*n*n))
	return max(0, center-half)
}
