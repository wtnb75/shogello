// Package strength measures how strong the agents are: it builds them from a
// spec, writes the records of their games and analyzes them.
package strength

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"shogello/client"
)

// kind is an agent that a spec can name.
type kind struct {
	new  func(seed int64) client.Agent
	keys map[string]func(value string) (func(client.Agent), error)
}

var kinds = map[string]kind{
	"alphabeta": {
		new: func(seed int64) client.Agent { return client.NewAlphaBetaAgent(seed) },
		keys: map[string]func(string) (func(client.Agent), error){
			"depth": intKey(1, func(a client.Agent, n int) { a.(*client.AlphaBetaAgent).MaxDepth = n }),
			"piece": intKey(0, func(a client.Agent, n int) { a.(*client.AlphaBetaAgent).Weights.Piece = n }),
			"king":  intKey(0, func(a client.Agent, n int) { a.(*client.AlphaBetaAgent).Weights.KingDanger = n }),
			"stone": intKey(0, func(a client.Agent, n int) { a.(*client.AlphaBetaAgent).Weights.Stone = n }),
			"mobility": intKey(0, func(a client.Agent, n int) {
				a.(*client.AlphaBetaAgent).Weights.Mobility = n
			}),
			"guard":    intKey(0, func(a client.Agent, n int) { a.(*client.AlphaBetaAgent).Weights.Guard = n }),
			"kind":     intKey(0, func(a client.Agent, n int) { a.(*client.AlphaBetaAgent).Weights.Kind = n }),
			"edge":     intKey(0, func(a client.Agent, n int) { a.(*client.AlphaBetaAgent).Weights.Edge = n }),
			"kingedge": intKey(0, func(a client.Agent, n int) { a.(*client.AlphaBetaAgent).Weights.KingEdge = n }),
			"killer": boolKey(func(a client.Agent, on bool) {
				a.(*client.AlphaBetaAgent).Features.Killer = on
			}),
			"tt": boolKey(func(a client.Agent, on bool) { a.(*client.AlphaBetaAgent).Features.TT = on }),
			"lmr": boolKey(func(a client.Agent, on bool) {
				a.(*client.AlphaBetaAgent).Features.LMR = on
			}),
			"pvs": boolKey(func(a client.Agent, on bool) {
				a.(*client.AlphaBetaAgent).Features.PVS = on
			}),
			"qs": boolKey(func(a client.Agent, on bool) {
				a.(*client.AlphaBetaAgent).Features.Quiescence = on
			}),
		},
	},
	"greedy": {new: func(seed int64) client.Agent { return client.NewGreedyAgent(seed) }},
	"mcts": {
		new: func(seed int64) client.Agent { return client.NewMCTSAgent(seed) },
		keys: map[string]func(string) (func(client.Agent), error){
			"playouts": intKey(1, func(a client.Agent, n int) { a.(*client.MCTSAgent).MaxPlayouts = n }),
			"c": func(value string) (func(client.Agent), error) {
				c, err := strconv.ParseFloat(value, 64)
				if err != nil || !(c > 0) || math.IsInf(c, 1) {
					return nil, fmt.Errorf("want a positive number, got %q", value)
				}
				return func(a client.Agent) { a.(*client.MCTSAgent).Exploration = c }, nil
			},
		},
	},
	"random": {new: func(seed int64) client.Agent { return client.NewRandomAgent(seed) }},
}

// intKey is a key whose value is an integer of at least lowest.
func intKey(lowest int, set func(client.Agent, int)) func(string) (func(client.Agent), error) {
	return func(value string) (func(client.Agent), error) {
		n, err := strconv.Atoi(value)
		if err != nil || n < lowest {
			return nil, fmt.Errorf("want an integer of %d or more, got %q", lowest, value)
		}
		return func(a client.Agent) { set(a, n) }, nil
	}
}

// boolKey is a key that turns something on (1) or off (0).
func boolKey(set func(client.Agent, bool)) func(string) (func(client.Agent), error) {
	return func(value string) (func(client.Agent), error) {
		if value != "0" && value != "1" {
			return nil, fmt.Errorf("want 0 or 1, got %q", value)
		}
		return func(a client.Agent) { set(a, value == "1") }, nil
	}
}

// AgentNames are the names that a spec can start with, in name order.
func AgentNames() []string { return slices.Sorted(maps.Keys(kinds)) }

// ParseAgent reads a spec "name[:key=value,...]" and returns a function that
// makes such an agent. Keys that are not given keep the defaults.
func ParseAgent(spec string) (func(seed int64) client.Agent, error) {
	name, params, hasParams := strings.Cut(spec, ":")
	k, ok := kinds[name]
	if !ok {
		return nil, fmt.Errorf("unknown agent %q; available: %s", name, strings.Join(AgentNames(), ", "))
	}
	var sets []func(client.Agent)
	if hasParams {
		seen := map[string]bool{}
		for _, p := range strings.Split(params, ",") {
			key, value, ok := strings.Cut(p, "=")
			parseValue := k.keys[key]
			if !ok || parseValue == nil || seen[key] {
				return nil, fmt.Errorf("agent %q: bad parameter %q; keys of %s: %s",
					spec, p, name, strings.Join(slices.Sorted(maps.Keys(k.keys)), ", "))
			}
			seen[key] = true
			set, err := parseValue(value)
			if err != nil {
				return nil, fmt.Errorf("agent %q: %s: %w", spec, key, err)
			}
			sets = append(sets, set)
		}
	}
	return func(seed int64) client.Agent {
		a := k.new(seed)
		for _, set := range sets {
			set(a)
		}
		return a
	}, nil
}
