// Command shogello-arena plays local games between two agents (no server) and
// reports the strength of agent A, or checks the kifu files in a directory.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"shogello/client"
	"shogello/engine"
	"shogello/kifu"
)

// agents are the AIs that --a and --b can select.
var agents = map[string]func(seed int64) client.Agent{
	"greedy": func(seed int64) client.Agent { return client.NewGreedyAgent(seed) },
	"random": func(seed int64) client.Agent { return client.NewRandomAgent(seed) },
}

// sprtFlags make the arena run an SPRT when any of them is given.
var sprtFlags = map[string]bool{"elo0": true, "elo1": true, "alpha": true, "beta": true, "max-games": true}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command; it returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("shogello-arena", flag.ContinueOnError)
	fs.SetOutput(stderr)
	available := strings.Join(slices.Sorted(maps.Keys(agents)), ", ")
	nameA := fs.String("a", "random", "agent A: "+available)
	nameB := fs.String("b", "random", "agent B: "+available)
	games := fs.Int("games", 100, "games to play (fixed length; cannot be combined with the SPRT flags)")
	seed := fs.Int64("seed", 1, "random seed")
	var sprt client.SPRT
	fs.Float64Var(&sprt.Elo0, "elo0", 0, "SPRT: Elo difference A - B under H0; setting it runs an SPRT")
	fs.Float64Var(&sprt.Elo1, "elo1", 50, "SPRT: Elo difference A - B under H1 (above elo0); setting it runs an SPRT")
	fs.Float64Var(&sprt.Alpha, "alpha", 0.05, "SPRT: false positive rate; setting it runs an SPRT")
	fs.Float64Var(&sprt.Beta, "beta", 0.05, "SPRT: false negative rate; setting it runs an SPRT")
	fs.IntVar(&sprt.MaxGames, "max-games", 1000, "SPRT: give up after this many games; setting it runs an SPRT")
	kifuDir := fs.String("kifu-dir", "", "write the record of every game to this directory")
	verify := fs.String("verify", "", "instead of playing, parse every .kifu file in this directory")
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

	if *verify != "" {
		return verifyDir(*verify, stdout, stderr)
	}
	useSPRT, gamesSet, kifuDirSet := false, false, false
	fs.Visit(func(f *flag.Flag) {
		useSPRT = useSPRT || sprtFlags[f.Name]
		gamesSet = gamesSet || f.Name == "games"
		kifuDirSet = kifuDirSet || f.Name == "kifu-dir"
	})
	if useSPRT && gamesSet {
		printf(stderr, "error: --games cannot be used with the SPRT flags; use --max-games\n")
		return 2
	}
	// An empty value would silently play without writing any record.
	if kifuDirSet && *kifuDir == "" {
		printf(stderr, "error: --kifu-dir must not be empty\n")
		return 2
	}
	newA, newB := agents[*nameA], agents[*nameB]
	if newA == nil || newB == nil {
		printf(stderr, "error: unknown agent (--a %q, --b %q); available: %s\n", *nameA, *nameB, available)
		return 2
	}
	a, b := newA(*seed), newB(*seed+1)

	var opt client.Options
	if *kifuDir != "" {
		onGame, err := kifuWriter(*kifuDir, *nameA, *nameB, time.Now())
		if err != nil {
			printf(stderr, "error: kifu: %v\n", err)
			return 1
		}
		opt.OnGame = onGame
	}

	if !useSPRT {
		sum, err := client.Match(a, b, *games, opt)
		if err != nil {
			printf(stderr, "error: %v\n", err)
			return 1
		}
		report(stdout, *nameA, *nameB, sum)
		return 0
	}
	res, err := client.MatchSPRT(a, b, sprt, opt)
	if err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	report(stdout, *nameA, *nameB, res.Summary)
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
		if err := os.WriteFile(path, []byte(kifu.Write(h, g.Result.Moves, g.Result.Result)), 0o644); err != nil {
			return fmt.Errorf("kifu: %w", err)
		}
		return nil
	}, nil
}

// report prints the results of a match and the strength of agent A.
func report(w io.Writer, nameA, nameB string, sum client.Summary) {
	printf(w, "A: %s, B: %s\n", nameA, nameB)
	printf(w, "A wins %d, B wins %d, draws %d (of %d)\n", sum.AWins, sum.BWins, sum.Draws, sum.Games())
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
