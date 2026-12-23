// Command shogello-arena plays local games between two agents (no server) and
// reports the strength of agent A, makes a set of openings, or checks the kifu
// files in a directory.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"shogello/book"
	"shogello/client"
	"shogello/engine"
	"shogello/kifu"
	"shogello/opening"
	"shogello/strength"
)

// parseAgent reads the specs of --a and --b.
var parseAgent = strength.ParseAgent

// sprtFlags make the arena run an SPRT when any of them is given.
var sprtFlags = map[string]bool{"elo0": true, "elo1": true, "alpha": true, "beta": true, "max-games": true}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// genFlags are the flags that can be used with --gen-openings.
var genFlags = map[string]bool{"gen-openings": true, "openings-count": true, "opening-plies": true, "book": true, "seed": true}

// run is the command; it returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("shogello-arena", flag.ContinueOnError)
	fs.SetOutput(stderr)
	available := strings.Join(strength.AgentNames(), ", ") +
		", optionally followed by :key=value,... (alphabeta: depth, piece, king, stone, mobility; mcts: playouts, c)"
	nameA := fs.String("a", "random", "agent A: "+available)
	nameB := fs.String("b", "random", "agent B: "+available)
	games := fs.Int("games", 100, "games to play (fixed length; cannot be combined with the SPRT flags)")
	seed := fs.Int64("seed", 1, "random seed")
	moveTimeout := fs.Duration("move-timeout", 0, "time for each move, e.g. 1s; a move up to 100ms late still counts (0: no limit)")
	var sprt client.SPRT
	fs.Float64Var(&sprt.Elo0, "elo0", 0, "SPRT: Elo difference A - B under H0; setting it runs an SPRT")
	fs.Float64Var(&sprt.Elo1, "elo1", 50, "SPRT: Elo difference A - B under H1 (above elo0); setting it runs an SPRT")
	fs.Float64Var(&sprt.Alpha, "alpha", 0.05, "SPRT: false positive rate; setting it runs an SPRT")
	fs.Float64Var(&sprt.Beta, "beta", 0.05, "SPRT: false negative rate; setting it runs an SPRT")
	fs.IntVar(&sprt.MaxGames, "max-games", 1000, "SPRT: give up after this many games; setting it runs an SPRT")
	kifuDir := fs.String("kifu-dir", "", "write the record of every game to this directory")
	verify := fs.String("verify", "", "instead of playing, parse every .kifu file in this directory (no other flags)")
	openingsFile := fs.String("openings", "", "play two games from each opening of this file, swapping colors (not with --games or the SPRT flags)")
	genFile := fs.String("gen-openings", "", "instead of playing, write a set of openings to this file")
	count := fs.Int("openings-count", opening.DefaultCount, "with --gen-openings: openings to make")
	plies := fs.Int("opening-plies", opening.DefaultPlies, "with --gen-openings: moves of each opening")
	bookFile := fs.String("book", "", "with --gen-openings: take the moves from this opening book (default: any legal move)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	// Parsing stops at the first non-flag, so the flags after it would be lost.
	if fs.NArg() > 0 {
		printf(stderr, "error: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	given := map[string]bool{}
	var names []string // of the given flags, in name order
	fs.Visit(func(f *flag.Flag) {
		given[f.Name] = true
		names = append(names, f.Name)
	})
	// An empty value would silently do something else than asked.
	for _, name := range []string{"kifu-dir", "openings", "gen-openings", "book", "verify"} {
		if given[name] && fs.Lookup(name).Value.String() == "" {
			printf(stderr, "error: --%s must not be empty\n", name)
			return 2
		}
	}

	if given["gen-openings"] {
		for _, name := range names {
			if !genFlags[name] {
				printf(stderr, "error: --%s cannot be used with --gen-openings\n", name)
				return 2
			}
		}
		if *count < 1 || *plies < 1 {
			printf(stderr, "error: --openings-count and --opening-plies must be positive\n")
			return 2
		}
		cfg := opening.Config{Plies: *plies, Count: *count, Seed: *seed}
		return generate(*genFile, *bookFile, cfg, stdout, stderr)
	}
	if given["verify"] {
		// Ignoring a flag would silently do something else than asked.
		for _, name := range names {
			if name != "verify" {
				printf(stderr, "error: --%s cannot be used with --verify\n", name)
				return 2
			}
		}
		return verifyDir(*verify, stdout, stderr)
	}
	for _, name := range []string{"openings-count", "opening-plies", "book"} {
		if given[name] {
			printf(stderr, "error: --%s needs --gen-openings\n", name)
			return 2
		}
	}
	useSPRT := false
	for _, name := range names {
		if !sprtFlags[name] {
			continue
		}
		useSPRT = true
		if given["openings"] {
			printf(stderr, "error: --%s cannot be used with --openings\n", name)
			return 2
		}
	}
	if given["games"] && given["openings"] {
		printf(stderr, "error: --games cannot be used with --openings (two games per opening are played)\n")
		return 2
	}
	if useSPRT && given["games"] {
		printf(stderr, "error: --games cannot be used with the SPRT flags; use --max-games\n")
		return 2
	}
	if *moveTimeout < 0 {
		printf(stderr, "error: --move-timeout must not be negative\n")
		return 2
	}
	newA, errA := parseAgent(*nameA)
	newB, errB := parseAgent(*nameB)
	if err := errors.Join(errA, errB); err != nil {
		printf(stderr, "error: %v\n", err)
		return 2
	}
	a, b := newA(*seed), newB(*seed+1)

	var openings [][]engine.Move
	if *openingsFile != "" {
		var err error
		if openings, err = readOpenings(*openingsFile); err != nil {
			printf(stderr, "error: %v\n", err)
			return 1
		}
	}

	opt := client.Options{MoveTimeout: *moveTimeout}
	if *kifuDir != "" {
		onGame, err := kifuWriter(*kifuDir, *nameA, *nameB, time.Now())
		if err != nil {
			printf(stderr, "error: kifu: %v\n", err)
			return 1
		}
		opt.OnGame = onGame
	}
	var times moveTimes
	opt.OnGame = times.count(opt.OnGame)

	if !useSPRT {
		var sum client.Summary
		var err error
		if openings != nil {
			sum, err = client.MatchOpenings(a, b, openings, opt)
		} else {
			sum, err = client.Match(a, b, *games, opt)
		}
		if err != nil {
			printf(stderr, "error: %v\n", err)
			return 1
		}
		report(stdout, *nameA, *nameB, sum)
		times.report(stdout)
		return 0
	}
	res, err := client.MatchSPRT(a, b, sprt, opt)
	if err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	report(stdout, *nameA, *nameB, res.Summary)
	times.report(stdout)
	lower, upper := sprt.Bounds()
	var verdict string
	switch res.Verdict {
	case client.AcceptH1:
		verdict = fmt.Sprintf("H1 accepted: the results favor elo1 = %g over elo0 = %g", sprt.Elo1, sprt.Elo0)
	case client.AcceptH0:
		verdict = fmt.Sprintf("H0 accepted: the results favor elo0 = %g over elo1 = %g", sprt.Elo0, sprt.Elo1)
	default:
		verdict = "no verdict: the game limit was reached"
	}
	printf(stdout, "SPRT: LLR %.2f (bounds %.2f, %.2f): %s\n", res.LLR, lower, upper, verdict)
	return 0
}

// generate makes a set of openings and writes it to path.
func generate(path, bookPath string, cfg opening.Config, stdout, stderr io.Writer) int {
	if bookPath != "" {
		if sameFile(path, bookPath) {
			printf(stderr, "error: --gen-openings would overwrite the book %s\n", bookPath)
			return 2
		}
		b, err := book.Load(bookPath)
		if err != nil {
			printf(stderr, "error: %v\n", err)
			return 1
		}
		cfg.Book = b
	}
	openings, err := opening.Generate(cfg)
	if err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	var sb strings.Builder
	if err := opening.Write(&sb, openings); err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	printf(stdout, "%d openings written to %s\n", len(openings), path)
	if len(openings) < cfg.Count {
		printf(stderr, "warning: %d openings were asked for; no more could be found\n", cfg.Count)
	}
	return 0
}

// sameFile reports whether both paths exist and are the same file.
func sameFile(a, b string) bool {
	x, errX := os.Stat(a)
	y, errY := os.Stat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
}

// readOpenings reads a file of openings.
func readOpenings(path string) ([][]engine.Move, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return opening.Read(f)
}

// kifuWriter creates dir and returns a callback that writes the record of each
// game to it. The file names carry the start time of the run and the game number,
// so they sort in game order and a later run does not overwrite them.
func kifuWriter(dir, nameA, nameB string, start time.Time) (func(client.MatchGame) error, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	prefix := start.UTC().Format("20060102-150405.000000")
	return func(g client.MatchGame) error {
		h := kifu.Header{Stones: engine.DefaultStones, MoveLimit: engine.DefaultMoveLimit, Black: nameA, White: nameB}
		if !g.ABlack {
			h.Black, h.White = nameB, nameA
		}
		path := filepath.Join(dir, fmt.Sprintf("%s-%06d.kifu", prefix, g.Number))
		if err := os.WriteFile(path, []byte(kifu.WriteEnded(h, g.Result.Moves, g.Result.Result, g.Result.Reason)), 0o644); err != nil {
			return fmt.Errorf("kifu: %w", err)
		}
		return nil
	}, nil
}

// moveTimes adds up the time the two agents of a match took for their moves.
type moveTimes struct {
	spent [2]time.Duration // of A and of B
	asked [2]int
}

// count returns a callback that adds up each game and then calls next, if set.
func (t *moveTimes) count(next func(client.MatchGame) error) func(client.MatchGame) error {
	return func(g client.MatchGame) error {
		a := engine.White
		if g.ABlack {
			a = engine.Black
		}
		for i, c := range []engine.Color{a, a.Opp()} {
			t.spent[i] += g.Result.Elapsed[c]
			t.asked[i] += g.Result.Asked[c]
		}
		if next == nil {
			return nil
		}
		return next(g)
	}
}

func (t *moveTimes) report(w io.Writer) {
	perMove := func(i int) float64 {
		return float64(t.spent[i]) / float64(max(t.asked[i], 1)) / float64(time.Millisecond)
	}
	printf(w, "time per move: A %.1fms, B %.1fms\n", perMove(0), perMove(1))
}

// report prints the results of a match and the strength of agent A.
func report(w io.Writer, nameA, nameB string, sum client.Summary) {
	printf(w, "A: %s, B: %s\n", nameA, nameB)
	printf(w, "A wins %d, B wins %d, draws %d (of %d)\n", sum.AWins, sum.BWins, sum.Draws, sum.Games())
	if sum.ATimeouts+sum.BTimeouts > 0 {
		printf(w, "timeout losses: A %d, B %d\n", sum.ATimeouts, sum.BTimeouts)
	}
	if sum.AIllegal+sum.BIllegal > 0 {
		printf(w, "illegal move losses: A %d, B %d\n", sum.AIllegal, sum.BIllegal)
	}
	lo, hi := sum.Wilson95()
	printf(w, "A score %.1f%% (95%% CI %.1f%% - %.1f%%), Elo diff %+.1f\n",
		100*sum.Score(), 100*lo, 100*hi, sum.Elo())
}

func verifyDir(dir string, stdout, stderr io.Writer) int {
	files, err := filepath.Glob(filepath.Join(dir, "*.kifu"))
	if err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	bad := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err == nil {
			_, _, _, err = kifu.Parse(string(data))
		}
		if err != nil {
			bad++
			printf(stdout, "NG %s: %v\n", f, err)
		}
	}
	printf(stdout, "%d files, %d bad\n", len(files), bad)
	if bad > 0 || len(files) == 0 {
		return 1
	}
	return 0
}

// printf writes the command's output; a failed write has nowhere to be
// reported.
func printf(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }
