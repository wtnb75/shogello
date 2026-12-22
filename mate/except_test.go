package mate_test

import (
	"context"
	"math/rand"
	"testing"

	"shogello/engine"
	"shogello/mate"
)

// bruteStarts reports whether m is the first move of a mate within n plies.
func bruteStarts(s *engine.State, m engine.Move, n int) bool {
	me := s.Turn()
	if err := s.Apply(m); err != nil {
		panic(err)
	}
	defer s.Undo()
	return wins(s, me) || n >= 3 && s.KingThreatened(me.Opp()) && bruteAllReplies(s, n-1)
}

// SolveExcept must not start with an excluded move: compare with the plain
// search on positions from random games.
func TestSolveExcept(t *testing.T) {
	sv := &mate.Solver{MaxNodes: 2000}
	others := map[mate.Verdict]int{}
	for seed := range 12 {
		rng := rand.New(rand.NewSource(int64(seed)))
		s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
		for s.Result() == engine.Ongoing && s.Ply() < 60 {
			if s.Ply()%4 == 0 {
				if r := solve(t, sv, s); r.Verdict == mate.Mate {
					first := r.Moves[0]
					e := sv.SolveExcept(context.Background(), s, first)
					others[e.Verdict]++
					switch e.Verdict {
					case mate.Mate:
						if e.Moves[0] == first {
							t.Fatalf("seed %d ply %d: excluded move %v was played", seed, s.Ply(), first)
						}
						checkWin(t, s, e.Moves)
					case mate.NoMate:
						for _, m := range s.Legal() {
							if m != first && bruteStarts(s.Clone(), m, 3) {
								t.Fatalf("seed %d ply %d: %v mates too", seed, s.Ply(), m)
							}
						}
					}
				}
			}
			moves := s.Legal()
			if err := s.Apply(moves[rng.Intn(len(moves))]); err != nil {
				t.Fatal(err)
			}
		}
	}
	if others[mate.Mate] == 0 || others[mate.NoMate] == 0 {
		t.Errorf("verdicts seen %v, want mates and no mates", others)
	}
}
