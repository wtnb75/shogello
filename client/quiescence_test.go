package client

import (
	"context"
	"slices"
	"testing"

	"shogello/engine"
)

func parsePosition(t *testing.T, text string) *engine.State {
	t.Helper()
	s, err := engine.ParsePosition(text)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The rook can take a pawn that a gold defends.
func TestAlphaBetaQuiescenceAvoidsTheRecapture(t *testing.T) {
	const position = "k8/4g4/4p4/9/9/9/9/4R4/8K b 0 0 0 100"
	for seed := range int64(8) {
		for _, on := range []bool{false, true} {
			s := parsePosition(t, position)
			a := NewAlphaBetaAgent(seed)
			a.MaxDepth, a.Features.Quiescence = 1, on
			m := mustChoose(t, context.Background(), a, s)
			takesPawn := !m.IsDrop() && s.At(m.To).Kind == engine.Pawn
			if takesPawn == on {
				t.Errorf("seed %d, quiescence %v: move %+v takes the pawn: %v", seed, on, m, takesPawn)
			}
		}
	}
}

// Black is mated but far ahead in pieces.
func TestAlphaBetaQuiescenceDoesNotStandPatInCheck(t *testing.T) {
	s := parsePosition(t, "k8/9/9/9/9/9/GGGG5/7g1/7gK b 0 0 0 100")
	if !s.KingThreatened(engine.Black) || s.KingThreatened(engine.White) {
		t.Fatal("want only the black king threatened")
	}
	a := NewAlphaBetaAgent(1)
	a.Features.Quiescence = true
	search := &alphaBeta{ctx: context.Background(), state: s, weights: a.Weights, features: a.Features, root: s.Ply()}
	defer search.release()
	if got, want := search.negamax(0, -winScore-1, winScore+1), -(winScore - 2); got != want {
		t.Errorf("value %d (static %d), want %d", got, a.Weights.evaluate(s), want)
	}
}

// plainQuiescence is the value of the quiescence search without pruning or move
// ordering.
func plainQuiescence(a *AlphaBetaAgent, s *engine.State, plies, dist int) int {
	if s.Result() != engine.Ongoing {
		return terminalScore(s, dist)
	}
	if s.KingThreatened(s.Turn().Opp()) {
		return winScore - (dist + 1)
	}
	if plies == 0 {
		return a.Weights.evaluate(s)
	}
	inCheck := s.KingThreatened(s.Turn())
	best := -winScore - 1
	if !inCheck {
		best = a.Weights.evaluate(s)
	}
	for _, m := range s.Legal() {
		capture := !m.IsDrop() && s.At(m.To).Kind != engine.NoPiece
		if !inCheck && !capture && s.FlipCount(m) < 3 {
			continue
		}
		mustPlay(s, m)
		best = max(best, -plainQuiescence(a, s, plies-1, dist+1))
		s.Undo()
	}
	return best
}

func TestAlphaBetaQuiescenceMatchesPlain(t *testing.T) {
	a := NewAlphaBetaAgent(1)
	a.Features.Quiescence = true
	for i, s := range valuePositions() {
		search := &alphaBeta{ctx: context.Background(), state: s, weights: a.Weights, features: a.Features, root: s.Ply()}
		got, want := search.negamax(0, -winScore-1, winScore+1), plainQuiescence(a, s, 4, 0)
		search.release()
		if got != want {
			t.Errorf("position %d %q: value %d, want %d", i, s.Position(), got, want)
		}
	}
}

// With the quiescence search on, the other features still keep the values.
func TestAlphaBetaFeaturesKeepTheValueWithQuiescence(t *testing.T) {
	_, want, _ := searchAll(SearchFeatures{Quiescence: true}, 3)
	for _, f := range []SearchFeatures{
		{Quiescence: true, Killer: true},
		{Quiescence: true, Killer: true, TT: true},
		{Quiescence: true, Killer: true, TT: true, PVS: true},
	} {
		if _, got, _ := searchAll(f, 3); !slices.Equal(got, want) {
			t.Errorf("%+v: values %v, want %v", f, got, want)
		}
	}
}
