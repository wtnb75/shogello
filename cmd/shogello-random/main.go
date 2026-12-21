// Command shogello-random connects to a server and plays random moves.
// It is a smoke test for a server and a baseline opponent.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"shogello/client"
)

func main() {
	url := flag.String("url", "ws://localhost:8080/ws", "server WebSocket URL")
	name := flag.String("name", "random", "player name")
	games := flag.Int("games", 1, "games to play")
	seed := flag.Int64("seed", 1, "random seed")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	results, err := client.Run(ctx, *url, *name, client.NewRandomAgent(*seed), *games)
	for i, r := range results {
		fmt.Printf("game %d: %s wins (%s) %s\n", i+1, r.Result, r.Reason, r.KifuPath)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
