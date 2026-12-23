// Command shogello-random connects to a server and plays random moves.
// It is a smoke test for a server and a baseline opponent.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"shogello/client"
	"shogello/engine"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is the command; it returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("shogello-random", flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("url", "ws://localhost:8080/ws", "server WebSocket URL")
	name := fs.String("name", "random", "player name")
	games := fs.Int("games", 1, "games to play")
	seed := fs.Int64("seed", 1, "random seed")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *games < 1 {
		_, _ = fmt.Fprintln(stderr, "error: -games must be positive")
		fs.Usage()
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	results, err := client.Run(ctx, *url, *name, client.NewRandomAgent(*seed), *games)
	for i, r := range results {
		_, _ = fmt.Fprintln(stdout, resultLine(i+1, r))
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

// resultLine describes the result of the nth game.
func resultLine(n int, r client.GameResult) string {
	outcome := r.Result.String()
	if r.Result != engine.Draw {
		outcome += " wins"
	}
	return fmt.Sprintf("game %d: %s (%s) %s", n, outcome, r.Reason, r.KifuPath)
}
