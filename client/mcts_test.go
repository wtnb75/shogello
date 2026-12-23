package client

import (
	"context"
	"math"
	"math/rand"
	"slices"
	"testing"
	"time"

	"shogello/engine"
)

func mctsWith(seed int64, playouts int) *MCTSAgent {
	a := NewMCTSAgent(seed)
	a.MaxPlayouts = playouts
	return a
}

func TestMCTSTakesTheKing(t *testing.T) {
	var captures, flips int
	for _, s := range positions(40, engine.DefaultMoveLimit) {
		wins := s.WinningMoves()
		if wins == nil {
			continue
		}
		m := mustChoose(t, context.Background(), mctsWith(1, 1), s)
		if !slices.Contains(wins, m) {
			t.Fatalf("ply %d: chose %+v, the winning moves are %+v", s.Ply(), m, wins)
		}
		if s.At(m.To).Kind == engine.King {
			captures++
		} else {
			flips++
		}
	}
	if captures == 0 || flips == 0 {
		t.Errorf("captures %d, flips %d: want both kinds", captures, flips)
	}
}

func TestPlayoutMoveTakesTheKing(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	var tried int
	for _, s := range positions(10, engine.DefaultMoveLimit) {
		wins := s.WinningMoves()
		if wins == nil {
			continue
		}
		tried++
		for range 10 {
			if m := playoutMove(s, rng); !slices.Contains(wins, m) {
				t.Fatalf("ply %d: playout chose %+v, the winning moves are %+v", s.Ply(), m, wins)
			}
		}
	}
	if tried == 0 {
		t.Error("no position with a winning move")
	}
}

// The move that reaches the move limit wins by the number of pieces.
func TestPlayoutMoveWinsAtTheMoveLimit(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	var tried int
	for _, s := range positions(200, 12) {
		if s.Ply() != s.MoveLimit()-1 || s.WinningMoves() != nil {
			continue
		}
		var wins []engine.Move
		legal := s.Legal()
		for _, m := range legal {
			mustApply(t, s, m)
			if s.Result() == winResult(s.Turn().Opp()) {
				wins = append(wins, m)
			}
			s.Undo()
		}
		if len(wins) == 0 || len(wins) == len(legal) {
			continue
		}
		tried++
		for range 10 {
			if m := playoutMove(s, rng); !slices.Contains(wins, m) {
				t.Fatalf("playout chose %+v, the winning moves are %+v", m, wins)
			}
		}
	}
	if tried == 0 {
		t.Error("no position where only some moves win at the limit")
	}
}

// A node whose player can take the king is a win for that player: the search
// does not give the opponent such a node if it can help it.
func TestMCTSAvoidsExposingTheKing(t *testing.T) {
	var tried int
	for _, s := range positions(20, engine.DefaultMoveLimit) {
		if tried == 5 {
			break
		}
		if s.WinningMoves() != nil {
			continue
		}
		me := s.Turn()
		var safe []engine.Move
		legal := s.Legal()
		for _, m := range legal {
			mustApply(t, s, m)
			if !s.KingThreatened(me) {
				safe = append(safe, m)
			}
			s.Undo()
		}
		// Only positions where a random move is likely to lose at once.
		if len(safe) == 0 || len(safe)*2 > len(legal) {
			continue
		}
		tried++
		if m := mustChoose(t, context.Background(), mctsWith(1, 4*len(legal)+100), s); !slices.Contains(safe, m) {
			t.Errorf("ply %d: chose %+v, which loses the king; %d of %d moves are safe", s.Ply(), m, len(safe), len(legal))
		}
	}
	if tried == 0 {
		t.Error("no position with a threat to answer")
	}
}

func TestMCTSSameSeedSameMove(t *testing.T) {
	all := positions(2, engine.DefaultMoveLimit)
	var differ int
	for i := 0; i < len(all); i += 9 {
		s := all[i]
		if s.WinningMoves() != nil {
			continue
		}
		first := mustChoose(t, context.Background(), mctsWith(3, 50), s)
		if second := mustChoose(t, context.Background(), mctsWith(3, 50), s); first != second {
			t.Errorf("ply %d: %+v then %+v", s.Ply(), first, second)
		}
		if mustChoose(t, context.Background(), mctsWith(4, 50), s) != first {
			differ++
		}
	}
	if differ == 0 {
		t.Error("the seed makes no difference")
	}
}

func TestMCTSReturnsALegalMoveWhenTheTimeIsUp(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	mustChoose(t, cancelled, NewMCTSAgent(1), s)

	// The time ends at various points, also in the middle of a playout.
	for _, limit := range []int{1, 2, 5, 40, 300} {
		mustChoose(t, &countingContext{Context: context.Background(), limit: limit}, NewMCTSAgent(1), s)
	}

	// With a deadline and without a limit of its own the search goes on until then.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	mustChoose(t, ctx, NewMCTSAgent(1), s)
	took := time.Since(start)
	if ctx.Err() == nil {
		t.Errorf("returned after %v, before the deadline", took)
	}
	if took > 3*time.Second { // generous for a loaded CI runner with -race
		t.Errorf("took %v", took)
	}
}

func TestMCTSPlayoutLimit(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, 8) // short playouts
	// calls counts how often a search without a time limit looks at ctx.
	calls := func(playouts int) int {
		c := &countingContext{Context: context.Background(), limit: 1 << 30}
		mustChoose(t, c, mctsWith(1, playouts), s)
		return c.calls
	}
	def := calls(DefaultPlayouts)
	if got := calls(0); got != def {
		t.Errorf("without a deadline: %d calls, want the %d of the default limit", got, def)
	}
	if fewer := calls(10); fewer >= def {
		t.Errorf("10 playouts: %d calls, the default limit takes %d", fewer, def)
	}

	// A limit of its own also holds when there is a deadline.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	mustChoose(t, ctx, mctsWith(1, 10), s)
	if ctx.Err() != nil {
		t.Error("10 playouts took until the deadline")
	}
}

func TestMCTSBeatsRandom(t *testing.T) {
	sum, err := Match(mctsWith(1, 50), NewRandomAgent(2), 6, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Score() < 0.8 {
		t.Errorf("score %.2f (%+v), want at least 0.8", sum.Score(), sum)
	}
}

// The constant weighs exploration against the win rate in the choice of a child.
func TestMCTSExploration(t *testing.T) {
	good := &mctsNode{visits: 90, score: 81}
	rare := &mctsNode{visits: 10, score: 2}
	root := &mctsNode{visits: 100, children: []*mctsNode{good, rare}}
	if got := root.selectChild(0.01); got != good {
		t.Errorf("c=0.01 chose the child with %d visits, want the one with the best win rate", got.visits)
	}
	if got := root.selectChild(100); got != rare {
		t.Errorf("c=100 chose the child with %d visits, want the rarely visited one", got.visits)
	}
	for _, s := range positions(3, engine.DefaultMoveLimit)[:6] {
		unset := mctsWith(1, 200)
		set := mctsWith(1, 200)
		set.Exploration = math.Sqrt2
		a, b := mustChoose(t, context.Background(), unset, s), mustChoose(t, context.Background(), set, s)
		if a != b {
			t.Fatalf("ply %d: the default chose %+v, sqrt 2 chose %+v", s.Ply(), a, b)
		}
	}
}
