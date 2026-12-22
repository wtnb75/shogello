package endgame_test

import (
	"cmp"
	"context"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"shogello/endgame"
	"shogello/engine"
)

var modes = map[string]endgame.Mode{"win/loss": endgame.WinLoss, "margin": endgame.MaxMargin}

// mate3 is a game after which black, to move, takes the king within 3 plies.
const mate3 = "７六歩(77) ３二金(41) ７八銀(79) ６二金(61) １六歩(17) ４二金(32) ３三角成(88) ４一玉(51)"

func replay(t *testing.T, limit int, game string) *engine.State {
	t.Helper()
	s := engine.NewGame(engine.DefaultStones, limit)
	for _, text := range strings.Fields(game) {
		m, err := s.ParseMove(text)
		if err == nil {
			err = s.Apply(m)
		}
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
	}
	return s
}

func solve(t *testing.T, sv *endgame.Solver, s *engine.State) endgame.Result {
	t.Helper()
	before, ply := s.Key(), s.Ply()
	r := sv.Solve(context.Background(), s)
	if s.Key() != before || s.Ply() != ply {
		t.Fatal("Solve changed the state")
	}
	return r
}

// outcome is the value of an ended game for c, computed from the public state:
// the piece difference for a game decided by the move limit, or
// endgame.Decisive for one decided by a lost king or for want of a legal move.
func outcome(s *engine.State, c engine.Color) int {
	if s.EndReason() != engine.MoveLimitReached {
		if (s.Result() == engine.BlackWin) == (c == engine.Black) {
			return endgame.Decisive
		}
		return -endgame.Decisive
	}
	diff := 0
	for q := engine.Square(0); q < engine.NumSq; q++ {
		switch p := s.At(q); {
		case p.Kind == engine.NoPiece:
		case p.Owner == c:
			diff++
		default:
			diff--
		}
	}
	return diff
}

// brute is a plain minimax without pruning: the value for the player to move.
func brute(s *engine.State, mode endgame.Mode) int {
	if s.Result() != engine.Ongoing {
		v := outcome(s, s.Turn())
		if mode == endgame.WinLoss {
			return cmp.Compare(v, 0)
		}
		return v
	}
	best := -1000
	for _, m := range s.Legal() {
		if err := s.Apply(m); err != nil {
			panic(err)
		}
		best = max(best, -brute(s, mode))
		s.Undo()
	}
	return best
}

func verdictOf(v int) endgame.Verdict {
	switch {
	case v > 0:
		return endgame.Win
	case v < 0:
		return endgame.Loss
	}
	return endgame.Draw
}

// checkLine replays the line of r and checks that it ends the game with the
// answer of r.
func checkLine(t *testing.T, s *engine.State, mode endgame.Mode, r endgame.Result) {
	t.Helper()
	s = s.Clone()
	me := s.Turn()
	for i, m := range r.Moves {
		if err := s.Apply(m); err != nil {
			t.Fatalf("move %d of %v: %v", i, r.Moves, err)
		}
	}
	if s.Result() == engine.Ongoing {
		t.Fatalf("the line %v does not end the game", r.Moves)
	}
	v := outcome(s, me)
	if got := verdictOf(v); got != r.Verdict {
		t.Fatalf("the line %v ends in %v, want %v", r.Moves, got, r.Verdict)
	}
	want := v
	if mode == endgame.WinLoss {
		want = 0
	}
	if r.Margin != want {
		t.Fatalf("the line %v ends with margin %d, got %d", r.Moves, want, r.Margin)
	}
}

