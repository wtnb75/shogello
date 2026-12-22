// Command shogello is the terminal interface of shogello. Its subcommand
// replay shows a game record on the board, move by move, tsume shows mate
// problems and their solutions, and lets the user solve them, and play is a
// game against an AI.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr, func(m tea.Model) error {
		_, err := tea.NewProgram(m).Run()
		return err
	}))
}

const usage = `usage: shogello <command> [arguments]

commands:
  replay [--ascii] <kifu file>     show a game record move by move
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
		return runViewer("replay", "kifu file", func(text string, ascii bool) (tea.Model, error) {
			return newModel(text, ascii)
		}, args[1:], stderr, start)
	case "tsume":
		return runViewer("tsume", "problem file", func(text string, ascii bool) (tea.Model, error) {
			return newTsumeModel(text, ascii)
		}, args[1:], stderr, start)
	case "play":
		return runPlay(args[1:], stderr, start)
	case "help", "-h", "-help", "--help":
		_, _ = fmt.Fprint(stderr, usage)
		return 0
	}
	_, _ = fmt.Fprintf(stderr, "shogello: unknown command %q\n%s", args[0], usage)
	return 2
}

// runViewer runs the subcommand name, which shows the file of its argument with
// the model that load makes of the text.
func runViewer(name, file string, load func(text string, ascii bool) (tea.Model, error),
	args []string, stderr io.Writer, start func(tea.Model) error,
) int {
	fs := flag.NewFlagSet("shogello "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	ascii := fs.Bool("ascii", false, "show the pieces as ASCII letters instead of kanji")
	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "usage: shogello "+name+" [--ascii] <"+file+">")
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

	fail := func(err error) int {
		// The message can quote the file, which comes from other programs.
		_, _ = fmt.Fprintln(stderr, "shogello "+name+":", printable(err.Error()))
		return 1
	}
	path := fs.Arg(0)
	data, err := os.ReadFile(path)
	if err != nil {
		return fail(err)
	}
	m, err := load(string(data), *ascii)
	if err != nil {
		return fail(fmt.Errorf("%s: %w", path, err))
	}
	if err := start(m); err != nil {
		return fail(err)
	}
	return 0
}
