package server

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	mrand "math/rand"
	"net"
	"net/http"
	"slices"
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

	HelloTimeout time.Duration // time from connecting to hello (default 10s)
	IdleTimeout  time.Duration // time in the queue, or silent outside a game (default 1h)
	MaxConns     int           // simultaneous connections (default 100)

	closeTimeout time.Duration // time to close a timed out connection (default 5s)
}

// Server matches clients in pairs and runs their games.
type Server struct {
	cfg   Config
	store *Store

	mu       sync.Mutex // guards queue, finished, stopping, conns, rng and the guarded fields of every conn
	queue    []*conn
	finished map[*conn]struct{} // open connections that have finished a game
	stopping bool               // set by Stop: no new games
	conns    int                // connections being served
	rng      *mrand.Rand
	games    sync.WaitGroup // running games, and connections that Wait sees closed
}

// New returns a server. Zero limits and timeouts take their defaults.
func New(cfg Config) *Server {
	if cfg.MoveLimit <= 0 {
		cfg.MoveLimit = 100
	}
	if cfg.MoveTimeout <= 0 {
		cfg.MoveTimeout = 10 * time.Second
	}
	if cfg.HelloTimeout <= 0 {
		cfg.HelloTimeout = 10 * time.Second
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = time.Hour
	}
	if cfg.MaxConns <= 0 {
		cfg.MaxConns = 100
	}
	if cfg.closeTimeout <= 0 {
		cfg.closeTimeout = 5 * time.Second
	}
	return &Server{
		cfg: cfg, store: NewStore(cfg.DataDir), finished: map[*conn]struct{}{},
		rng: mrand.New(mrand.NewSource(time.Now().UnixNano())),
	}
}

// Handler serves the WebSocket endpoint at /ws.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", s.serveWS)
	return mux
}

// Stop stops starting games. It disconnects the clients in the queue and those
// that have finished a game; running games go on, and their players are
// disconnected when they end. A client that queues later is disconnected too.
// Call Stop before Wait.
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopping = true
	for _, c := range s.queue {
		s.retireAndTrack(c)
	}
	s.queue = nil
	for c := range s.finished {
		if c.state == stIdle {
			s.retireAndTrack(c)
		}
	}
}

// Wait blocks until every running game has ended and been saved. After Stop it
// also waits for the connections of the queued and finished clients to close.
func (s *Server) Wait() { s.games.Wait() }

// retire disconnects c because the server is stopping, once what is already
// queued for it has been written. A client that has not taken it all after
// closeTimeout is dropped. s.mu is held.
func (s *Server) retire(c *conn) {
	s.disarm(c)
	c.state = stClosing
	c.push(goingAway)
	time.AfterFunc(c.closeTimeout, func() { _ = c.netConn.Close() })
}

// retireAndTrack also makes Wait wait until c is closed. s.mu is held, and
// either Wait has not been called or a running game keeps it from returning.
func (s *Server) retireAndTrack(c *conn) {
	s.retire(c)
	s.games.Add(1)
	go func() {
		defer s.games.Done()
		<-c.done
	}()
}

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
	stClosing // timed out, about to be disconnected
)

type conn struct {
	ws      *websocket.Conn
	netConn net.Conn // the TCP connection under ws
	session string
	name    string // set by hello

	closeTimeout time.Duration // bounds the close handshake

	out  chan []byte
	done chan struct{}
	once sync.Once

	state    connState   // guarded by Server.mu
	game     *game       // guarded by Server.mu
	timer    *time.Timer // guarded by Server.mu; the pending timeout, if any
	timerGen uint64      // guarded by Server.mu; tells a stopped timer it is stale
}

func newConn(ws *websocket.Conn, netConn net.Conn, closeTimeout time.Duration) *conn {
	return &conn{
		ws: ws, netConn: netConn, closeTimeout: closeTimeout,
		session: randomID(8), out: make(chan []byte, 64), done: make(chan struct{}),
	}
}

// hijackRecorder keeps the TCP connection that websocket.Accept takes over, so
// that it can be dropped without the library.
type hijackRecorder struct {
	http.ResponseWriter
	netConn net.Conn
}

func (h *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	netConn, brw, err := http.NewResponseController(h.ResponseWriter).Hijack()
	h.netConn = netConn
	return netConn, brw, err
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
	c.push(data)
}

// goingAway in conn.out closes the connection because the server is stopping.
// Encoded messages are never empty, and nil is queued by kick.
var goingAway = []byte{}

// push queues data without blocking, so it may be called with Server.mu held.
func (c *conn) push(data []byte) {
	select {
	case c.out <- data:
	case <-c.done:
	default:
		// Drop the connection at once, so that nothing queued later reaches the
		// client after the lost message. close may block, so it runs apart.
		_ = c.netConn.Close()
		go c.close()
	}
}