// The expected values are worked out by hand.
func TestSmallPositions(t *testing.T) {
	for _, c := range []struct {
		name    string
		limit   int
		game    string
		verdict endgame.Verdict
		margin  int
		plies   int
	}{
		// Black takes the bishop on 22: 20 pieces against 19.
		{"take the bishop on the last move", 3, "７六歩(77) ３四歩(33)", endgame.Win, 1, 1},
		// The first move of each side can neither take nor flip a piece.
		{"the first two moves", 2, "", endgame.Draw, 0, 2},
		// The stone on 97 flips the bishop on 88 against the silver on 79: from 19
		// pieces against 20 to 21 against 19.
		{"drop a stone", 5, "７六歩(77) ３四歩(33) ９六歩(97) ８八角(22)", endgame.Win, 2, 1},
		// The line of mate3 takes the king.
		{"take the king within 3 plies", 11, mate3, endgame.Win, endgame.Decisive, 3},
		// The game is over: white, to move, has 19 pieces against 20.
		{"game over", 3, "７六歩(77) ３四歩(33) ２二角(88)", endgame.Loss, -1, 0},
	} {
		for name, mode := range modes {
			t.Run(c.name+"/"+name, func(t *testing.T) {
				s := replay(t, c.limit, c.game)
				r := solve(t, &endgame.Solver{Mode: mode}, s)
				margin := c.margin
				if mode == endgame.WinLoss {
					margin = 0
				}
				if r.Verdict != c.verdict || r.Margin != margin || len(r.Moves) != c.plies {
					t.Fatalf("got %v %d %v, want %v %d in %d plies", r.Verdict, r.Margin, r.Moves, c.verdict, margin, c.plies)
				}
				checkLine(t, s, mode, r)
			})
		}
	}
}

// A game that ended by a lost king, here on the move that reaches the move
// limit, is decisive whatever the pieces.
func TestKingLost(t *testing.T) {
	s := replay(t, 11, mate3)
	for _, m := range solve(t, &endgame.Solver{}, s).Moves {
		if err := s.Apply(m); err != nil {
			t.Fatal(err)
		}
	}
	if s.EndReason() != engine.KingLost {
		t.Fatalf("reason %v", s.EndReason())
	}
	for name, mode := range modes {
		margin := -endgame.Decisive
		if mode == endgame.WinLoss {
			margin = 0
		}
		r := solve(t, &endgame.Solver{Mode: mode}, s)
		if r.Verdict != endgame.Loss || r.Margin != margin || r.Moves != nil {
			t.Errorf("%s: got %v %d %v, want a loss with margin %d", name, r.Verdict, r.Margin, r.Moves, margin)
		}
	}
}

// endPosition plays random moves until plies are left before the move limit. It
// returns nil if the game ends earlier.
func endPosition(t *testing.T, seed, limit, plies int) *engine.State {
	t.Helper()
	rng := rand.New(rand.NewSource(int64(seed)))
	s := engine.NewGame(engine.DefaultStones, limit)
	for s.Result() == engine.Ongoing && s.Ply() < limit-plies {
		moves := s.Legal()
		if err := s.Apply(moves[rng.Intn(len(moves))]); err != nil {
			t.Fatal(err)
		}
	}
	if s.Result() != engine.Ongoing {
		return nil
	}
	return s
}

// Compare with the plain search on positions from random games, and replay the
// lines.
func TestMatchesBruteForce(t *testing.T) {
	compared, drops, decisive := 0, 0, 0
	verdicts := map[endgame.Verdict]int{}
	for seed := range 60 {
		// 1 to 3 plies before the limit; the plain search of more is too slow.
		plies := 1 + seed%3
		s := endPosition(t, seed, 30+seed/3%3*20, plies)
		if s == nil {
			continue
		}
		compared++
		for name, mode := range modes {
			r := solve(t, &endgame.Solver{Mode: mode}, s)
			want := brute(s.Clone(), mode)
			margin := want
			if mode == endgame.WinLoss {
				margin = 0
			}
			if r.Verdict != verdictOf(want) || r.Margin != margin {
				t.Fatalf("seed %d, %s: got %v %d, want %v %d", seed, name, r.Verdict, r.Margin, verdictOf(want), margin)
			}
			checkLine(t, s, mode, r)
			verdicts[r.Verdict]++
			if slices.ContainsFunc(r.Moves, engine.Move.IsDrop) {
				drops++
			}
			if r.Margin == endgame.Decisive || r.Margin == -endgame.Decisive {
				decisive++
			}
		}
	}
	if compared < 20 || verdicts[endgame.Win] == 0 || verdicts[endgame.Loss] == 0 || verdicts[endgame.Draw] == 0 || drops == 0 || decisive == 0 {
		t.Errorf("weak sample: %d positions, verdicts %v, %d lines with drops, %d decisive", compared, verdicts, drops, decisive)
	}
}

