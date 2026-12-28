package main

import (
	"slices"
	"strings"
	"time"
)

const (
	kindDefault = "default"
	kindTimed   = "timed"
	kindParam   = "param"
)

// match is one pairing to measure.
type match struct {
	Kind     string
	A, B     string        // agent specs
	MoveTime time.Duration // 0 for no limit
}

// roundRobin is the agents that play each other at their defaults, the one
// expected to be stronger first.
var roundRobin = []string{"alphabeta", "mcts", "greedy", "random"}

// params are the specs that play their agent at its defaults.
var params = []string{
	"alphabeta:depth=1", "alphabeta:depth=2", "alphabeta:depth=3", "alphabeta:depth=4",
	"alphabeta:qs=0",
	"alphabeta:piece=0", "alphabeta:piece=200",
	"alphabeta:king=0", "alphabeta:king=300",
	"alphabeta:stone=0", "alphabeta:stone=100",
	"alphabeta:mobility=0", "alphabeta:mobility=4",
	"alphabeta:kind=0", "alphabeta:edge=0", "alphabeta:kingedge=0",
	"mcts:playouts=125", "mcts:playouts=2000",
	"mcts:c=0.125", "mcts:c=0.5", "mcts:c=1.4",
}

func agentName(spec string) string {
	name, _, _ := strings.Cut(spec, ":")
	return name
}

// plan returns the matches of a measurement: all of them if only is empty,
// otherwise those that the agent only plays in.
func plan(only string, timed []time.Duration) []match {
	var all []match
	for i, a := range roundRobin {
		for _, b := range roundRobin[i+1:] {
			all = append(all, match{Kind: kindDefault, A: a, B: b})
		}
	}
	for _, t := range timed {
		all = append(all, match{Kind: kindTimed, A: "alphabeta", B: "mcts", MoveTime: t})
	}
	for _, spec := range params {
		all = append(all, match{Kind: kindParam, A: spec, B: agentName(spec)})
	}
	return slices.DeleteFunc(all, func(m match) bool {
		return only != "" && agentName(m.A) != only && agentName(m.B) != only
	})
}
