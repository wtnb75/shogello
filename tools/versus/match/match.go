// Package match plays games between two versions of an agent. Each version has
// its own positions, and moves pass between them in kifu notation, so that the
// package depends on the engine of neither.
package match

import (
	"fmt"
	"slices"
	"strings"

	"shogello/client"
)

// Outcome is the result of a game, in terms that do not depend on a version.
type Outcome int

// Outcomes of a game.
const (
	Ongoing Outcome = iota
	BlackWin
	WhiteWin
	Draw
)

// Side is one version: its own position and its agent.
type Side interface {
	// NewGame sets up the initial position.
	NewGame(stones, moveLimit int)
	// Legal returns the legal moves in kifu notation.
	Legal() ([]string, error)
	// BlackToMove reports whose turn it is.
	BlackToMove() bool
	// Result is the outcome of the position.
	Result() Outcome
	// Choose asks the agent for a move of the side to move, which it does not play.
	Choose() (string, error)
	// Apply plays a move.
	Apply(move string) error
}

// Match plays two games from each opening between current, which moves first in
// the first one, and old, and counts the results with current as agent A. A game
// in which the two versions disagree on the rules or a move is an error.
func Match(current, old Side, openings [][]string, stones, moveLimit int) (client.Summary, error) {
	var sum client.Summary
	for i := 0; i < 2*len(openings); i++ {
		currentBlack := i%2 == 0
		current.NewGame(stones, moveLimit)
		old.NewGame(stones, moveLimit)
		result, err := play(current, old, openings[i/2], currentBlack)
		if err != nil {
			return sum, fmt.Errorf("game %d: %w", i+1, err)
		}
		switch {
		case result == Draw:
			sum.Draws++
		case (result == BlackWin) == currentBlack:
			sum.AWins++
		default:
			sum.BWins++
		}
	}
	return sum, nil
}

// play plays one game from the initial position of both sides.
func play(current, old Side, opening []string, currentBlack bool) (Outcome, error) {
	ply := 0
	apply := func(move string) error {
		ply++
		if err := current.Apply(move); err != nil {
			return fmt.Errorf("move %d (%s): the current version rejects it: %w", ply, move, err)
		}
		if err := old.Apply(move); err != nil {
			return fmt.Errorf("move %d (%s): the old version rejects it: %w", ply, move, err)
		}
		return nil
	}
	for _, m := range opening {
		if err := apply(m); err != nil {
			return Ongoing, err
		}
	}
	for {
		result := current.Result()
		if other := old.Result(); other != result {
			return Ongoing, fmt.Errorf("after move %d: the results differ between the versions", ply)
		}
		if result != Ongoing {
			return result, nil
		}
		if err := sameMoves(current, old); err != nil {
			return Ongoing, fmt.Errorf("after move %d: %w", ply, err)
		}
		mover := old
		if current.BlackToMove() == currentBlack {
			mover = current
		}
		move, err := mover.Choose()
		if err != nil {
			return Ongoing, fmt.Errorf("move %d: %w", ply+1, err)
		}
		if err := apply(move); err != nil {
			return Ongoing, err
		}
	}
}

// sameMoves checks that both versions allow the same moves.
func sameMoves(current, old Side) error {
	a, err := current.Legal()
	if err != nil {
		return fmt.Errorf("current version: %w", err)
	}
	b, err := old.Legal()
	if err != nil {
		return fmt.Errorf("old version: %w", err)
	}
	slices.Sort(a)
	slices.Sort(b)
	if !slices.Equal(a, b) {
		return fmt.Errorf("the legal moves differ between the versions (current: %s; old: %s)",
			strings.Join(a, " "), strings.Join(b, " "))
	}
	return nil
}
