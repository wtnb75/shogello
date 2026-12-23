// Command driver plays the games of the versus command. As it is in the
// repository, both sides are the current version; the versus command builds it
// with the import of oldside changed to the copy for the old version.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"shogello/engine"
	"shogello/opening"
	"shogello/tools/versus/match"
	"shogello/tools/versus/side"         //nolint:staticcheck // ST1019: see the next line
	oldside "shogello/tools/versus/side" //nolint:staticcheck // ST1019: the versus command changes this path
)

func main() {
	agent := flag.String("agent", "", "agent of both sides")
	games := flag.Int("games", 2, "games to play, even")
	seed := flag.Int64("seed", 1, "random seed")
	old := flag.String("old", "old", "name of the old version")
	flag.Parse()
	if err := run(os.Stdout, *agent, *old, *games, *seed); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(w io.Writer, agent, oldName string, games int, seed int64) error {
	current, err := side.New(agent, seed)
	if err != nil {
		return fmt.Errorf("current version: %w", err)
	}
	old, err := oldside.New(agent, seed+1)
	if err != nil {
		return fmt.Errorf("version %s: %w", oldName, err)
	}
	openings, err := openingTexts(games/2, seed)
	if err != nil {
		return err
	}
	sum, err := match.Match(current, old, openings, engine.DefaultStones, engine.DefaultMoveLimit)
	if err != nil {
		return fmt.Errorf("version %s: %w", oldName, err)
	}
	lo, hi := sum.Wilson95()
	_, err = fmt.Fprintf(w, "games %d, wins-losses-draws %d-%d-%d (of the current version)\ncurrent score %.1f%% (95%% CI %.1f%% - %.1f%%), Elo diff %+.1f\n",
		sum.Games(), sum.AWins, sum.BWins, sum.Draws, 100*sum.Score(), 100*lo, 100*hi, sum.Elo())
	return err
}

// openingTexts makes count openings as moves in kifu notation.
func openingTexts(count int, seed int64) ([][]string, error) {
	openings, err := opening.Generate(opening.Config{Count: count, Seed: seed})
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	if err := opening.Write(&sb, openings); err != nil {
		return nil, err
	}
	var texts [][]string
	for line := range strings.Lines(sb.String()) {
		texts = append(texts, strings.Fields(line))
	}
	return texts, nil
}
