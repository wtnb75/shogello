// Package side is one version of the code as a match.Side. The versus command
// also builds a copy of this file against the old version, so it must use only
// what old versions have too.
package side

import (
	"context"
	"fmt"
	"slices"

	"shogello/client"
	"shogello/engine"
	"shogello/strength"
	"shogello/tools/versus/match"
)

// New makes a side that plays the agent of spec.
func New(spec string, seed int64) (match.Side, error) {
	newAgent, err := strength.ParseAgent(spec)
	if err != nil {
		return nil, err
	}
	return &side{spec: spec, agent: newAgent(seed)}, nil
}

type side struct {
	spec  string
	agent client.Agent
	state *engine.State
}

func (s *side) NewGame(stones, moveLimit int) { s.state = engine.NewGame(stones, moveLimit) }

func (s *side) Choose() (string, error) {
	legal := s.state.Legal()
	// The agent gets copies, which it may change.
	m, err := s.agent.Choose(context.Background(), s.state.Clone(), slices.Clone(legal))
	if err != nil {
		return "", err
	}
	if !slices.Contains(legal, m) {
		return "", fmt.Errorf("agent %q chose an illegal move", s.spec)
	}
	return s.state.FormatMove(m)
}

func (s *side) BlackToMove() bool { return s.state.Turn() == engine.Black }

func (s *side) Legal() ([]string, error) {
	var texts []string
	for _, m := range s.state.Legal() {
		text, err := s.state.FormatMove(m)
		if err != nil {
			return nil, err
		}
		texts = append(texts, text)
	}
	return texts, nil
}

func (s *side) Result() match.Outcome {
	switch s.state.Result() {
	case engine.Ongoing:
		return match.Ongoing
	case engine.BlackWin:
		return match.BlackWin
	case engine.WhiteWin:
		return match.WhiteWin
	default:
		return match.Draw
	}
}

func (s *side) Apply(move string) error {
	m, err := s.state.ParseMove(move)
	if err != nil {
		return err
	}
	return s.state.Apply(m)
}