// Cutoffs below the second ply appear only from 4 plies on. The plain search is
// run once: the win/loss value is the sign of the best margin.
func TestMatchesBruteForceFourPlies(t *testing.T) {
	s := endPosition(t, 12, 100, 4)
	if s == nil {
		t.Fatal("the game ended early")
	}
	want := brute(s.Clone(), endgame.MaxMargin)
	for name, mode := range modes {
		r := solve(t, &endgame.Solver{Mode: mode}, s)
		margin := want
		if mode == endgame.WinLoss {
			margin = 0
		}
		if r.Verdict != verdictOf(want) || r.Margin != margin {
			t.Fatalf("%s: got %v %d, want %v %d", name, r.Verdict, r.Margin, verdictOf(want), margin)
		}
		checkLine(t, s, mode, r)
		if len(r.Moves) != 4 {
			t.Errorf("%s: the line %v does not reach the fourth ply", name, r.Moves)
		}
	}
}

func TestUnknown(t *testing.T) {
	unknown := func(t *testing.T, r endgame.Result, nodes int) {
		t.Helper()
		if r.Verdict != endgame.Unknown || r.Margin != 0 || r.Moves != nil || r.Nodes != nodes {
			t.Errorf("got %v %d %v after %d nodes, want unknown after %d", r.Verdict, r.Margin, r.Moves, r.Nodes, nodes)
		}
	}
	const game = "７六歩(77) ３四歩(33)"

	t.Run("too many plies left", func(t *testing.T) {
		unknown(t, solve(t, &endgame.Solver{}, replay(t, 2+endgame.DefaultMaxPlies+1, game)), 0)
		unknown(t, solve(t, &endgame.Solver{MaxPlies: 2}, replay(t, 5, game)), 0)
		if r := solve(t, &endgame.Solver{MaxPlies: 2}, replay(t, 4, game)); r.Verdict == endgame.Unknown {
			t.Errorf("2 plies left with MaxPlies 2: got unknown")
		}
	})
	t.Run("default plies", func(t *testing.T) {
		// The search starts: it stops at the node limit, not before.
		s := replay(t, 2+endgame.DefaultMaxPlies, game)
		unknown(t, solve(t, &endgame.Solver{MaxNodes: 10}, s), 10)
	})
	t.Run("node limit", func(t *testing.T) {
		s := replay(t, 5, game)
		full := solve(t, &endgame.Solver{}, s)
		for _, limit := range []int{1, full.Nodes - 1} {
			unknown(t, solve(t, &endgame.Solver{MaxNodes: limit}, s), limit)
		}
		if r := solve(t, &endgame.Solver{MaxNodes: full.Nodes}, s); r.Verdict != full.Verdict {
			t.Errorf("limit %d: got %v, want %v", full.Nodes, r.Verdict, full.Verdict)
		}
	})
	t.Run("canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		unknown(t, (&endgame.Solver{}).Solve(ctx, replay(t, 5, game)), 0)
	})
}

func TestVerdictString(t *testing.T) {
	for v, want := range map[endgame.Verdict]string{
		endgame.Unknown: "unknown", endgame.Win: "win", endgame.Draw: "draw", endgame.Loss: "loss",
	} {
		if got := v.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
