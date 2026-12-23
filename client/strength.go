package client

import (
	"fmt"
	"math"
)

// z95 is the two-sided 95% quantile of the normal distribution.
const z95 = 1.959963984540054

// Games is the number of games counted.
func (s Summary) Games() int { return s.AWins + s.BWins + s.Draws }

// points is what agent A scored: a draw counts as half a win.
func (s Summary) points() float64 { return float64(s.AWins) + 0.5*float64(s.Draws) }

// Score is the win rate of agent A, counting a draw as half a win. It is 0.5
// when no game was played.
func (s Summary) Score() float64 {
	if s.Games() == 0 {
		return 0.5
	}
	return s.points() / float64(s.Games())
}

// Wilson95 is the 95% Wilson confidence interval of Score. It is [0, 1] when no
// game was played.
func (s Summary) Wilson95() (lo, hi float64) {
	n := float64(s.Games())
	if n == 0 {
		return 0, 1
	}
	p := s.Score()
	z2 := z95 * z95
	center := (p + z2/(2*n)) / (1 + z2/n)
	half := z95 / (1 + z2/n) * math.Sqrt(p*(1-p)/n+z2/(4*n*n))
	// Clamp away rounding errors at the ends.
	return max(0, center-half), min(1, center+half)
}

// Elo is the estimated rating difference of agent A over agent B. It is +Inf if
// A scored every point, -Inf if it scored none, and 0 when no game was played.
func (s Summary) Elo() float64 {
	p := s.Score()
	return 400 * math.Log10(p/(1-p))
}

// expectedScore is the score of a player rated elo points above the opponent.
func expectedScore(elo float64) float64 { return 1 / (1 + math.Pow(10, -elo/400)) }

// SPRT sets up a sequential probability ratio test of two Elo differences of A
// over B: elo1 (H1) against elo0 (H0). A verdict says which of the two the
// results favor; Alpha and Beta bound the error rates when the true difference
// is elo0 or below, or elo1 or above, not between them.
type SPRT struct {
	Elo0, Elo1  float64 // Elo0 < Elo1
	Alpha, Beta float64 // accepted false positive and false negative rates
	MaxGames    int     // give up without a verdict after this many games
}

// Validate reports whether the values of the test can be used. MatchSPRT calls
// it before the first game.
func (p SPRT) Validate() error {
	// The comparisons are negated so that NaN fails them.
	p0, p1 := expectedScore(p.Elo0), expectedScore(p.Elo1)
	switch {
	case !(p.Elo0 < p.Elo1):
		return fmt.Errorf("sprt: elo0 (%v) must be below elo1 (%v)", p.Elo0, p.Elo1)
	case !(p0 > 0 && p1 < 1):
		return fmt.Errorf("sprt: elo0 (%v) or elo1 (%v) is out of range", p.Elo0, p.Elo1)
	case !(p.Alpha > 0 && p.Alpha < 1 && p.Beta > 0 && p.Beta < 1 && p.Alpha+p.Beta < 1):
		return fmt.Errorf("sprt: alpha (%v) and beta (%v) must be above 0 with a sum below 1", p.Alpha, p.Beta)
	case p.MaxGames < 1:
		return fmt.Errorf("sprt: max games (%d) must be positive", p.MaxGames)
	}
	return nil
}

// Bounds are the log-likelihood ratios at which the test accepts H0 (lower) and
// H1 (upper).
func (p SPRT) Bounds() (lower, upper float64) {
	return math.Log(p.Beta / (1 - p.Alpha)), math.Log((1 - p.Beta) / p.Alpha)
}

// llr is the log-likelihood ratio of H1 over H0. It is a simplified form that
// treats a game as a Bernoulli trial and a draw as half a win and half a loss.
func (p SPRT) llr(s Summary) float64 {
	p0, p1 := expectedScore(p.Elo0), expectedScore(p.Elo1)
	won := s.points()
	lost := float64(s.Games()) - won
	return won*math.Log(p1/p0) + lost*math.Log((1-p1)/(1-p0))
}

// Verdict is the outcome of an SPRT.
type Verdict int

// Verdicts of an SPRT.
const (
	Inconclusive Verdict = iota // the game limit was reached first
	AcceptH0                    // the results favor elo0
	AcceptH1                    // the results favor elo1
)

// SPRTResult is the outcome of MatchSPRT.
type SPRTResult struct {
	Summary
	LLR     float64
	Verdict Verdict
}

// MatchSPRT plays games between a and b like Match, swapping colors every game,
// until the test reaches a verdict or MaxGames are played. It tests after each
// pair of games, so that both agents had the first move equally often, and after
// the last game.
//
// The test assumes that the games are independent. Agents that play the same
// way every time repeat one game per color, and the verdict then rests on those
// two games only.
func MatchSPRT(a, b Agent, p SPRT, opt Options) (SPRTResult, error) {
	var res SPRTResult
	if err := p.Validate(); err != nil {
		return res, err
	}
	lower, upper := p.Bounds()
	for i := 0; i < p.MaxGames; i++ {
		if err := playMatchGame(a, b, i, opt, &res.Summary); err != nil {
			return res, err
		}
		res.LLR = p.llr(res.Summary)
		if i%2 == 0 && i+1 < p.MaxGames {
			continue
		}
		switch {
		case res.LLR >= upper:
			res.Verdict = AcceptH1
			return res, nil
		case res.LLR <= lower:
			res.Verdict = AcceptH0
			return res, nil
		}
	}
	return res, nil
}
