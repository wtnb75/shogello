package main

import (
	"context"
	"slices"

	"shogello/engine"
	"shogello/mate"
)

// flaw tells whether a move is to be pointed out.
type flaw uint8

const (
	no     flaw = iota
	yes         // it is
	unsure      // a search was cut off
)

// ply is a position of a line of play and the move that led to it.
type ply struct {
	state *engine.State
	move  engine.Move // not set for the first position of a game
}

// report is what the searches for mates tell about the last position of a line.
type report struct {
	over   bool         // the game has ended
	mate   mate.Verdict // of the player to move
	missed flaw         // the last move gave up a mate
	gave   flaw         // the last move gave the opponent a mate
}

// judge examines the last position of line and the move that led to it. line
// has the positions before it, two of them unless the game is younger.
func judge(ctx context.Context, maxNodes int, line []ply) report {
	sv := &mate.Solver{MaxNodes: maxNodes}
	n := len(line)
	cur := line[n-1].state
	r := report{over: cur.Result() != engine.Ongoing, mate: sv.Solve(ctx, cur).Verdict}
	if n < 2 {
		return r
	}
	before, mv := line[n-2].state, line[n-1].move
	r.missed = missedMate(ctx, sv, before, mv, cur.Result())

	// A player who was mated whatever it played did not give the mate.
	already := mate.NoMate
	if n > 2 && r.mate != mate.NoMate {
		already = startsMate(ctx, sv, line[n-3].state, line[n-2].move)
	}
	switch {
	case already == mate.Mate || r.mate == mate.NoMate:
	case already == mate.Unknown || r.mate == mate.Unknown:
		r.gave = unsure
	default:
		r.gave = yes
	}
	return r
}

// missedMate tells whether mv, which was played in s and led to result, gave up
// a mate. A move that won the game gave up nothing.
func missedMate(ctx context.Context, sv *mate.Solver, s *engine.State, mv engine.Move, result engine.Result) flaw {
	if result == winOf(s.Turn()) {
		return no
	}
	// Another move than the one of the line found may start a mate too.
	kept := startsMate(ctx, sv, s, mv)
	if kept == mate.Mate {
		return no
	}
	switch had := sv.Solve(ctx, s).Verdict; {
	case had == mate.NoMate:
		return no
	case had == mate.Mate && kept == mate.NoMate:
		return yes
	}
	return unsure
}

// startsMate tells whether there is a mate of s that starts with mv.
func startsMate(ctx context.Context, sv *mate.Solver, s *engine.State, mv engine.Move) mate.Verdict {
	others := slices.DeleteFunc(s.Legal(), func(m engine.Move) bool { return m == mv })
	return sv.SolveExcept(ctx, s, others...).Verdict
}

// winOf is the result of a game that c has won.
func winOf(c engine.Color) engine.Result {
	if c == engine.White {
		return engine.WhiteWin
	}
	return engine.BlackWin
}
