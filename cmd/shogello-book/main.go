// Command shogello-book makes an opening book (package book) from a directory of
// kifu files. The book is made anew from the given records every time.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command; it returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("shogello-book", flag.ContinueOnError)
	fs.SetOutput(stderr)
	kifuDir := fs.String("kifu-dir", "", "directory of the .kifu files to read (required)")
	out := fs.String("out", "", "book file to write, replacing it (required)")
	depth := fs.Int("depth", 16, "moves of each game to count, both players counted")
	minCount := fs.Int("min-count", 5, "leave out a move played in fewer games")
	minScore := fs.Float64("min-score", 0.35, "leave out a move whose win rate for its player is lower (a draw is half a win)")
	only := fs.String("only", "", "comma-separated AI names: use only the games whose two players are both among them")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	usage := func(format string, args ...any) int {
		printf(stderr, "error: "+format+"\n", args...)
		return 2
	}
	// Parsing stops at the first non-flag, so the flags after it would be lost.
	if fs.NArg() > 0 {
		return usage("unexpected argument %q", fs.Arg(0))
	}
	switch {
	case *kifuDir == "":
		return usage("--kifu-dir is required")
	case *out == "":
		return usage("--out is required")
	case *depth < 1 || *minCount < 1:
		return usage("--depth and --min-count must be positive")
	case !(*minScore >= 0 && *minScore <= 1): // also rejects NaN
		return usage("--min-score must be between 0 and 1")
	}
	opt := options{depth: *depth, minCount: *minCount, minScore: *minScore}
	given := false
	fs.Visit(func(f *flag.Flag) { given = given || f.Name == "only" })
	// An empty value, as from an unset shell variable, must not select everything.
	if given {
		opt.only = map[string]bool{}
		for _, name := range strings.Split(*only, ",") {
			name = strings.TrimSpace(name)
			if name == "" {
				return usage("--only has an empty name")
			}
			opt.only[name] = true
		}
	}

	if err := generate(*kifuDir, *out, opt, stdout, stderr); err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

// generate reads the records of dir and writes their book to out. It leaves out
// untouched when no move is left for the book.
func generate(dir, out string, opt options, stdout, stderr io.Writer) error {
	// Not filepath.Glob, which finds nothing in a missing directory.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	st := newStats(opt)
	files := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".kifu") {
			continue
		}
		files++
		path := filepath.Join(dir, e.Name())
		if err := st.addFile(path); err != nil {
			// A read error repeats the path, which would use up the length limit.
			var pe *os.PathError
			if errors.As(err, &pe) {
				err = pe.Err
			}
			printf(stderr, "warning: %s: skipped an unreadable record: %.200v\n", path, err)
		}
	}
	printf(stdout, "%d files: %d used, %d unreadable, %d undecided, %d excluded by --only\n",
		files, st.used, st.unreadable, st.undecided, st.excluded)

	b, moves := st.book()
	if moves == 0 {
		return errors.New("no move for the book; nothing was written")
	}
	if err := b.Save(out); err != nil {
		return err
	}
	printf(stdout, "wrote %d moves of %d positions to %s\n", moves, len(b.Positions), out)
	return nil
}

// printf writes the command's output; a failed write has nowhere to be
// reported.
func printf(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }
