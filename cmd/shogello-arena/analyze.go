package main

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"shogello/kifu"
	"shogello/strength"
)

// mateNodes is the node limit of one search for a mate.
const mateNodes = 100000

// analyze prints what the records of dir tell about each agent.
func analyze(dir string, skip, mates int, stdout, stderr io.Writer) int {
	a, err := strength.Analyze(context.Background(), dir, skip, mates, mateNodes)
	if err != nil {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	for _, name := range slices.Sorted(maps.Keys(a.Agents)) {
		s := a.Agents[name]
		printf(stdout, "%s: %d games, %d won, %d lost, %d drawn (as black: %d won of %d)\n",
			kifu.PrintableName(name), s.Games, s.Wins, s.Losses, s.Draws, s.BlackWins, s.BlackGames)
		var ends []string
		for _, end := range slices.Sorted(maps.Keys(s.Ends)) {
			ends = append(ends, fmt.Sprintf("%s %d", end, s.Ends[end]))
		}
		printf(stdout, "  ends: %s\n", strings.Join(ends, ", "))
		per := func(n int) float64 { return float64(n) / float64(max(s.Games, 1)) }
		printf(stdout, "  per game: %.1f plies, %.1f drops, %.1f pieces flipped, %.1f lost to flips\n",
			per(s.Plies), per(s.Drops), per(s.Flips), per(s.Flipped))
		if s.MateGames > 0 {
			printf(stdout, "  mates in %d games: missed %d (unsure %d), given %d (unsure %d)\n",
				s.MateGames, s.Missed, s.MissedUnsure, s.Gave, s.GaveUnsure)
		}
	}
	printf(stdout, "unreadable: %d\n", a.Unreadable)
	if len(a.Agents) == 0 {
		printf(stderr, "error: no record could be read\n")
		return 1
	}
	return 0
}
