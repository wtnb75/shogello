package main

import (
	"context"

	"shogello/engine"
	"shogello/mate"
)

// defaultMaxNodes is the node limit of one search for a mate.
const defaultMaxNodes = 100000

// defence is the answer to a move of the attacker.
type defence struct {
	// verdict is about the best reply: NoMate if it escapes, Mate if every reply
	// is mated and reply holds out longest, and Unknown if a search was cut off
	// before a reply that escapes was found.
	verdict mate.Verdict
	reply   engine.Move // not set for Unknown
	next    engine.Move // for Mate, the move that goes on with the mate
}

// chooseReply picks the reply of the defender, who is to move in s. The move
// limit of s is the last chance of the attacker: a mate that needs more moves is
// an escape. Among replies that hold out equally long, prefer is chosen.
func chooseReply(ctx context.Context, s *engine.State, maxNodes int, prefer engine.Move) defence {
	if wins := s.WinningMoves(); len(wins) > 0 {
		return defence{verdict: mate.NoMate, reply: wins[0]}
	}
	sv := &mate.Solver{MaxNodes: maxNodes}
	best := defence{verdict: mate.Mate}
	var escape *defence // one that leaves the king to be taken past the limit
	longest, cutOff := 0, false
	for _, reply := range s.Legal() {
		if ctx.Err() != nil {
			return defence{}
		}
		after := s.Clone()
		if err := after.Apply(reply); err != nil {
			panic("tsume: " + err.Error()) // reply is legal
		}
		r := sv.Solve(ctx, after)
		switch r.Verdict {
		case mate.Unknown:
			cutOff = true
		case mate.NoMate:
			if keepsKing(s, reply) {
				return defence{verdict: mate.NoMate, reply: reply}
			}
			if escape == nil {
				escape = &defence{verdict: mate.NoMate, reply: reply}
			}
		case mate.Mate:
			// The line found need not be the shortest one. Its length does not
			// matter once no mated reply can be returned.
			if escape != nil || cutOff || len(r.Moves) < longest {
				continue
			}
			line := shortest(ctx, sv, after, r.Moves)
			if n := len(line); n > longest || (n == longest && reply == prefer) {
				longest, best.reply, best.next = n, reply, line[0]
			}
		}
	}
	switch {
	case escape != nil:
		return *escape
	case cutOff:
		return defence{}
	}
	return best
}

// keepsKing reports whether the attacker cannot win at once after reply, the
// move limit aside.
func keepsKing(s *engine.State, reply engine.Move) bool {
	t := s.WithMoveLimit(s.Ply() + 2)
	if err := t.Apply(reply); err != nil {
		panic("tsume: " + err.Error()) // reply is legal
	}
	return t.Result() == engine.Ongoing && t.WinningMoves() == nil
}

// shortest returns the shortest mate of s that the searches find, or line, a
// mate of s, if they find none shorter.
func shortest(ctx context.Context, sv *mate.Solver, s *engine.State, line []engine.Move) []engine.Move {
	// A mate within n moves is a mate of the game whose move limit is after n+1.
	for n := 1; n < len(line) && s.Ply()+n+1 < s.MoveLimit(); n += 2 {
		if r := sv.Solve(ctx, s.WithMoveLimit(s.Ply()+n+1)); r.Verdict == mate.Mate {
			return r.Moves
		}
	}
	return line
}

// winOf is the result of a game that c has won.
func winOf(c engine.Color) engine.Result {
	if c == engine.White {
		return engine.WhiteWin
	}
	return engine.BlackWin
}