func (c *conn) writeLoop() {
	for {
		select {
		case data := <-c.out:
			if len(data) == 0 { // queued by kick (nil) or goingAway
				code, reason := websocket.StatusPolicyViolation, "timed out"
				if data != nil {
					code, reason = websocket.StatusGoingAway, "server stopping"
				}
				c.closeGracefully(code, reason)
				c.close()
				return
			}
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

// closeGracefully runs the close handshake and drops the TCP connection if it
// takes too long: Close can wait for ever on a peer that stops in the middle of
// a frame, and CloseNow cannot interrupt it.
func (c *conn) closeGracefully(code websocket.StatusCode, reason string) {
	t := time.AfterFunc(c.closeTimeout, func() { _ = c.netConn.Close() })
	defer t.Stop()
	_ = c.ws.Close(code, reason)
}

func (c *conn) sendError(code, msg string) { c.send(proto.ErrorMsg{Code: code, Message: msg}) }

// kick sends a last error and disconnects once it has been written.
func (c *conn) kick(code, msg string) {
	c.sendError(code, msg)
	select {
	case c.out <- nil:
	case <-c.done:
	default:
		c.close()
	}
}

// arm replaces the timeout of c: after d it is disconnected with code. s.mu is held.
func (s *Server) arm(c *conn, d time.Duration, code, msg string) {
	s.disarm(c)
	if c.closed() {
		return // a timer would only keep the dead connection in memory
	}
	gen := c.timerGen
	c.timer = time.AfterFunc(d, func() { s.expire(c, gen, code, msg) })
}

// armIdle starts the idle timeout of c. s.mu is held.
func (s *Server) armIdle(c *conn) {
	s.arm(c, s.cfg.IdleTimeout, proto.CodeIdleTimeout, "idle for too long")
}

// disarm cancels the timeout of c. s.mu is held.
func (s *Server) disarm(c *conn) {
	c.timerGen++
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

func (s *Server) expire(c *conn, gen uint64, code, msg string) {
	s.mu.Lock()
	if gen != c.timerGen { // cancelled or replaced while waiting for the lock
		s.mu.Unlock()
		return
	}
	s.disarm(c)
	s.dequeue(c)
	c.state = stClosing
	name := c.name
	s.mu.Unlock()
	slog.Info("disconnecting", "code", code, "session", c.session, "name", name)
	c.kick(code, msg)
}

// dequeue removes c from the queue if it is there. s.mu is held.
func (s *Server) dequeue(c *conn) {
	for i, q := range s.queue {
		if q == c {
			s.queue = slices.Delete(s.queue, i, i+1)
			return
		}
	}
}

// acquire reserves a connection slot.
func (s *Server) acquire() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conns >= s.cfg.MaxConns {
		return false
	}
	s.conns++
	return true
}

func (s *Server) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conns--
}

func (s *Server) serveWS(w http.ResponseWriter, r *http.Request) {
	if !s.acquire() {
		slog.Warn("connection refused: too many connections", "remote", r.RemoteAddr, "max-conns", s.cfg.MaxConns)
		w.Header().Set("Connection", "close")
		http.Error(w, "too many connections", http.StatusServiceUnavailable)
		return
	}
	defer s.release()
	hr := &hijackRecorder{ResponseWriter: w}
	ws, err := websocket.Accept(hr, r, nil)
	if err != nil {
		return
	}
	ws.SetReadLimit(64 << 10)
	c := newConn(ws, hr.netConn, s.cfg.closeTimeout)
	go c.writeLoop()
	defer s.onClose(c)
	s.mu.Lock()
	s.arm(c, s.cfg.HelloTimeout, proto.CodeHelloTimeout, "no hello in time")
	s.mu.Unlock()

	for {
		_, data, err := ws.Read(r.Context())
		if err != nil {
			return
		}
		s.touch(c)
		msg, err := proto.Decode(data)
		if err != nil {
			c.sendError(proto.CodeBadMessage, err.Error())
			continue
		}
		s.handle(c, msg)
	}
}

// touch restarts the idle timeout of a connection that is neither queued nor
// playing: it has just sent something.
func (s *Server) touch(c *conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.state == stIdle {
		s.armIdle(c)
	}
}

// greet records the name of a new client. It returns the state c was in.
func (s *Server) greet(c *conn, name string) connState {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := c.state
	if st == stNew {
		c.name, c.state = name, stIdle
		s.armIdle(c)
	}
	return st
}

func (s *Server) handle(c *conn, msg any) {
	s.mu.Lock()
	st := c.state
	s.mu.Unlock()
	if st == stClosing {
		return
	}

	switch m := msg.(type) {
	case proto.Hello:
		switch s.greet(c, m.Name) {
		case stNew:
		case stClosing:
			return
		default:
			c.sendError(proto.CodeBadMessage, "already greeted")
			return
		}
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
	case stClosing:
		s.mu.Unlock()
		return
	}
	if s.stopping {
		s.retire(c) // not tracked: Wait may be about to return
		s.mu.Unlock()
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
		s.armIdle(c) // not restarted by later messages: it limits the wait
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
	s.disarm(black) // only the move timeout applies during a game
	s.disarm(white)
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
	s.disarm(c)
	s.dequeue(c)
	delete(s.finished, c)
	g := c.game
	s.mu.Unlock()
	if g != nil {
		select {
		case g.events <- event{kind: evDisconnect, from: c}:
		case <-g.done:
		}
	}
}
