package client

import (
	"context"
	"testing"
)

func TestEntrySettles(t *testing.T) {
	const depth, alpha, beta = 3, 10, 20
	for _, tc := range []struct {
		name  string
		bound bound
		value int
		want  bool
	}{
		{"exact", exactValue, 15, true},
		{"lower bound at beta", lowerBound, beta, true},
		{"lower bound below beta", lowerBound, beta - 1, false},
		{"upper bound at alpha", upperBound, alpha, true},
		{"upper bound above alpha", upperBound, alpha + 1, false},
	} {
		e := entry{depth: depth, bound: tc.bound, value: tc.value}
		if got := e.settles(depth, alpha, beta); got != tc.want {
			t.Errorf("%s: settles = %v, want %v", tc.name, got, tc.want)
		}
		if e.settles(depth-1, alpha, beta) || e.settles(depth+1, alpha, beta) {
			t.Errorf("%s: settles another depth", tc.name)
		}
	}
}

func TestTableLookupNeedsHashAndPly(t *testing.T) {
	tab := newTable()
	tab.store(entry{hash: 5, ply: 7, depth: 1})
	if _, ok := tab.lookup(5, 7); !ok {
		t.Error("the stored entry is not found")
	}
	// The second hash has the same place in the table.
	for _, other := range []struct {
		hash uint64
		ply  int
	}{{5, 8}, {5 + tableSize, 7}} {
		if _, ok := tab.lookup(other.hash, other.ply); ok {
			t.Errorf("found an entry for hash %d, ply %d", other.hash, other.ply)
		}
	}
}

// A search stores whether its value is exact or a bound of the value.
func TestNegamaxStoresTheBound(t *testing.T) {
	const depth = 2
	a := NewAlphaBetaAgent(1)
	for _, s := range valuePositions() {
		if s.MoveLimit()-s.Ply() < depth {
			continue
		}
		v := plainValue(a, s.Clone(), depth, 0)
		if v > provenScore || v < -provenScore {
			continue
		}
		for _, tc := range []struct {
			name        string
			alpha, beta int
			want        bound
		}{
			{"inside the window", -winScore - 1, winScore + 1, exactValue},
			{"fail high", v - 2, v - 1, lowerBound},
			{"fail low", v + 1, v + 2, upperBound},
		} {
			ab := &alphaBeta{
				ctx: context.Background(), state: s.Clone(), weights: a.Weights, root: s.Ply(),
				features: SearchFeatures{TT: true, Quiescence: a.Features.Quiescence},
			}
			got := ab.negamax(depth, tc.alpha, tc.beta)
			e, ok := ab.table.lookup(s.Hash(), s.Ply())
			if !ok || e.bound != tc.want || e.value != got || e.depth != depth {
				t.Errorf("ply %d, %s: found %v, entry %+v, want bound %d and value %d", s.Ply(), tc.name, ok, e, tc.want, got)
			}
			ab.release()
		}
	}
}
