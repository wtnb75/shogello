// Command shogello-arena plays local games between two random agents (no server),
// or checks the kifu files in a directory.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"shogello/client"
	"shogello/kifu"
)

func main() {
	games := flag.Int("games", 100, "games to play")
	seed := flag.Int64("seed", 1, "random seed")
	verify := flag.String("verify", "", "instead of playing, parse every .kifu file in this directory")
	flag.Parse()

	if *verify != "" {
		os.Exit(verifyDir(*verify))
	}
	sum, err := client.Match(client.NewRandomAgent(*seed), client.NewRandomAgent(*seed+1), *games, client.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Printf("A wins %d, B wins %d, draws %d (of %d)\n", sum.AWins, sum.BWins, sum.Draws, *games)
}

func verifyDir(dir string) int {
	files, err := filepath.Glob(filepath.Join(dir, "*.kifu"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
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
			fmt.Printf("NG %s: %v\n", f, err)
		}
	}
	fmt.Printf("%d files, %d bad\n", len(files), bad)
	if bad > 0 || len(files) == 0 {
		return 1
	}
	return 0
}
