package client

import (
	"context"
	"math/rand"
	"slices"
	"testing"
	"time"

	"shogello/engine"
)

// positions returns the positions of random games, each with its own history.
func positions(games, moveLimit int) []*engine.State {
	var all []*engine.State
	for g := range games {
		rng := rand.New(rand.NewSource(int64(g + 1)))
		s := engine.NewGame(engine.DefaultStones, moveLimit)
		for s.Result() == engine.Ongoing {
			all = append(all, s.Clone())
			legal := s.Legal()
			if err := s.Apply(legal[rng.Intn(len(legal))]); err != nil {
				panic(err)
			}
		}
	}
	return all
}

func sameBoard(a, b *engine.State) bool {
	for q := engine.Square(0); q < engine.NumSq; q++ {
		if a.At(q) != b.At(q) {
			return false
		}
	}
	return a.Turn() == b.Turn() && a.Ply() == b.Ply() && a.Result() == b.Result() &&
		a.Stones(engine.Black) == b.Stones(engine.Black) && a.Stones(engine.White) == b.Stones(engine.White)
}

func mustChoose(t *testing.T, ctx context.Context, a Agent, s *engine.State) engine.Move {
	t.Helper()
	before := s.Clone()
	legal := s.Legal()
	m, err := a.Choose(ctx, s, slices.Clone(legal))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(legal, m) {
		t.Fatalf("ply %d: illegal move %+v", s.Ply(), m)
	}
	if !sameBoard(s, before) {
		t.Fatalf("ply %d: the state changed", s.Ply())
	}
	return m
}

