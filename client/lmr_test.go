package client

import (
	"context"
	"testing"

	"shogello/engine"
)

func newSearch(s *engine.State, f SearchFeatures) *alphaBeta {
	return &alphaBeta{
		ctx: context.Background(), state: s.Clone(),
		weights: NewAlphaBetaAgent(1).Weights, root: s.Ply(), features: f,
	}
}

func TestReducibleMoves(t *testing.T) {
	var reduced, drops, captures, flips int
	for _, s := range positions(4, engine.DefaultMoveLimit) {
		on, off := newSearch(s, SearchFeatures{LMR: true}), newSearch(s, SearchFeatures{})
		for _, m := range s.Legal() {
			want := false
			switch {
			case m.IsDrop():
				drops++
			case s.At(m.To).Kind != engine.NoPiece:
				captures++
			case s.FlipCount(m) > 0:
				flips++
			default:
				want = true
				reduced++
			}
			if got := on.reducible(m, 3, 4); got != want {
				t.Fatalf("ply %d, %+v: reducible = %v, want %v", s.Ply(), m, got, want)
			}
			if on.reducible(m, 2, 4) || on.reducible(m, 3, 3) || off.reducible(m, 3, 4) {
				t.Fatalf("ply %d, %+v: reducible too early, too shallow or with LMR off", s.Ply(), m)
			}
		}
	}
	if reduced == 0 || drops == 0 || captures == 0 || flips == 0 {
		t.Errorf("reducible %d, drops %d, captures %d, flips %d: want all", reduced, drops, captures, flips)
	}
}

// A reduced search that finds the move better than alpha is not the answer.
func TestLMRSearchesAgain(t *testing.T) {
	const depth, lo, hi = 3, -winScore - 1, winScore + 1
	for _, s := range valuePositions() {
		for _, m := range s.Legal() {
			after := func(reducible bool) int {
				a := newSearch(s, SearchFeatures{})
				mustPlay(a.state, m)
				return a.after(depth, lo, hi, false, reducible)
			}
			if got, want := after(true), after(false); got != want {
				t.Fatalf("ply %d, %+v: value %d, want %d", s.Ply(), m, got, want)
			}
		}
	}
}

// A move that threatens the king is searched to the full depth: asked whether it
// is better than a value nothing reaches, it takes as many nodes either way.
func TestLMRDoesNotReduceThreats(t *testing.T) {
	var threats, quiet int
	for _, s := range positions(12, engine.DefaultMoveLimit) {
		if threats >= 5 && quiet >= 5 {
			break
		}
		for _, m := range s.Legal() {
			next := s.Clone()
			mustPlay(next, m)
			if next.Result() != engine.Ongoing || next.KingThreatened(next.Turn().Opp()) {
				continue
			}
			threatens := next.KingThreatened(next.Turn())
			if (threatens && threats >= 5) || (!threatens && quiet >= 5) {
				continue
			}
			nodes := func(reducible bool) int {
				c := &countingContext{Context: context.Background(), limit: 1 << 30}
				a := newSearch(s, SearchFeatures{})
				a.ctx = c
				mustPlay(a.state, m)
				a.after(3, winScore, winScore+1, false, reducible)
				return c.calls
			}
			if threatens {
				threats++
				if got, want := nodes(true), nodes(false); got != want {
					t.Errorf("ply %d, %+v: %d nodes, want %d", s.Ply(), m, got, want)
				}
			} else {
				quiet++
				if got, full := nodes(true), nodes(false); got >= full {
					t.Errorf("ply %d, %+v: %d nodes, want fewer than %d", s.Ply(), m, got, full)
				}
			}
		}
	}
	if threats == 0 || quiet == 0 {
		t.Errorf("threats %d, quiet moves %d: want both", threats, quiet)
	}
}
