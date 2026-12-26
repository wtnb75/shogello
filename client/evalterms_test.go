package client

import (
	"strings"
	"testing"

	"shogello/engine"
)

// Each term alone, with a weight of 1, seen by black; white sees the negation.
func TestEvaluateTerms(t *testing.T) {
	for _, tc := range []struct {
		name, position string
		weights        EvalWeights
		black          int
	}{
		{"a rook over a pawn", "4k4/4p4/9/9/9/9/9/4R4/4K4 b 0 0 0 100", EvalWeights{Kind: 1}, 7},
		{"promoted pieces and stones", "4k4/4o4/9/9/9/9/9/3DT4/4K4 b 0 0 0 100", EvalWeights{Kind: 1}, 13},
		{"corner and edge pieces", "4k4/9/9/9/9/9/9/8G/G3K4 b 0 0 0 100", EvalWeights{Edge: 1}, 3},
		{"king in the corner", "4k4/9/9/9/9/9/9/9/8K b 0 0 0 100", EvalWeights{KingEdge: 1}, 1},
		{"king in the middle", "4k4/9/9/9/4K4/9/9/9/9 b 0 0 0 100", EvalWeights{KingEdge: 1}, -1},
	} {
		for _, turn := range []string{"b", "w"} {
			s, err := engine.ParsePosition(strings.Replace(tc.position, " b ", " "+turn+" ", 1))
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			want := tc.black
			if turn == "w" {
				want = -want
			}
			if got := tc.weights.evaluate(s); got != want {
				t.Errorf("%s, %s to move: value %d, want %d", tc.name, turn, got, want)
			}
		}
	}
}

// The weights that won their matches (S-062, S-043).
func TestDefaultEvalWeights(t *testing.T) {
	want := EvalWeights{Piece: 100, KingDanger: 150, Stone: 50, Mobility: 2, Kind: 25, Edge: 20, KingEdge: 30}
	if DefaultEvalWeights != want {
		t.Errorf("default weights %+v, want %+v", DefaultEvalWeights, want)
	}
}

// The extras that README.md lists for every kind.
func TestKindExtra(t *testing.T) {
	want := map[engine.Kind]int{
		engine.NoPiece: 0, engine.King: 0, engine.Pawn: 0, engine.Stone: 0,
		engine.Lance: 2, engine.Knight: 2, engine.Silver: 3, engine.Gold: 4,
		engine.PromSilver: 4, engine.PromKnight: 4, engine.PromLance: 4, engine.Tokin: 4,
		engine.Bishop: 6, engine.Rook: 7, engine.Horse: 8, engine.Dragon: 9,
	}
	if len(want) != len(kindExtra) {
		t.Fatalf("%d kinds, want %d", len(kindExtra), len(want))
	}
	for kind, extra := range want {
		if kindExtra[kind] != extra {
			t.Errorf("kind %d: extra %d, want %d", kind, kindExtra[kind], extra)
		}
	}
}
