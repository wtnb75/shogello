package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"shogello/engine"
	"shogello/kifu"
	"shogello/mate"
)

// problem is a mate problem, one line of the output. The position is held as the
// moves that lead to it from the initial position of Stones and MoveLimit, so
// that it is read with the checks of kifu.Parse.
type problem struct {
	Stones    int      `json:"stones"`
	MoveLimit int      `json:"move_limit"`
	Moves     []string `json:"moves"`
	Turn      string   `json:"turn"`
	// Plies is the length of Solution, both sides' moves.
	Plies    int      `json:"plies"`
	Solution []string `json:"solution"`
	Source   string   `json:"source"` // file name of the record
}

// generator collects the problems of the records added to it.
type generator struct {
	before, maxNodes int

	seen     map[string]bool // position keys of the problems
	problems []problem

	read, unreadable, searched, cutOff int
}

// generate writes the problems of the records of dir to out. It writes nothing
// if it finds none.
func (g *generator) generate(ctx context.Context, dir, out string, split bool, stdout, stderr io.Writer) error {
	// Not filepath.Glob, which finds nothing in a missing directory.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".kifu") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		h, moves, err := readRecord(path)
		if err != nil {
			g.unreadable++
			// A read error repeats the path, which would use up the length limit.
			var pe *os.PathError
			if errors.As(err, &pe) {
				err = pe.Err
			}
			printf(stderr, "warning: %s: skipped an unreadable record: %.200v\n", path, err)
			continue
		}
		g.read++
		if err := g.add(ctx, e.Name(), h, moves); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	printf(stdout, "records: %d read, %d unreadable; positions: %d searched, %d left out by the node limit\n",
		g.read, g.unreadable, g.searched, g.cutOff)

	if len(g.problems) == 0 {
		return errors.New("no problem found; nothing was written")
	}
	slices.SortStableFunc(g.problems, func(x, y problem) int { return cmp.Compare(x.Plies, y.Plies) })
	if !split {
		return writeProblems(out, g.problems, stdout)
	}
	ext := filepath.Ext(out)
	for rest := g.problems; len(rest) > 0; {
		n := 1
		for n < len(rest) && rest[n].Plies == rest[0].Plies {
			n++
		}
		path := fmt.Sprintf("%s-%d%s", strings.TrimSuffix(out, ext), rest[0].Plies, ext)
		if err := writeProblems(path, rest[:n], stdout); err != nil {
			return err
		}
		rest = rest[n:]
	}
	return nil
}

func readRecord(path string) (kifu.Header, []engine.Move, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return kifu.Header{}, nil, err
	}
	_, h, moves, err := kifu.Parse(string(data))
	return h, moves, err
}

// add searches the end of a game for problems. The end is that of the record,
// also when the board did not decide the game (a timeout, for example).
func (g *generator) add(ctx context.Context, source string, h kifu.Header, moves []engine.Move) error {
	s := engine.NewGame(h.Stones, h.MoveLimit)
	texts := make([]string, 0, len(moves))
	for i := 0; ; i++ {
		if i >= len(moves)-g.before && s.Result() == engine.Ongoing && !g.seen[s.Key()] {
			g.searched++
			line, verdict := g.solve(ctx, h, moves[:i], s)
			switch verdict {
			case mate.Unknown:
				g.cutOff++
			case mate.Mate:
				if err := g.adopt(ctx, source, h, texts, s, line); err != nil {
					return err
				}
			}
		}
		if i == len(moves) {
			return nil
		}
		text, err := s.FormatMove(moves[i])
		if err != nil {
			return fmt.Errorf("replaying a parsed record: %w", err)
		}
		if err := s.Apply(moves[i]); err != nil {
			return fmt.Errorf("replaying a parsed record: %w", err)
		}
		texts = append(texts, text)
	}
}

