package server

import (
	"log/slog"
	"time"

	"shogello/engine"
	"shogello/kifu"
	"shogello/proto"
)

type eventKind int

const (
	evMove eventKind = iota
	evDisconnect
)

type event struct {
	kind eventKind
	from *conn
	move string
}

// game is one match between two clients. Only run() touches state and moves.
type game struct {
	srv     *Server
	id      string
	players [2]*conn // indexed by engine.Color
	events  chan event
	done    chan struct{}

	state *engine.State
	moves []string
}

func newGame(s *Server, black, white *conn) *game {
	return &game{
		srv:     s,
		id:      randomID(6),
		players: [2]*conn{black, white},
		events:  make(chan event, 16),
		done:    make(chan struct{}),
		state:   engine.NewGame(s.cfg.Stones, s.cfg.MoveLimit),
	}
}

// outcome is how a game ended: the winner (or a draw) and why.
type outcome struct {
	result engine.Result
	reason string
}

func lossFor(c engine.Color, reason string) outcome {
	if c == engine.Black {
		return outcome{engine.WhiteWin, reason}
	}
	return outcome{engine.BlackWin, reason}
}

func (g *game) colorOf(c *conn) engine.Color {
	if g.players[engine.Black] == c {
		return engine.Black
	}
	return engine.White
}

func (g *game) run() {
	defer close(g.done)
	cfg := g.srv.cfg
	for color, p := range g.players {
		p.send(proto.Matched{
			Game: g.id, Color: engine.Color(color).String(), Opponent: g.players[1-color].name,
			Stones: cfg.Stones, MoveLimit: cfg.MoveLimit, MoveTimeoutMs: int(cfg.MoveTimeout / time.Millisecond),
		})
	}
	out := g.play()
	g.finish(out)
}

func (g *game) play() outcome {
	for {
		turn := g.state.Turn()
		p := g.players[turn]
		g.sendTurn(p)

		timer := time.NewTimer(g.srv.cfg.MoveTimeout)
		moved := false
		for !moved {
			select {
			case <-timer.C:
				return lossFor(turn, proto.ReasonTimeout)
			case ev := <-g.events:
				if ev.kind == evDisconnect {
					timer.Stop()
					return lossFor(g.colorOf(ev.from), proto.ReasonDisconnect)
				}
				if ev.from != p {
					ev.from.sendError(proto.CodeNotYourTurn, "not your turn")
					continue
				}
				if reason := g.applyMove(ev.move); reason != "" {
					timer.Stop()
					return lossFor(turn, reason)
				}
				moved = true
			}
		}
		timer.Stop()

		if g.state.Result() != engine.Ongoing {
			return outcome{g.state.Result(), proto.ReasonName(g.state.EndReason())}
		}
	}
}

// applyMove plays a move text for the player to move. It returns "" on success
// and ReasonIllegalMove if the text is not a legal move.
func (g *game) applyMove(text string) string {
	m, err := g.state.ParseMove(text)
	if err != nil {
		return proto.ReasonIllegalMove
	}
	canon, err := g.state.FormatMove(m)
	if err != nil || canon != text {
		return proto.ReasonIllegalMove
	}
	if err := g.state.Apply(m); err != nil {
		return proto.ReasonIllegalMove
	}
	g.moves = append(g.moves, text)
	return ""
}

func (g *game) sendTurn(p *conn) {
	legal := g.state.Legal()
	texts := make([]string, 0, len(legal))
	for _, m := range legal {
		if t, err := g.state.FormatMove(m); err == nil {
			texts = append(texts, t)
		}
	}
	p.send(proto.Turn{Game: g.id, Moves: append([]string{}, g.moves...), Legal: texts})
}

// finish saves the record, frees the players for a new game and tells them.
func (g *game) finish(out outcome) {
	cfg := g.srv.cfg
	black, white := g.players[engine.Black], g.players[engine.White]
	h := kifu.Header{Stones: cfg.Stones, MoveLimit: cfg.MoveLimit, Black: black.name, White: white.name}
	rec := Record{
		Game: g.id, Black: black.name, White: white.name,
		Result: proto.ResultName(out.result), Reason: out.reason, Time: time.Now(),
	}
	path, err := g.srv.store.Save(h, g.moves, out.result, rec)
	if err != nil {
		slog.Error("saving game failed", "game", g.id, "err", err)
		path = ""
	}
	slog.Info("game ended", "game", g.id, "black", black.name, "white", white.name,
		"result", rec.Result, "reason", out.reason, "plies", len(g.moves))

	end, err := proto.Encode(proto.End{Game: g.id, Result: rec.Result, Reason: out.reason, KifuPath: path, Moves: g.moves})
	if err != nil {
		slog.Error("encoding end failed", "game", g.id, "err", err)
	}

	// The state changes and end is queued under one lock, so that neither Stop
	// nor the next queue can close a connection before its end message.
	g.srv.mu.Lock()
	defer g.srv.mu.Unlock()
	for _, p := range g.players {
		p.game = nil
		p.state = stIdle
		if end != nil {
			p.push(end)
		}
		switch {
		case p.closed(): // onClose has removed it, or is about to
		case g.srv.stopping:
			g.srv.retireAndTrack(p)
		default:
			g.srv.armIdle(p)
			g.srv.finished[p] = struct{}{}
		}
	}
}
