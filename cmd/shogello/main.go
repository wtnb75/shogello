// Command shogello is the terminal interface of shogello. Its subcommand
// replay shows a game record on the board, move by move, and lets the user try
// other moves, tsume shows mate
// problems and their solutions, and lets the user solve them, and play is a
// game against an AI.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"shogello/client"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr, func(m tea.Model) error {
		_, err := tea.NewProgram(m).Run()
		return err
	}))
}

const usage = `usage: shogello <command> [arguments]

commands:
  replay [flags] <kifu file>       show a game record and try other moves (see replay -h)
  tsume [--ascii] <problem file>   show and solve mate problems
  play [flags]                     play against an AI (see play -h)
`

// run is the command; it returns the exit code. start runs the terminal program.
func run(args []string, stderr io.Writer, start func(tea.Model) error) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "replay":
		return runReplay(args[1:], stderr, start)
	case "tsume":
		return runViewer(viewer{name: "tsume", file: "problem file",
			load: func(text string, ascii bool) (tea.Model, error) {
				return newTsumeModel(text, ascii)
			}}, args[1:], stderr, start)
	case "play":
		return runPlay(args[1:], stderr, start)
	case "help", "-h", "-help", "--help":
		_, _ = fmt.Fprint(stderr, usage)
		return 0
	}
	_, _ = fmt.Fprintf(stderr, "shogello: unknown command %q\n%s", args[0], usage)
	return 2
}

// viewer is a subcommand that shows the file of its argument.
type viewer struct {
	name, file string
	synopsis   string // of the flags besides --ascii
	// define adds those flags and returns the check of their values. It is nil
	// if there are none.
	define func(*flag.FlagSet) func() error
	load   func(text string, ascii bool) (tea.Model, error) // the model of the text
}

// runReplay runs the replay subcommand; it returns the exit code.
func runReplay(args []string, stderr io.Writer, start func(tea.Model) error) int {
	var ai *string
	return runViewer(viewer{
		name: "replay", file: "kifu file", synopsis: " [--ai name]",
		define: func(fs *flag.FlagSet) func() error {
			ai = fs.String("ai", "alphabeta", "the AI that suggests moves: random, greedy, alphabeta or mcts")
			return func() error {
				if _, ok := playAgents[*ai]; !ok {
					return fmt.Errorf("unknown AI %q", *ai)
				}
				return nil
			}
		},
		load: func(text string, ascii bool) (tea.Model, error) {
			m, err := newModel(text, ascii)
			if err != nil {
				return nil, err
			}
			newAgent := playAgents[*ai]
			return newReview(m, *ai, func() client.Agent { return newAgent(time.Now().UnixNano()) }), nil
		},
	}, args, stderr, start)
}

// runViewer runs the subcommand v.
func runViewer(v viewer, args []string, stderr io.Writer, start func(tea.Model) error) int {
	fs := flag.NewFlagSet("shogello "+v.name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	ascii := fs.Bool("ascii", false, "show the pieces as ASCII letters instead of kanji")
	check := func() error { return nil }
	if v.define != nil {
		check = v.define(fs)
	}
	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "usage: shogello "+v.name+" [--ascii]"+v.synopsis+" <"+v.file+">")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return 2
	}
	if err := check(); err != nil {
		_, _ = fmt.Fprintf(stderr, "shogello %s: %v\n", v.name, err)
		fs.Usage()
		return 2
	}

	fail := func(err error) int {
		// The message can quote the file, which comes from other programs.
		_, _ = fmt.Fprintln(stderr, "shogello "+v.name+":", printable(err.Error()))
		return 1
	}
	path := fs.Arg(0)
	data, err := os.ReadFile(path)
	if err != nil {
		return fail(err)
	}
	m, err := v.load(string(data), *ascii)
	if err != nil {
		return fail(fmt.Errorf("%s: %w", path, err))
	}
	if err := start(m); err != nil {
		return fail(err)
	}
	return 0
}