// solve returns the solution of the position s, reached by moves, if it is a
// problem: Mate if only one first move mates, NoMate if none or several do, and
// Unknown if the node limit left that open. The solution is the shortest mate
// that the searches within the limit find.
func (g *generator) solve(ctx context.Context, h kifu.Header, moves []engine.Move, s *engine.State) ([]engine.Move, mate.Verdict) {
	sv := &mate.Solver{MaxNodes: g.maxNodes}
	r := sv.Solve(ctx, s)
	if r.Verdict != mate.Mate {
		return nil, r.Verdict
	}
	switch sv.SolveExcept(ctx, s, r.Moves[0]).Verdict {
	case mate.Mate:
		return nil, mate.NoMate
	case mate.Unknown:
		return nil, mate.Unknown
	}

	// The line of the solver need not be the shortest. A mate within n plies is a
	// mate of the same game with the move limit after n+1 plies: the reply that
	// reaches the limit ends the game, so it escapes.
	for n := 1; n < len(r.Moves) && len(moves)+n+1 < h.MoveLimit; n += 2 {
		short := engine.NewGame(h.Stones, len(moves)+n+1)
		for _, m := range moves {
			if err := short.Apply(m); err != nil {
				panic("tsume: replaying a parsed record: " + err.Error())
			}
		}
		if q := sv.Solve(ctx, short); q.Verdict == mate.Mate {
			return q.Moves, mate.Mate
		}
	}
	return r.Moves, mate.Mate
}

// adopt records the problem of the position s, reached by the moves of texts,
// after checking it.
func (g *generator) adopt(ctx context.Context, source string, h kifu.Header, texts []string, s *engine.State, line []engine.Move) error {
	end := s.Clone()
	solution := make([]string, 0, len(line))
	for _, m := range line {
		text, err := end.FormatMove(m)
		if err != nil {
			return fmt.Errorf("writing a solution: %w", err)
		}
		if err := end.Apply(m); err != nil {
			return fmt.Errorf("writing a solution: %w", err)
		}
		solution = append(solution, text)
	}
	p := problem{
		Stones: h.Stones, MoveLimit: h.MoveLimit,
		Moves: append([]string{}, texts...), Turn: s.Turn().String(),
		Plies: len(solution), Solution: solution, Source: source,
	}
	if err := g.verify(ctx, p); err != nil {
		return fmt.Errorf("self-check of the problem after move %d: %w", len(texts), err)
	}
	g.seen[s.Key()] = true
	g.problems = append(g.problems, p)
	return nil
}

// verify reads p as a user of the file does, solves it again and plays its
// solution: the solver must give the same line, and its last move must win.
func (g *generator) verify(ctx context.Context, p problem) error {
	header := kifu.Header{Stones: p.Stones, MoveLimit: p.MoveLimit}
	s, h, moves, err := kifu.Parse(kifu.Write(header, p.Moves, engine.Ongoing))
	if err != nil {
		return err
	}
	line, verdict := g.solve(ctx, h, moves, s)
	if verdict != mate.Mate || len(line) != len(p.Solution) {
		return fmt.Errorf("solving again gave %v in %d plies", verdict, len(line))
	}
	attacker := s.Turn()
	for i, m := range line {
		text, err := s.FormatMove(m)
		if err != nil {
			return err
		}
		if text != p.Solution[i] {
			return fmt.Errorf("solving again gave %s for move %d of the solution, not %s", text, i+1, p.Solution[i])
		}
		if err := s.Apply(m); err != nil {
			return err
		}
	}
	win := engine.BlackWin
	if attacker == engine.White {
		win = engine.WhiteWin
	}
	// A win on pieces at the move limit is not a mate.
	if s.Result() != win || s.EndReason() == engine.MoveLimitReached {
		return fmt.Errorf("the solution does not win: %v", s.Result())
	}
	return nil
}

// writeProblems writes problems to path, one JSON object per line. It replaces
// path only when the whole file is written.
func writeProblems(path string, problems []problem, stdout io.Writer) (err error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, p := range problems {
		if err := enc.Encode(p); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tsume-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
		}
	}()
	if _, err := f.Write(buf.Bytes()); err != nil {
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
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	printf(stdout, "wrote %d problems to %s\n", len(problems), path)
	return nil
}
