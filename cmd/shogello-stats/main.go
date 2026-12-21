// Command shogello-stats summarizes the game results that the server appends to
// results.jsonl.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command; it returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("shogello-stats", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dataDir := fs.String("data-dir", "./data", "server data directory that has results.jsonl")
	name := fs.String("name", "", "count only the games of the AI with exactly this name")
	since := fs.String("since", "", "count only the games that ended at or after this time: YYYY-MM-DD (local) or RFC 3339")
	format := fs.String("format", "table", "output format: table or json")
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
	if *format != "table" && *format != "json" {
		printf(stderr, "error: unknown format %q; available: json, table\n", *format)
		return 2
	}
	// An empty value, as from an unset shell variable, must not select everything.
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if given["name"] && *name == "" {
		printf(stderr, "error: --name must not be empty\n")
		return 2
	}
	f := filter{name: *name}
	if given["since"] {
		t, err := parseSince(*since)
		if err != nil {
			printf(stderr, "error: bad --since %q: want YYYY-MM-DD or RFC 3339\n", *since)
			return 2
		}
		f.since = t
	}

	rep, err := load(filepath.Join(*dataDir, "results.jsonl"), f, stderr)
	if err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(rep)
	} else {
		err = writeTable(stdout, rep)
	}
	if err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func parseSince(s string) (time.Time, error) {
	if t, err := time.ParseInLocation(time.DateOnly, s, time.Local); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, s)
}

// load aggregates the results file, warning about broken lines on stderr.
func load(path string, f filter, stderr io.Writer) (report, error) {
	file, err := os.Open(path)
	if err != nil {
		return report{}, err
	}
	defer func() { _ = file.Close() }()
	return aggregate(file, f, func(line int, err error) {
		// The error can echo a field of any length, so it is cut.
		printf(stderr, "warning: %s:%d: skipped a broken line: %.200v\n", path, line, err)
	})
}

// writeTable writes rep for people to read.
func writeTable(w io.Writer, rep report) error {
	var b strings.Builder
	printf(&b, "games: %d\n", rep.Games)

	printf(&b, "\nAIs (W, L, D and WIN%% count normal ends only; a draw is half a win.\n")
	printf(&b, "OPP-FAULT: won by the opponent's fault. ILLEGAL, TIMEOUT, DISCONNECT: lost by own fault.)\n")
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	printf(tw, "NAME\tSIDE\tW\tL\tD\tWIN%%\tOPP-FAULT\tILLEGAL\tTIMEOUT\tDISCONNECT\n")
	for _, a := range rep.Agents {
		for _, s := range []struct {
			side string
			t    tally
		}{{"black", a.Black}, {"white", a.White}, {"total", a.Total}} {
			rate := "-"
			if s.t.WinRate != nil {
				rate = fmt.Sprintf("%.1f%%", 100**s.t.WinRate)
			}
			f := s.t.AbnormalLosses
			printf(tw, "%s\t%s\t%d\t%d\t%d\t%s\t%d\t%d\t%d\t%d\n", printable(a.Name), s.side,
				s.t.Wins, s.t.Losses, s.t.Draws, rate, s.t.AbnormalWins, f.IllegalMove, f.Timeout, f.Disconnect)
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	printf(&b, "\nmatchups (A-FAULT, B-FAULT: games lost by illegal move/timeout/disconnect)\n")
	printf(tw, "A\tB\tA-WINS\tB-WINS\tDRAWS\tA-FAULT\tB-FAULT\n")
	for _, m := range rep.Matchups {
		a, bf := m.AAbnormalLosses, m.BAbnormalLosses
		printf(tw, "%s\t%s\t%d\t%d\t%d\t%d/%d/%d\t%d/%d/%d\n", printable(m.A), printable(m.B),
			m.AWins, m.BWins, m.Draws, a.IllegalMove, a.Timeout, a.Disconnect,
			bf.IllegalMove, bf.Timeout, bf.Disconnect)
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	printf(&b, "\nend reasons\n")
	for _, reason := range reasons {
		printf(tw, "%s\t%d\n", reason, rep.Reasons[reason])
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// printable quotes a name that would break the table, control the terminal or
// look like another name: the server accepts any non-empty name. A name with a
// double quote is quoted too, so that it cannot pass for a quoted one.
func printable(name string) string {
	if strings.TrimSpace(name) != name || strings.Contains(name, `"`) || strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(name)
	}
	return name
}

// printf writes the command's output; a failed write has nowhere to be
// reported.
func printf(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }
