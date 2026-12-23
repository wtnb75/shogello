// Command shogello-tsume makes mate problems from a directory of kifu files: the
// positions near the end of the games where the player to move has a mate (by
// continuous threats, package mate) that only one first move starts.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"shogello/mate"
)

const (
	defaultBefore   = 20
	defaultMaxNodes = mate.DefaultMaxNodes
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command; it returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("shogello-tsume", flag.ContinueOnError)
	fs.SetOutput(stderr)
	kifuDir := fs.String("kifu-dir", "", "directory of the .kifu files to read (required)")
	out := fs.String("out", "", "problem file to write (JSON Lines), replacing it (required)")
	before := fs.Int("before", defaultBefore, "search the positions from this many moves before the end of each game")
	maxNodes := fs.Int("max-nodes", defaultMaxNodes, "node limit of each search; a position whose search is cut off is left out")
	split := fs.Bool("split", false, "write a file for each mate length: --out p.jsonl writes p-1.jsonl, p-3.jsonl, ...")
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
	switch {
	case fs.NArg() > 0:
		return usage("unexpected argument %q", fs.Arg(0))
	case *kifuDir == "":
		return usage("--kifu-dir is required")
	case *out == "":
		return usage("--out is required")
	case *before < 1 || *maxNodes < 1:
		return usage("--before and --max-nodes must be positive")
	}

	g := &generator{before: *before, maxNodes: *maxNodes, seen: map[string]bool{}}
	if err := g.generate(context.Background(), *kifuDir, *out, *split, stdout, stderr); err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

// printf writes the command's output; a failed write has nowhere to be
// reported.
func printf(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }
