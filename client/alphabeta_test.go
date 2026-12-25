package client

import (
	"context"
	"math/rand"
	"slices"
	"strings"
	"sync"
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
	if DefaultSearchDepth != 5 {
		t.Errorf("DefaultSearchDepth = %d, want 5", DefaultSearchDepth)
	}
	got := nodes(0)
	if want := nodes(5); got != want {
		t.Errorf("without a deadline: %d nodes, want the %d of depth 5", got, want)
	}
	if shallow := nodes(4); got <= shallow {
		t.Errorf("without a deadline: %d nodes, want more than the %d of depth 4", got, shallow)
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

func TestEvaluateKingGuards(t *testing.T) {
	for _, tc := range []struct {
		name, position string
		black          int // black's guards minus white's
	}{
		{"own pieces next to the king", "4k4/9/9/9/9/9/9/3GG4/4K4 b 0 0 0 100", 2},
		{"two squares away", "4k4/9/9/9/9/9/2GGG4/9/4K4 b 0 0 0 100", 0},
		{"all eight squares", "4k4/9/9/9/9/9/3GGG3/3GKG3/3GGG3 b 0 0 0 100", 8},
		{"corner, stones count, opponent pieces do not", "kP7/po7/9/9/9/9/9/7G1/7GK b 0 0 0 100", 0},
		{"corner", "k8/9/9/9/9/9/9/7G1/7GK b 0 0 0 100", 2},
		{"no wrap to the next rank", "4k4/9/9/9/9/9/9/8K/G8 b 0 0 0 100", 0},
	} {
		for _, turn := range []string{"b", "w"} {
			s, err := engine.ParsePosition(strings.Replace(tc.position, " b ", " "+turn+" ", 1))
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			want := 7 * tc.black
			if turn == "w" {
				want = -want
			}
			if got := (EvalWeights{Guard: 7}).evaluate(s); got != want {
				t.Errorf("%s, %s to move: value %d, want %d", tc.name, turn, got, want)
			}
			if got := (EvalWeights{}).evaluate(s); got != 0 {
				t.Errorf("%s, %s to move: value %d without weights, want 0", tc.name, turn, got)
			}
		}
	}
}

// orderByApplying is the move order defined by playing each move: those that
// take a piece first, then by the piece difference after the move.
func orderByApplying(t *testing.T, s *engine.State, moves []engine.Move) {
	t.Helper()
	me := s.Turn()
	rank := make(map[engine.Move]int, len(moves))
	for _, m := range moves {
		r := 0
		if s.At(m.To).Kind != engine.NoPiece {
			r = 4 * engine.NumSq
		}
		mustApply(t, s, m)
		rank[m] = r + pieceDiff(s, me)
		s.Undo()
	}
	slices.SortStableFunc(moves, func(a, b engine.Move) int { return rank[b] - rank[a] })
}

// order must keep the order of orderByApplying, so that the same seed plays the
// same moves.
func TestAlphaBetaOrderMatchesApplying(t *testing.T) {
	// Equal moves keep their input order, and the root passes shuffled moves.
	rng := rand.New(rand.NewSource(1))
	for _, s := range positions(10, engine.DefaultMoveLimit) {
		got := s.Legal()
		rng.Shuffle(len(got), func(i, j int) { got[i], got[j] = got[j], got[i] })
		want := slices.Clone(got)
		(&alphaBeta{state: s}).order(got)
		orderByApplying(t, s, want)
		if !slices.Equal(got, want) {
			t.Fatalf("%q: order %v, want %v", s.Position(), got, want)
		}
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
		if a.Features.Quiescence {
			return plainQuiescence(a, s, quiescencePlies, dist)
		}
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

// valuePositions are positions without a winning move. A short move limit
// reaches the end of the game inside the search.
func valuePositions() []*engine.State {
	var all []*engine.State
	for _, limit := range []int{7, engine.DefaultMoveLimit} {
		p := positions(4, limit)
		for i := 0; i < len(p); i += len(p)/8 + 1 {
			if p[i].WinningMoves() == nil {
				all = append(all, p[i])
			}
		}
	}
	return all
}

// searchAll searches valuePositions to depth with the features f, and returns
// the moves, their values and the number of nodes of all the searches.
func searchAll(f SearchFeatures, depth int) (moves []engine.Move, values []int, nodes int) {
	for _, s := range valuePositions() {
		a := NewAlphaBetaAgent(1)
		a.MaxDepth, a.Features = depth, f
		c := &countingContext{Context: context.Background(), limit: 1 << 30}
		m, v := a.search(c, s, s.Legal())
		moves, values = append(moves, m), append(values, v)
		nodes += c.calls
	}
	return moves, values, nodes
}

func TestAlphaBetaKillerKeepsTheValue(t *testing.T) {
	wantMoves, want, plain := searchAll(SearchFeatures{}, 3)
	gotMoves, got, ordered := searchAll(SearchFeatures{Killer: true}, 3)
	if !slices.Equal(gotMoves, wantMoves) {
		t.Errorf("moves %v, want %v", gotMoves, wantMoves)
	}
	if !slices.Equal(got, want) {
		t.Errorf("values %v, want %v", got, want)
	}
	if ordered >= plain {
		t.Errorf("%d nodes, want fewer than %d", ordered, plain)
	}
}

func TestAlphaBetaTTKeepsTheValue(t *testing.T) {
	for _, depth := range []int{3, 4} {
		wantMoves, want, plain := searchAll(SearchFeatures{Killer: true}, depth)
		gotMoves, got, stored := searchAll(SearchFeatures{Killer: true, TT: true}, depth)
		if !slices.Equal(gotMoves, wantMoves) {
			t.Errorf("depth %d: moves %v, want %v", depth, gotMoves, wantMoves)
		}
		if !slices.Equal(got, want) {
			t.Errorf("depth %d: values %v, want %v", depth, got, want)
		}
		// Few positions of the same remaining depth are reached by two move
		// orders below depth 4, so a saving is only expected from there on.
		if depth == 4 && stored >= plain {
			t.Errorf("depth %d: %d nodes, want fewer than %d", depth, stored, plain)
		}
	}
}

func TestAlphaBetaPVSKeepsTheValue(t *testing.T) {
	for _, depth := range []int{3, 4} {
		wantMoves, want, _ := searchAll(SearchFeatures{Killer: true, TT: true}, depth)
		gotMoves, got, _ := searchAll(SearchFeatures{Killer: true, TT: true, PVS: true}, depth)
		if !slices.Equal(gotMoves, wantMoves) {
			t.Errorf("depth %d: moves %v, want %v", depth, gotMoves, wantMoves)
		}
		if !slices.Equal(got, want) {
			t.Errorf("depth %d: values %v, want %v", depth, got, want)
		}
	}
}

// LMR may change values, but not miss that a move takes the king or lets it be
// taken: neither depends on how deep the move is searched.
func TestAlphaBetaLMRKeepsTheKing(t *testing.T) {
	var unsafe, winning int
	all := positions(12, engine.DefaultMoveLimit)
	for i := 0; i < len(all); i += 5 {
		s := all[i]
		a := NewAlphaBetaAgent(1)
		a.MaxDepth, a.Features.LMR = 4, true
		if wins := s.WinningMoves(); wins != nil {
			winning++
			if m := mustChoose(t, context.Background(), a, s); !slices.Contains(wins, m) {
				t.Errorf("ply %d: chose %+v, the winning moves are %+v", s.Ply(), m, wins)
			}
			continue
		}
		legal := s.Legal()
		safe := keepingTheKing(s, legal)
		if len(safe) == len(legal) {
			continue
		}
		unsafe++
		if m := mustChoose(t, context.Background(), a, s); !slices.Contains(safe, m) {
			t.Errorf("ply %d: chose %+v, which lets the king be taken", s.Ply(), m)
		}
	}
	if unsafe == 0 || winning == 0 {
		t.Errorf("positions with unsafe moves %d, with winning moves %d: want both", unsafe, winning)
	}
}

func TestAlphaBetaLMRSearchesLess(t *testing.T) {
	features := SearchFeatures{Killer: true, TT: true, PVS: true}
	_, _, full := searchAll(features, 4)
	features.LMR = true
	_, _, reduced := searchAll(features, 4)
	if reduced >= full {
		t.Errorf("%d nodes, want fewer than %d", reduced, full)
	}
}

// An interrupted search leaves nothing wrong in the table: a search that goes on
// with the same table finds the right value.
func TestAlphaBetaTTInterrupted(t *testing.T) {
	a := NewAlphaBetaAgent(1)
	a.Features.Quiescence = false // about the table; the plain search would take long
	var interrupted int
	for _, s := range valuePositions() {
		if s.MoveLimit()-s.Ply() < 3 {
			continue
		}
		want := plainValue(a, s.Clone(), 3, 0)
		for _, limit := range []int{2, 10, 100, 1000} {
			ab := &alphaBeta{
				ctx:     &countingContext{Context: context.Background(), limit: limit},
				state:   s.Clone(),
				weights: a.Weights,
				root:    s.Ply(),

				features: SearchFeatures{TT: true, Quiescence: a.Features.Quiescence},
			}
			ab.negamax(3, -winScore-1, winScore+1)
			if !ab.aborted {
				continue
			}
			interrupted++
			ab.ctx, ab.aborted = context.Background(), false
			if got := ab.negamax(3, -winScore-1, winScore+1); got != want {
				t.Errorf("ply %d, limit %d: value %d, want %d", s.Ply(), limit, got, want)
			}
		}
	}
	if interrupted == 0 {
		t.Error("no search was interrupted")
	}
}

// The values of one search depend on the weights of its agent, so none of them
// may reach a later search.
func TestAlphaBetaTTStartsEachSearchEmpty(t *testing.T) {
	first, second := NewAlphaBetaAgent(1), NewAlphaBetaAgent(1)
	first.MaxDepth, second.MaxDepth = 3, 3
	// The values are compared with those of a plain search, which LMR changes.
	first.Features.LMR, second.Features.LMR = false, false
	first.Features.Quiescence, second.Features.Quiescence = false, false // or the plain search takes long
	second.Weights = EvalWeights{Piece: 7}
	for _, s := range valuePositions() {
		if s.MoveLimit()-s.Ply() < 3 {
			continue
		}
		first.search(context.Background(), s.Clone(), s.Legal())
		_, got := second.search(context.Background(), s.Clone(), s.Legal())
		if want := plainValue(second, s.Clone(), 3, 0); got != want {
			t.Errorf("ply %d: value %d, want %d", s.Ply(), got, want)
		}
	}
}

// Each search has its own tables (run with -race).
func TestAlphaBetaConcurrentChoose(t *testing.T) {
	a := NewAlphaBetaAgent(1)
	a.MaxDepth = 3
	all := valuePositions()
	var wg sync.WaitGroup
	for i := range 4 {
		s := all[i].Clone()
		wg.Go(func() {
			legal := s.Legal()
			m, err := a.Choose(context.Background(), s, slices.Clone(legal))
			if err != nil || !slices.Contains(legal, m) {
				t.Errorf("move %+v, error %v", m, err)
			}
		})
	}
	wg.Wait()
}

func TestAlphaBetaTinyDeadline(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	start := time.Now()
	mustChoose(t, ctx, NewAlphaBetaAgent(1), s)
	if took := time.Since(start); took > time.Second {
		t.Errorf("took %v", took)
	}
}

// A move that cut off is searched right after the captures, stone drops too
// (their From is NoSquare).
func TestAlphaBetaKillersComeAfterCaptures(t *testing.T) {
	var tried int
	for _, s := range positions(10, engine.DefaultMoveLimit) {
		ab := &alphaBeta{state: s, root: s.Ply(), features: SearchFeatures{Killer: true}}
		moves := s.Legal()
		ab.order(moves)
		captures := 0
		for captures < len(moves) && s.At(moves[captures].To).Kind != engine.NoPiece {
			captures++
		}
		drop := slices.IndexFunc(moves, engine.Move.IsDrop)
		if drop < 0 || captures == 0 || captures == len(moves)-1 {
			continue
		}
		tried++
		// The last of the other moves and a drop cut off; the drop did so last.
		last, dropped := moves[len(moves)-1], moves[drop]
		ab.cutoff(last, 2)
		ab.cutoff(dropped, 2)
		want := slices.Clone(moves[:captures])
		ab.order(moves)
		if !slices.Equal(moves[:captures], want) {
			t.Fatalf("%q: captures %v, want %v", s.Position(), moves[:captures], want)
		}
		if moves[captures] != dropped {
			t.Fatalf("%q: after the captures %v, want the killer %v", s.Position(), moves[captures], dropped)
		}
		if last != dropped && moves[captures+1] != last {
			t.Fatalf("%q: then %v, want the older killer %v", s.Position(), moves[captures+1], last)
		}
	}
	if tried == 0 {
		t.Error("no position with captures and drops")
	}
}

func TestAlphaBetaWithALargeMoveLimit(t *testing.T) {
	s := engine.NewGame(engine.DefaultStones, 1_000_000_000)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	mustChoose(t, ctx, NewAlphaBetaAgent(1), s)
}

func TestAlphaBetaMatchesPlainSearch(t *testing.T) {
	a := NewAlphaBetaAgent(1)
	for _, s := range valuePositions() {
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
