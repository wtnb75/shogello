package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	mrand "math/rand"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"shogello/proto"
)

// Config holds the server settings.
type Config struct {
	DataDir     string
	Stones      int           // stones in hand per player
	MoveLimit   int           // moves per game (default 100)
	MoveTimeout time.Duration // time to answer a turn (default 10s)
}

// Server matches clients in pairs and runs their games.
type Server struct {
	cfg   Config
	store *Store

	mu    sync.Mutex // guards queue, rng and every conn.state / conn.game
	queue []*conn
	rng   *mrand.Rand
	games sync.WaitGroup // running games
}

// New returns a server. Zero MoveLimit and MoveTimeout take their defaults.
func New(cfg Config) *Server {
	if cfg.MoveLimit <= 0 {
		cfg.MoveLimit = 100
	}
	if cfg.MoveTimeout <= 0 {
		cfg.MoveTimeout = 10 * time.Second
	}
	return &Server{cfg: cfg, store: NewStore(cfg.DataDir), rng: mrand.New(mrand.NewSource(time.Now().UnixNano()))}
}

// Handler serves the WebSocket endpoint at /ws.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.serveWS)
	return mux
}

// Wait blocks until every running game has ended and been saved.
func (s *Server) Wait() { s.games.Wait() }

func (s *Server) queueLen() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.queue)
}

func randomID(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	return hex.EncodeToString(b)
}

type connState int

const (
	stNew connState = iota // no hello yet
	stIdle
	stQueued
	stPlaying
)

type conn struct {
	ws      *websocket.Conn
	session string
	name    string // set by hello

	out  chan []byte
	done chan struct{}
	once sync.Once

	state connState // guarded by Server.mu
	game  *game     // guarded by Server.mu
}

func newConn(ws *websocket.Conn) *conn {
	return &conn{ws: ws, session: randomID(8), out: make(chan []byte, 64), done: make(chan struct{})}
}

func (c *conn) close() {
	c.once.Do(func() {
		close(c.done)
		_ = c.ws.CloseNow()
	})
}

func (c *conn) closed() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// send queues a message. A client that cannot keep up is disconnected.
func (c *conn) send(msg any) {
	data, err := proto.Encode(msg)
	if err != nil {
		return
	}
	select {
	case c.out <- data:
	case <-c.done:
	default:
		c.close()
	}
}

func (c *conn) writeLoop() {
	for {
		select {
		case data := <-c.out:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := c.ws.Write(ctx, websocket.MessageText, data)
			cancel()
			if err != nil {
				c.close()
				return
			}
		case <-c.done:
			return
		}
	}
}

func (c *conn) sendError(code, msg string) { c.send(proto.ErrorMsg{Code: code, Message: msg}) }

func (s *Server) serveWS(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(64 << 10)
	c := newConn(ws)
	go c.writeLoop()
	defer s.onClose(c)

	for {
		_, data, err := ws.Read(r.Context())
		if err != nil {
			return
		}
		msg, err := proto.Decode(data)
		if err != nil {
			c.sendError(proto.CodeBadMessage, err.Error())
			continue
		}
		s.handle(c, msg)
	}
}

func (s *Server) handle(c *conn, msg any) {
	s.mu.Lock()
	st := c.state
	s.mu.Unlock()

	switch m := msg.(type) {
	case proto.Hello:
		if st != stNew {
			c.sendError(proto.CodeBadMessage, "already greeted")
			return
		}
		s.mu.Lock()
		c.name, c.state = m.Name, stIdle
		s.mu.Unlock()
		c.send(proto.Welcome{Session: c.session})
	case proto.Queue:
		s.enqueue(c)
	case proto.MoveMsg:
		s.routeMove(c, m)
	default:
		if st == stNew {
			c.sendError(proto.CodeNotReady, "send hello first")
			return
		}
		c.sendError(proto.CodeBadMessage, "unexpected message")
	}
}

// enqueue puts c in the queue, or starts a game with the first waiting client.
func (s *Server) enqueue(c *conn) {
	s.mu.Lock()
	switch c.state {
	case stNew:
		s.mu.Unlock()
		c.sendError(proto.CodeNotReady, "send hello first")
		return
	case stQueued, stPlaying:
		s.mu.Unlock()
		c.sendError(proto.CodeBusy, "already queued or playing")
		return
	}

	var opp *conn
	for len(s.queue) > 0 {
		cand := s.queue[0]
		s.queue = s.queue[1:]
		if cand != c && !cand.closed() {
			opp = cand
			break
		}
	}
	if opp == nil {
		c.state = stQueued
		s.queue = append(s.queue, c)
		s.mu.Unlock()
		return
	}

	black, white := opp, c
	if s.rng.Intn(2) == 0 {
		black, white = c, opp
	}
	g := newGame(s, black, white)
	black.state, white.state = stPlaying, stPlaying
	black.game, white.game = g, g
	s.games.Add(1)
	s.mu.Unlock()
	go func() {
		defer s.games.Done()
		g.run()
	}()
}

func (s *Server) routeMove(c *conn, m proto.MoveMsg) {
	s.mu.Lock()
	g, st := c.game, c.state
	s.mu.Unlock()
	if st != stPlaying || g == nil || g.id != m.Game {
		c.sendError(proto.CodeUnknownGame, "no such game: "+m.Game)
		return
	}
	select {
	case g.events <- event{kind: evMove, from: c, move: m.Move}:
	case <-g.done:
		c.sendError(proto.CodeUnknownGame, "game is over")
	}
}

// onClose removes a disconnected client from the queue and tells its game.
func (s *Server) onClose(c *conn) {
	c.close()
	s.mu.Lock()
	for i, q := range s.queue {
		if q == c {
			s.queue = append(s.queue[:i], s.queue[i+1:]...)
			break
		}
	}
	g := c.game
	s.mu.Unlock()
	if g != nil {
		select {
		case g.events <- event{kind: evDisconnect, from: c}:
		case <-g.done:
		}
	}
}
