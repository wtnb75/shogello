package client

import (
	"context"
	"math"
	"slices"
	"testing"

	"shogello/engine"
)

func near(got, want float64) bool { return math.Abs(got-want) < 1e-3 }

func TestSummaryKnownValues(t *testing.T) {
	cases := []struct {
		sum                Summary
		score, lo, hi, elo float64
	}{
		{Summary{AWins: 60, BWins: 40}, 0.6, 0.5020, 0.6906, 70.437},
		{Summary{AWins: 40, BWins: 60}, 0.4, 0.3094, 0.4980, -70.437},
		// A draw is half a win.
		{Summary{AWins: 50, BWins: 30, Draws: 20}, 0.6, 0.5020, 0.6906, 70.437},
		{Summary{AWins: 50, BWins: 50}, 0.5, 0.4038, 0.5962, 0},
	}
	for _, c := range cases {
		lo, hi := c.sum.Wilson95()
		if !near(c.sum.Score(), c.score) || !near(lo, c.lo) || !near(hi, c.hi) || !near(c.sum.Elo(), c.elo) {
			t.Errorf("%+v: score %v, interval [%v, %v], elo %v; want %v, [%v, %v], %v",
				c.sum, c.sum.Score(), lo, hi, c.sum.Elo(), c.score, c.lo, c.hi, c.elo)
		}
	}
}

func TestSummaryEdgeCases(t *testing.T) {
	cases := []struct {
		name       string
		sum        Summary
		score, elo float64
	}{
		{"no games", Summary{}, 0.5, 0},
		{"all wins", Summary{AWins: 10}, 1, math.Inf(1)},
		{"all losses", Summary{BWins: 10}, 0, math.Inf(-1)},
		{"all draws", Summary{Draws: 10}, 0.5, 0},
	}
	for _, c := range cases {
		lo, hi := c.sum.Wilson95()
		elo := c.sum.Elo()
		if c.sum.Score() != c.score || elo != c.elo {
			t.Errorf("%s: score %v, elo %v; want %v, %v", c.name, c.sum.Score(), elo, c.score, c.elo)
		}
		if !(0 <= lo && lo <= c.score && c.score <= hi && hi <= 1) {
			t.Errorf("%s: bad interval [%v, %v]", c.name, lo, hi)
		}
	}
	if lo, hi := (Summary{}).Wilson95(); lo != 0 || hi != 1 {
		t.Errorf("no games: interval [%v, %v], want [0, 1]", lo, hi)
	}
}

func testSPRT(maxGames int) SPRT {
	return SPRT{Elo0: 0, Elo1: 50, Alpha: 0.05, Beta: 0.05, MaxGames: maxGames}
}

// illegalAgent loses at once in either color, so the strength gap is certain.
func TestMatchSPRTStops(t *testing.T) {
	cases := []struct {
		name     string
		a, b     Agent
		maxGames int
		verdict  Verdict
		games    int
	}{
		// Each win adds ln(p1/p0) = 0.1336 to the LLR (bound 2.944): 23 games, checked after 24.
		{"stronger", NewRandomAgent(1), illegalAgent{}, 1000, AcceptH1, 24},
		// Each loss adds -0.1542: 20 games.
		{"not stronger", illegalAgent{}, NewRandomAgent(1), 1000, AcceptH0, 20},
		{"limit", NewRandomAgent(1), illegalAgent{}, 5, Inconclusive, 5},
		{"bound reached at the odd limit", NewRandomAgent(1), illegalAgent{}, 23, AcceptH1, 23},
	}
	for _, c := range cases {
		res, err := MatchSPRT(c.a, c.b, testSPRT(c.maxGames), testOptions())
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if res.Verdict != c.verdict || res.Games() != c.games {
			t.Errorf("%s: verdict %v after %d games (LLR %v), want %v after %d",
				c.name, res.Verdict, res.Games(), res.LLR, c.verdict, c.games)
		}
	}
}

func TestSPRTBounds(t *testing.T) {
	lower, upper := testSPRT(1).Bounds()
	if !near(lower, -2.9444) || !near(upper, 2.9444) {
		t.Errorf("bounds = %v, %v", lower, upper)
	}
}

// orderAgent records its name at the first move of every game it plays as black.
type orderAgent struct {
	name  string
	inner Agent
	order *[]string
}

func (a orderAgent) Choose(ctx context.Context, s *engine.State, legal []engine.Move) (engine.Move, error) {
	if s.Ply() == 0 {
		*a.order = append(*a.order, a.name)
	}
	return a.inner.Choose(ctx, s, legal)
}

func TestMatchSPRTSwapsColors(t *testing.T) {
	var order []string
	a := orderAgent{"a", NewRandomAgent(1), &order}
	b := orderAgent{"b", NewRandomAgent(2), &order}
	res, err := MatchSPRT(a, b, testSPRT(6), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b", "a", "b", "a", "b"}; !slices.Equal(order, want) {
		t.Errorf("black players = %v, want %v (%+v)", order, want, res)
	}
}

func TestMatchSPRTRejectsBadParameters(t *testing.T) {
	bad := map[string]func(*SPRT){
		"elo1 equals elo0": func(p *SPRT) { p.Elo1 = p.Elo0 },
		"elo1 below elo0":  func(p *SPRT) { p.Elo1 = -10 },
		"NaN elo":          func(p *SPRT) { p.Elo0 = math.NaN() },
		"infinite elo":     func(p *SPRT) { p.Elo1 = math.Inf(1) },
		"huge elo":         func(p *SPRT) { p.Elo1 = 1e6 },
		"alpha zero":       func(p *SPRT) { p.Alpha = 0 },
		"alpha NaN":        func(p *SPRT) { p.Alpha = math.NaN() },
		"beta one":         func(p *SPRT) { p.Beta = 1 },
		"alpha+beta":       func(p *SPRT) { p.Alpha, p.Beta = 0.5, 0.5 },
		"no games":         func(p *SPRT) { p.MaxGames = 0 },
	}
	for name, change := range bad {
		p := testSPRT(10)
		change(&p)
		if res, err := MatchSPRT(NewRandomAgent(1), NewRandomAgent(2), p, testOptions()); err == nil || res.Games() != 0 {
			t.Errorf("%s: err = %v, games = %d; want an error and no games", name, err, res.Games())
		}
	}
}