func TestAlphaBetaTakesTheKing(t *testing.T) {
	var captures, flips int
	for _, s := range positions(40, engine.DefaultMoveLimit) {
		wins := s.WinningMoves()
		if wins == nil {
			continue
		}
		m := mustChoose(t, context.Background(), NewAlphaBetaAgent(1), s)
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

// countingContext is done after Err has been asked limit times, so that a search
// is interrupted at the same point every time.
type countingContext struct {
	context.Context
	calls, limit int
}

func (c *countingContext) Err() error {
	c.calls++
	if c.calls > c.limit {
		return context.DeadlineExceeded
	}
	return nil
}

func TestAlphaBetaKeepsTheBestMoveWhenInterrupted(t *testing.T) {
	agent := func(depth int) *AlphaBetaAgent {
		a := NewAlphaBetaAgent(7)
		a.MaxDepth = depth
		return a
	}
	all := positions(2, engine.DefaultMoveLimit)
	var deeper, tried int
	for i := 0; i < len(all); i += 7 {
		s := all[i]
		if s.WinningMoves() != nil {
			continue
		}
		tried++
		count := &countingContext{Context: context.Background(), limit: 1 << 30}
		want := mustChoose(t, count, agent(2), s)
		// The time ends right after depth 2 is complete.
		got := mustChoose(t, &countingContext{Context: context.Background(), limit: count.calls}, agent(3), s)
		if got != want {
			t.Errorf("ply %d: got %+v, depth 2 chose %+v", s.Ply(), got, want)
		}
		if none := mustChoose(t, &countingContext{Context: context.Background()}, agent(3), s); none != want {
			deeper++
		}
	}
	if tried == 0 || deeper == 0 {
		t.Errorf("tried %d, searching made a difference in %d", tried, deeper)
	}
}

// A depth that the time cuts short keeps what it has found: the move is never
// worse than the one of the depth before, and only gets better with more time.
// The positions are lost ones, where the 0 of an aborted search would look best.
func TestAlphaBetaInterruptedInsideADepth(t *testing.T) {
	agent := func(depth int) *AlphaBetaAgent {
		a := NewAlphaBetaAgent(7) // a new one each time: the same order of moves
		a.MaxDepth = depth
		return a
	}
	var tried, better int
	for _, s := range positions(4, engine.DefaultMoveLimit) {
		if tried == 4 {
			break
		}
		if s.WinningMoves() != nil || s.MoveLimit()-s.Ply() < 2 {
			continue
		}
		worth := make(map[engine.Move]int) // value of each move at depth 2
		value := -winScore
		for _, m := range s.Legal() {
			c := s.Clone()
			mustApply(t, c, m)
			worth[m] = -plainValue(agent(2), c, 1, 1)
			value = max(value, worth[m])
		}
		if value >= 0 || value < -provenScore {
			continue
		}
		first := &countingContext{Context: context.Background(), limit: 1 << 30}
		before := mustChoose(t, first, agent(1), s)
		if worth[before] == value {
			continue // nothing for depth 2 to improve
		}
		both := &countingContext{Context: context.Background(), limit: 1 << 30}
		mustChoose(t, both, agent(2), s)
		tried++

		last := worth[before]
		step := max(1, (both.calls-first.calls)/40)
		for limit := first.calls; limit < both.calls; limit += step {
			m := mustChoose(t, &countingContext{Context: context.Background(), limit: limit}, agent(2), s)
			if worth[m] < last {
				t.Errorf("ply %d, limit %d: move %+v is worth %d, less than %d before", s.Ply(), limit, m, worth[m], last)
				break
			}
			last = worth[m]
			if worth[m] > worth[before] {
				better++
			}
		}
	}
	if tried == 0 || better == 0 {
		t.Errorf("tried %d positions, %d interruptions gave a better move", tried, better)
	}
}

func TestAlphaBetaStopsAtTheDeadline(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	mustChoose(t, cancelled, NewAlphaBetaAgent(1), s)

	// Without a depth limit of its own the search goes on until the deadline.
	for _, depth := range []int{0, 50} {
		a := NewAlphaBetaAgent(1)
		a.MaxDepth = depth
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		start := time.Now()
		mustChoose(t, ctx, a, s)
		took := time.Since(start)
		if ctx.Err() == nil {
			t.Errorf("depth %d: returned after %v, before the deadline", depth, took)
		}
		if took > 3*time.Second { // generous for a loaded CI runner with -race
			t.Errorf("depth %d: took %v", depth, took)
		}
		cancel()
	}
}

func TestAlphaBetaDepthLimit(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	// nodes counts how often a search without a time limit looks at ctx.
	nodes := func(depth int) int {
		a := NewAlphaBetaAgent(1)
		a.MaxDepth = depth
		c := &countingContext{Context: context.Background(), limit: 1 << 30}
		mustChoose(t, c, a, s)
		return c.calls
	}
	if DefaultSearchDepth != 4 {
		t.Errorf("DefaultSearchDepth = %d, want 4", DefaultSearchDepth)
	}
	got := nodes(0)
	if want := nodes(4); got != want {
		t.Errorf("without a deadline: %d nodes, want the %d of depth 4", got, want)
	}
	if shallow := nodes(3); got <= shallow {
		t.Errorf("without a deadline: %d nodes, want more than the %d of depth 3", got, shallow)
	}

	a := NewAlphaBetaAgent(1)
	a.MaxDepth = 1
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	start := time.Now()
	mustChoose(t, ctx, a, s)
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("MaxDepth 1 with a deadline: took %v", took)
	}
}

// plainValue is the value of s by negamax without pruning or move ordering.
func plainValue(a *AlphaBetaAgent, s *engine.State, depth, dist int) int {
	if s.Result() != engine.Ongoing {
		return terminalScore(s, dist)
	}
	if s.KingThreatened(s.Turn().Opp()) {
		return winScore - (dist + 1)
	}
	if depth == 0 {
		return a.Weights.evaluate(s)
	}
	best := -winScore - 1
	for _, m := range s.Legal() {
		if err := s.Apply(m); err != nil {
			panic(err)
		}
		best = max(best, -plainValue(a, s, depth-1, dist+1))
		s.Undo()
	}
	return best
}

func TestAlphaBetaMatchesPlainSearch(t *testing.T) {
	a := NewAlphaBetaAgent(1)
	// A short move limit reaches the end of the game inside the search.
	var all []*engine.State
	for _, limit := range []int{7, engine.DefaultMoveLimit} {
		p := positions(4, limit)
		for i := 0; i < len(p); i += len(p)/8 + 1 {
			all = append(all, p[i])
		}
	}
	for _, s := range all {
		if s.WinningMoves() != nil {
			continue
		}
		depth := min(2, s.MoveLimit()-s.Ply())
		a.MaxDepth = depth
		m, value := a.search(context.Background(), s.Clone(), s.Legal())
		want := plainValue(a, s.Clone(), depth, 0)
		// A proven result ends the deepening early, with the same value.
		if value != want {
			t.Errorf("ply %d: value %d, want %d", s.Ply(), value, want)
		}
		c := s.Clone()
		mustApply(t, c, m)
		if got := -plainValue(a, c, depth-1, 1); got != want {
			t.Errorf("ply %d: move %+v is worth %d, want %d", s.Ply(), m, got, want)
		}
	}
}

func TestAlphaBetaSameSeedSameGame(t *testing.T) {
	play := func() []string {
		a, b := NewAlphaBetaAgent(3), NewRandomAgent(4)
		a.MaxDepth = 1
		res, err := Play(a, b, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return res.Moves
	}
	if first, second := play(), play(); !slices.Equal(first, second) {
		t.Errorf("games differ:\n%v\n%v", first, second)
	}
}

func TestAlphaBetaBeatsGreedy(t *testing.T) {
	a := NewAlphaBetaAgent(1)
	a.MaxDepth = 2
	sum, err := Match(a, NewGreedyAgent(2), 10, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Score() < 0.6 {
		t.Errorf("score %.2f (%+v), want at least 0.6", sum.Score(), sum)
	}
}
