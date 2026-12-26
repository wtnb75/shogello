package strength

import (
	"slices"
	"testing"

	"shogello/client"
)

func parse(t *testing.T, spec string) client.Agent {
	t.Helper()
	newAgent, err := ParseAgent(spec)
	if err != nil {
		t.Fatalf("%q: %v", spec, err)
	}
	return newAgent(1)
}

func TestParseAgent(t *testing.T) {
	a := parse(t, "alphabeta").(*client.AlphaBetaAgent)
	if a.Weights != client.DefaultEvalWeights || a.MaxDepth != 0 {
		t.Errorf("alphabeta: weights %+v, depth %d", a.Weights, a.MaxDepth)
	}
	a = parse(t, "alphabeta:depth=2,stone=0").(*client.AlphaBetaAgent)
	if a.MaxDepth != 2 || a.Weights.Stone != 0 || a.Weights.Piece != 100 {
		t.Errorf("alphabeta:depth=2,stone=0: weights %+v, depth %d", a.Weights, a.MaxDepth)
	}
	a = parse(t, "alphabeta:piece=1,king=2,mobility=3").(*client.AlphaBetaAgent)
	if want := (client.EvalWeights{Piece: 1, KingDanger: 2, Stone: 50, Mobility: 3, Kind: 25, Edge: 10, KingEdge: 30}); a.Weights != want {
		t.Errorf("weights %+v, want %+v", a.Weights, want)
	}
	for spec, want := range map[string]int{"alphabeta:guard=0": 0, "alphabeta:guard=20": 20} {
		if got := parse(t, spec).(*client.AlphaBetaAgent).Weights.Guard; got != want {
			t.Errorf("%s: guard %d, want %d", spec, got, want)
		}
	}
	for spec, want := range map[string]bool{"alphabeta": true, "alphabeta:killer=1": true, "alphabeta:killer=0": false} {
		if got := parse(t, spec).(*client.AlphaBetaAgent).Features.Killer; got != want {
			t.Errorf("%s: killer %v, want %v", spec, got, want)
		}
	}
	for spec, want := range map[string]bool{"alphabeta": true, "alphabeta:tt=1": true, "alphabeta:tt=0": false} {
		if got := parse(t, spec).(*client.AlphaBetaAgent).Features.TT; got != want {
			t.Errorf("%s: tt %v, want %v", spec, got, want)
		}
	}
	for spec, want := range map[string]bool{"alphabeta": true, "alphabeta:pvs=1": true, "alphabeta:pvs=0": false} {
		if got := parse(t, spec).(*client.AlphaBetaAgent).Features.PVS; got != want {
			t.Errorf("%s: pvs %v, want %v", spec, got, want)
		}
	}
	for spec, want := range map[string]bool{"alphabeta": true, "alphabeta:lmr=1": true, "alphabeta:lmr=0": false} {
		if got := parse(t, spec).(*client.AlphaBetaAgent).Features.LMR; got != want {
			t.Errorf("%s: lmr %v, want %v", spec, got, want)
		}
	}
	for spec, want := range map[string]bool{"alphabeta": true, "alphabeta:qs=1": true, "alphabeta:qs=0": false} {
		if got := parse(t, spec).(*client.AlphaBetaAgent).Features.Quiescence; got != want {
			t.Errorf("%s: qs %v, want %v", spec, got, want)
		}
	}
	m := parse(t, "mcts:playouts=125,c=0.5").(*client.MCTSAgent)
	if m.MaxPlayouts != 125 || m.Exploration != 0.5 {
		t.Errorf("mcts: playouts %d, c %g", m.MaxPlayouts, m.Exploration)
	}
	parse(t, "random")
	parse(t, "greedy")
}

func TestParseAgentErrors(t *testing.T) {
	for _, spec := range []string{
		"", "nobody", "greedy:depth=1", "random:", "alphabeta:", "alphabeta:depth", "alphabeta:depth=0",
		"alphabeta:depth=x", "alphabeta:piece=-1", "alphabeta:guard=-1", "alphabeta:guard=1.5", "alphabeta:guard=x", "alphabeta:depth=1,depth=2", "alphabeta:depth=1,",
		"alphabeta:playouts=1", "alphabeta:killer=2", "alphabeta:killer=true", "alphabeta:qs=2", "mcts:playouts=0", "mcts:c=0", "mcts:c=NaN", "mcts:c=Inf",
	} {
		if _, err := ParseAgent(spec); err == nil {
			t.Errorf("%q: no error", spec)
		}
	}
}

func TestAgentNames(t *testing.T) {
	if want := []string{"alphabeta", "greedy", "mcts", "random"}; !slices.Equal(AgentNames(), want) {
		t.Errorf("AgentNames() = %v, want %v", AgentNames(), want)
	}
}
