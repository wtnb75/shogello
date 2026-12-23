package client

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/coder/websocket"

	"shogello/engine"
	"shogello/proto"
)

type session struct {
	ws *websocket.Conn
	// unanswered is set while the last move sent may still be rejected with
	// unknown_game because its game ended before the server got it.
	unanswered bool
}

func (c *session) send(ctx context.Context, msg any) error {
	data, err := proto.Encode(msg)
	if err != nil {
		return err
	}
	return c.ws.Write(ctx, websocket.MessageText, data)
}

// recv returns the next message, turning an error message into an error. It skips
// the unknown_game that answers a move for an ended game; it can arrive just
// before end or after it.
func (c *session) recv(ctx context.Context) (any, error) {
	for {
		_, data, err := c.ws.Read(ctx)
		if err != nil {
			return nil, err
		}
		msg, err := proto.Decode(data)
		if err != nil {
			return nil, err
		}
		e, ok := msg.(proto.ErrorMsg)
		if !ok {
			return msg, nil
		}
		if e.Code != proto.CodeUnknownGame || !c.unanswered {
			return nil, fmt.Errorf("server error %s: %s", e.Code, e.Message)
		}
		c.unanswered = false
	}
}

// Run connects to a server (for example ws://localhost:8080/ws), plays games games
// with agent and returns their results. It stops early with an error if ctx ends,
// the connection fails, or the agent returns an error.
func Run(ctx context.Context, url, name string, agent Agent, games int) ([]GameResult, error) {
	ws, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = ws.CloseNow() }()
	ws.SetReadLimit(1 << 20)
	c := &session{ws: ws}

	if err := c.send(ctx, proto.Hello{Name: name, Protocol: proto.Version}); err != nil {
		return nil, err
	}
	if msg, err := c.recv(ctx); err != nil {
		return nil, err
	} else if _, ok := msg.(proto.Welcome); !ok {
		return nil, fmt.Errorf("expected welcome, got %T", msg)
	}

	var results []GameResult
	for i := 0; i < games; i++ {
		if err := c.send(ctx, proto.Queue{}); err != nil {
			return results, err
		}
		msg, err := c.recv(ctx)
		if err != nil {
			return results, err
		}
		m, ok := msg.(proto.Matched)
		if !ok {
			return results, fmt.Errorf("expected matched, got %T", msg)
		}
		res, err := c.playGame(ctx, m, agent)
		if err != nil {
			return results, err
		}
		results = append(results, res)
	}
	_ = ws.Close(websocket.StatusNormalClosure, "done")
	return results, nil
}

func parseResult(s string) engine.Result {
	switch s {
	case proto.ResultBlack:
		return engine.BlackWin
	case proto.ResultWhite:
		return engine.WhiteWin
	}
	return engine.Draw
}

func (c *session) playGame(ctx context.Context, m proto.Matched, agent Agent) (GameResult, error) {
	if m.Stones < 0 {
		return GameResult{}, fmt.Errorf("matched with stones %d, want 0 or more", m.Stones)
	}
	if m.MoveLimit < 1 {
		return GameResult{}, fmt.Errorf("matched with move limit %d, want 1 or more", m.MoveLimit)
	}
	state := engine.NewGame(m.Stones, m.MoveLimit)
	c.unanswered = false // a late reply to the last game's move precedes matched
	for {
		msg, err := c.recv(ctx)
		if err != nil {
			return GameResult{}, err
		}
		switch t := msg.(type) {
		case proto.End:
			return GameResult{Result: parseResult(t.Result), Reason: t.Reason, Moves: t.Moves, Game: t.Game, KifuPath: t.KifuPath}, nil
		case proto.Turn:
			if t.Game != m.Game {
				return GameResult{}, fmt.Errorf("turn for game %s, expected %s", t.Game, m.Game)
			}
			text, err := c.answer(ctx, m, state, t, agent)
			if err != nil {
				return GameResult{}, err
			}
			if err := c.send(ctx, proto.MoveMsg{Game: m.Game, Move: text}); err != nil {
				return GameResult{}, err
			}
			c.unanswered = true
		default:
			return GameResult{}, fmt.Errorf("unexpected %T during a game", msg)
		}
	}
}

// answer brings state up to date with the server's move list and asks the agent.
func (c *session) answer(ctx context.Context, m proto.Matched, state *engine.State, t proto.Turn, agent Agent) (string, error) {
	for i := state.Ply(); i < len(t.Moves); i++ {
		mv, err := state.ParseMove(t.Moves[i])
		if err == nil {
			err = state.Apply(mv)
		}
		if err != nil {
			return "", fmt.Errorf("out of sync at move %d (%q): %w", i+1, t.Moves[i], err)
		}
	}
	legal := state.Legal()
	if len(legal) != len(t.Legal) {
		return "", errors.New("out of sync: the legal move lists differ")
	}
	if len(legal) == 0 {
		return "", errors.New("turn with no legal moves")
	}

	budget := time.Duration(m.MoveTimeoutMs) * time.Millisecond * 9 / 10
	actx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	mv, err := agent.Choose(actx, state.Clone(), legal)
	if err != nil {
		return "", fmt.Errorf("agent: %w", err)
	}
	return state.FormatMove(mv)
}
