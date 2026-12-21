package client

import (
	"context"
	"math/rand"
	"slices"
	"testing"

	"shogello/engine"
)

// judged is what a move leads to, found only by playing moves.
type judged struct {
	wins, safe bool
	diff       int // pieces on the board after the move, the mover's minus the opponent's
}

func winOf(c engine.Color) engine.Result {
	if c == engine.White {
		return engine.WhiteWin
	}
	return engine.BlackWin
}

func mustApply(t *testing.T, s *engine.State, m engine.Move) {
	t.Helper()
	if err := s.Apply(m); err != nil {
		t.Fatal(err)
	}
}

// judge applies m, and every reply to it, to see what m leads to.
func judge(t *testing.T, s *engine.State, m engine.Move) judged {
	t.Helper()
	me := s.Turn()
	mustApply(t, s, m)
	defer s.Undo()
	j := judged{wins: s.Result() == winOf(me), safe: true}
	for q := engine.Square(0); q < engine.NumSq; q++ {
		switch p := s.At(q); {
		case p.Kind == engine.NoPiece:
		case p.Owner == me:
			j.diff++
		default:
			j.diff--
		}
	}
	if s.Result() != engine.Ongoing {
		return j
	}
	for _, reply := range s.Legal() {
		mustApply(t, s, reply)
		lost := s.EndReason() == engine.KingLost && s.Result() == winOf(me.Opp())
		s.Undo()
		if lost {
			j.safe = false
			break
		}
	}
	return j
}

// better reports whether a move leading to a is preferred to one leading to b:
// winning first, then keeping the king safe, then the piece difference.
func better(a, b judged) bool {
	if a.wins != b.wins {
		return a.wins
	}
	if !a.wins && a.safe != b.safe {
		return a.safe
	}
	return a.diff > b.diff
}

func TestGreedyChoosesBestMove(t *testing.T) {
	agent := NewGreedyAgent(1)
	// How often each rule decided, so that the test cannot pass without meeting it.
	var seen struct{ wins, avoidsThreat, allThreatened int }
	// Short move limits reach wins by piece count often.
	limits := []int{5, 30, engine.DefaultMoveLimit}
	for g := range 60 {
		rng := rand.New(rand.NewSource(int64(g + 1)))
		s := engine.NewGame(engine.DefaultStones, limits[g%len(limits)])
		for s.Result() == engine.Ongoing {
			legal := s.Legal()
			got, err := agent.Choose(context.Background(), s.Clone(), slices.Clone(legal))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(legal, got) {
				t.Fatalf("game %d ply %d: illegal move %+v", g, s.Ply(), got)
			}
			all := make([]judged, len(legal))
			for i, m := range legal {
				all[i] = judge(t, s, m)
			}
			chosen := all[slices.Index(legal, got)]
			best, bestDiff := all[0], all[0]
			for _, j := range all[1:] {
				if better(j, best) {
					best = j
				}
				if j.diff > bestDiff.diff {
					bestDiff = j
				}
			}
			if better(best, chosen) {
				t.Fatalf("game %d ply %d: chose %+v leading to %+v, the best is %+v", g, s.Ply(), got, chosen, best)
			}
			switch {
			case best.wins:
				seen.wins++
			case !best.safe:
				seen.allThreatened++
			case !bestDiff.safe && bestDiff.diff > best.diff:
				seen.avoidsThreat++
			}
			mustApply(t, s, legal[rng.Intn(len(legal))])
		}
	}
	if seen.wins == 0 || seen.avoidsThreat == 0 || seen.allThreatened == 0 {
		t.Errorf("positions seen = %+v, want every kind", seen)
	}
}

func TestGreedyLeavesStateUnchanged(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	before := *s.Clone()
	if _, err := NewGreedyAgent(1).Choose(context.Background(), s, s.Legal()); err != nil {
		t.Fatal(err)
	}
	for q := engine.Square(0); q < engine.NumSq; q++ {
		if s.At(q) != before.At(q) {
			t.Errorf("square %d changed", q)
		}
	}
	if s.Ply() != 0 || s.Turn() != engine.Black {
		t.Errorf("ply %d, turn %v", s.Ply(), s.Turn())
	}
}

func TestGreedyReturnsALegalMoveWhenTimeIsUp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	got, err := NewGreedyAgent(1).Choose(ctx, s, s.Legal())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.Legal(), got) {
		t.Errorf("illegal move %+v", got)
	}
}

func TestGreedySameSeedSameGame(t *testing.T) {
	play := func(black, white Agent) []string {
		t.Helper()
		res, err := Play(black, white, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return res.Moves
	}
	cases := []struct {
		name   string
		agents func() (Agent, Agent)
	}{
		{"greedy vs greedy", func() (Agent, Agent) { return NewGreedyAgent(3), NewGreedyAgent(4) }},
		{"greedy vs random", func() (Agent, Agent) { return NewGreedyAgent(3), NewRandomAgent(4) }},
	}
	for _, c := range cases {
		first, second := play(c.agents()), play(c.agents())
		if !slices.Equal(first, second) {
			t.Errorf("%s: games differ:\n%v\n%v", c.name, first, second)
		}
	}
	// The seed breaks the ties.
	if slices.Equal(play(NewGreedyAgent(3), NewGreedyAgent(4)), play(NewGreedyAgent(5), NewGreedyAgent(6))) {
		t.Error("different seeds played the same game")
	}
}

func TestGreedyBeatsRandom(t *testing.T) {
	sum, err := Match(NewGreedyAgent(1), NewRandomAgent(2), 100, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if sum.AWins < 80 {
		t.Errorf("greedy won %d of 100 (%+v), want at least 80", sum.AWins, sum)
	}
}
