package strength

import (
	"testing"

	"shogello/client"
)

func TestParseAgentEvalTerms(t *testing.T) {
	got := parse(t, "alphabeta:kind=1,edge=2,kingedge=3").(*client.AlphaBetaAgent).Weights
	want := client.DefaultEvalWeights
	want.Kind, want.Edge, want.KingEdge = 1, 2, 3
	if got != want {
		t.Errorf("weights %+v, want %+v", got, want)
	}
}
