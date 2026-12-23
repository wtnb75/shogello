// Package judge tells what the searches for mates say about the moves of a game.
package judge

import (
	"context"
	"slices"

	"shogello/engine"
	"shogello/mate"
)

// Flaw tells whether a move is to be pointed out.
type Flaw uint8

const (
	No     Flaw = iota
	Yes         // it is
	Unsure      // a search was cut off
)

// Ply is a position of a line of play and the move that led to it.
type Ply struct {
	State *engine.State
	Move  engine.Move // not set for the first position of a game
}

// Report is what the searches for mates tell about the last position of a line.
type Report struct {
	Over   bool         // the game has ended
	Mate   mate.Verdict // of the player to move
	Missed Flaw         // the last move gave up a mate
	Gave   Flaw         // the last move gave the opponent a mate
}

// Examine examines the last position of line and the move that led to it. line
// has the positions before it, two of them unless the game is younger.
func Examine(ctx context.Context, maxNodes int, line []Ply) Report {
	sv := &mate.Solver{MaxNodes: maxNodes}
	n := len(line)
	cur := line[n-1].State
	r := Report{Over: cur.Result() != engine.Ongoing, Mate: sv.Solve(ctx, cur).Verdict}
	if n < 2 {
		return r
	}
	before, mv := line[n-2].State, line[n-1].Move
	r.Missed = missedMate(ctx, sv, before, mv, cur.Result())

	r.Gave = gaveMate(ctx, sv, line, r.Mate)
	return r
}

// gaveMate tells whether the last move of line, after which the verdict about
// mates is after, gave the opponent a mate that another move would have avoided.
func gaveMate(ctx context.Context, sv *mate.Solver, line []Ply, after mate.Verdict) Flaw {
	n := len(line)
	switch {
	case after == mate.NoMate:
		return No
	// After a mate of the opponent that started with its last move, every move
	// is mated: there is no need to try them.
	case n > 2 && StartsMate(ctx, sv, line[n-3].State, line[n-2].Move) == mate.Mate:
		return No
	}
	switch other := escapes(ctx, sv, line[n-2].State, line[n-1].Move); {
	case other == mate.NoMate && after == mate.Mate:
		return Yes
	case other == mate.Mate:
		return No
	}
	return Unsure
}

// escapes tells whether a move of s other than mv escapes the mates of the
// opponent. The verdict is NoMate if one does, Mate if all
// are mated and Unknown if a search was cut off before one was found.
func escapes(ctx context.Context, sv *mate.Solver, s *engine.State, mv engine.Move) mate.Verdict {
	verdict := mate.Mate
	for _, m := range s.Legal() {
		if ctx.Err() != nil {
			return mate.Unknown
		}
		if m == mv {
			continue
		}
		next := s.Clone()
		if err := next.Apply(m); err != nil {
			panic("judge: " + err.Error()) // m is legal
		}
		switch sv.Solve(ctx, next).Verdict {
		case mate.NoMate:
			return mate.NoMate
		case mate.Unknown:
			verdict = mate.Unknown
		}
	}
	return verdict
}

// missedMate tells whether mv, which was played in s and led to result, gave up
// a mate. A move that won the game gave up nothing.
func missedMate(ctx context.Context, sv *mate.Solver, s *engine.State, mv engine.Move, result engine.Result) Flaw {
	if result == winOf(s.Turn()) {
		return No
	}
	// Another move than the one of the line found may start a mate too.
	kept := StartsMate(ctx, sv, s, mv)
	if kept == mate.Mate {
		return No
	}
	switch had := sv.Solve(ctx, s).Verdict; {
	case had == mate.NoMate:
		return No
	case had == mate.Mate && kept == mate.NoMate:
		return Yes
	}
	return Unsure
}

// StartsMate tells whether there is a mate of s that starts with mv.
func StartsMate(ctx context.Context, sv *mate.Solver, s *engine.State, mv engine.Move) mate.Verdict {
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
