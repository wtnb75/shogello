// Package opening makes, writes and reads sets of openings: short sequences of
// moves from the initial position that games between two agents start from.
//
// The openings are for games with the default stones and move limit.
package opening

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"slices"
	"strings"

	"shogello/book"
	"shogello/engine"
)

// Defaults of Config, and the size of a set that a command makes by default.
const (
	DefaultPlies = 8
	DefaultCount = 50
)

// maxMisses is how many attempts in a row may fail to give a new opening before
// Generate gives up.
const maxMisses = 1000

// Config says how Generate makes openings.
type Config struct {
	// Book, if set, is where the moves come from, each with a weight of its
	// number of games. Without it every legal move is equally likely.
	Book *book.Book
	// Plies is the number of moves of each opening, both players counted
	// (0 for DefaultPlies).
	Plies int
	// Count is the number of openings wanted.
	Count int
	// Seed makes the result reproducible.
	Seed int64
}

// Generate returns up to cfg.Count openings of exactly cfg.Plies moves, no two
// leading to the same position (engine.State.Key). None of them ends the game or
// lets the side to move win at once. A line that leaves the book early is thrown
// away, never filled up with other moves.
//
// It returns fewer openings than asked for when it finds nothing new for a long
// time, and an error when it finds none.
func Generate(cfg Config) ([][]engine.Move, error) {
	if cfg.Plies == 0 {
		cfg.Plies = DefaultPlies
	}
	if cfg.Plies < 0 || cfg.Count <= 0 {
		return nil, fmt.Errorf("opening: plies (%d) and count (%d) must be positive", cfg.Plies, cfg.Count)
	}
	rng := rand.New(rand.NewSource(cfg.Seed))
	seen := map[string]bool{}
	var out [][]engine.Move
	// With a book, the positions from which no new opening can be completed (dead
	// ends, and the ends of the openings already listed) are remembered and not
	// tried again, so that a rarely played line is found too.
	var dead map[node]bool
	if cfg.Book != nil {
		dead = map[node]bool{}
	}
	for misses := 0; len(out) < cfg.Count && misses < maxMisses; {
		known := len(dead)
		moves, s := walk(cfg, rng, dead)
		if s == nil || seen[s.Key()] {
			// Finding a new dead end is progress: there are finitely many.
			if len(dead) == known {
				misses++
			}
			continue
		}
		misses = 0
		seen[s.Key()] = true
		out = append(out, moves)
		if dead != nil {
			dead[node{s.Ply(), s.Key()}] = true
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("opening: no openings of %d moves found (too many moves, or a book that is too shallow)", cfg.Plies)
	}
	return out, nil
}

// node is a position at a number of moves from the start of a line.
type node struct {
	ply int
	key string
}

// walk plays one random line of cfg.Plies moves. The state is nil if the line
// does not make an opening; its last position is then added to dead, if that is
// not nil.
func walk(cfg Config, rng *rand.Rand, dead map[node]bool) ([]engine.Move, *engine.State) {
	s := newGame()
	var moves []engine.Move
	fail := func() ([]engine.Move, *engine.State) {
		if dead != nil {
			dead[node{s.Ply(), s.Key()}] = true
		}
		return nil, nil
	}
	for len(moves) < cfg.Plies {
		if s.Result() != engine.Ongoing {
			return fail()
		}
		m, ok := pick(cfg.Book, s, rng, dead)
		if !ok || s.Apply(m) != nil {
			return fail()
		}
		moves = append(moves, m)
	}
	if s.Result() != engine.Ongoing || len(s.WinningMoves()) > 0 {
		return fail()
	}
	return moves, s
}

// pick chooses the next move of a line, leaving out the book moves that lead to
// a dead position. It reports false if the book has no move left.
func pick(b *book.Book, s *engine.State, rng *rand.Rand, dead map[node]bool) (engine.Move, bool) {
	if b == nil {
		legal := s.Legal()
		return legal[rng.Intn(len(legal))], true
	}
	// Not book.Pick: that weighs by the record of a move, not by its games.
	candidates := slices.DeleteFunc(b.Candidates(s, 1), func(c book.Candidate) bool {
		if s.Apply(c.Move) != nil {
			return true
		}
		defer s.Undo()
		return dead[node{s.Ply(), s.Key()}]
	})
	total := 0.0
	for _, c := range candidates {
		total += float64(c.Stats.Games)
	}
	if total == 0 {
		return engine.Move{}, false
	}
	x := rng.Float64() * total
	for _, c := range candidates {
		if x -= float64(c.Stats.Games); x < 0 {
			return c.Move, true
		}
	}
	return candidates[len(candidates)-1].Move, true // rounding
}

func newGame() *engine.State {
	return engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
}

// Write writes one opening per line, its moves in kifu notation (docs/kifu.md)
// separated by spaces. It writes nothing if a move is not legal.
func Write(w io.Writer, openings [][]engine.Move) error {
	var sb strings.Builder
	for i, o := range openings {
		s := newGame()
		for j, m := range o {
			text, err := s.FormatMove(m)
			if err == nil {
				err = s.Apply(m)
			}
			if err != nil {
				return fmt.Errorf("opening %d, move %d: %w", i+1, j+1, err)
			}
			if j > 0 {
				sb.WriteByte(' ')
			}
			sb.WriteString(text)
		}
		sb.WriteByte('\n')
	}
	_, err := io.WriteString(w, sb.String())
	return err
}

// Read reads openings as written by Write; blank lines are skipped. Every move
// is replayed, and an error names the line of an illegal one. An opening that
// ends the game is an error too, and so is a file without openings.
func Read(r io.Reader) ([][]engine.Move, error) {
	var out [][]engine.Move
	sc := bufio.NewScanner(r)
	line := 0
	for sc.Scan() {
		line++
		texts := strings.Fields(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if len(texts) == 0 {
			continue
		}
		moves, err := parseLine(texts)
		if err != nil {
			return nil, fmt.Errorf("opening: line %d: %w", line, err)
		}
		out = append(out, moves)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("opening: line %d: %w", line+1, err)
	}
	if len(out) == 0 {
		return nil, errors.New("opening: no openings")
	}
	return out, nil
}

// parseLine replays the moves of one opening.
func parseLine(texts []string) ([]engine.Move, error) {
	s := newGame()
	moves := make([]engine.Move, 0, len(texts))
	for i, text := range texts {
		m, err := s.ParseMove(text)
		if err == nil {
			err = s.Apply(m)
		}
		if err != nil {
			return nil, fmt.Errorf("move %d %q: %w", i+1, text, err)
		}
		moves = append(moves, m)
	}
	if s.Result() != engine.Ongoing {
		return nil, errors.New("the opening ends the game")
	}
	return moves, nil
}
