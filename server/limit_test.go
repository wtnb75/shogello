package server

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/coder/websocket"

	"shogello/proto"
)

// testIdle is long enough for a client to get through hello and queue on a slow
// (race detector) runner.
const testIdle = 500 * time.Millisecond

// recvClosed expects the server to have closed the connection.
func (c *client) recvClosed() {
	c.t.Helper()
	msg, err := c.tryRecv(5 * time.Second)
	if err == nil {
		c.t.Fatalf("expected a closed connection, got %+v", msg)
	}
	if got := websocket.CloseStatus(err); got != websocket.StatusPolicyViolation {
		c.t.Fatalf("close status = %v (%v), want policy violation", got, err)
	}
}

func TestHelloTimeout(t *testing.T) {
	t.Run("silent connection", func(t *testing.T) {
		ts := newTestServer(t, func(c *Config) { c.HelloTimeout = 100 * time.Millisecond })
		c := ts.dialRaw(t)
		c.recvError(proto.CodeHelloTimeout)
		c.recvClosed()
	})
	t.Run("other messages do not extend it", func(t *testing.T) {
		ts := newTestServer(t, func(c *Config) { c.HelloTimeout = testIdle })
		c := ts.dialRaw(t)
		start := time.Now()
		for time.Since(start) < testIdle*3/5 {
			c.send(proto.Queue{})
			c.recvError(proto.CodeNotReady)
			time.Sleep(testIdle / 10)
		}
		c.recvError(proto.CodeHelloTimeout)
		c.recvClosed()
	})
	t.Run("hello ends it", func(t *testing.T) {
		ts := newTestServer(t, func(c *Config) { c.HelloTimeout = testIdle })
		c := ts.dial(t, "alpha")
		time.Sleep(testIdle * 2)
		c.send(proto.Queue{})
		waitQueueLen(t, ts.Server, 1)
	})
}

// tryDial dials once and returns the HTTP status of a refused upgrade.
func (ts *testServer) tryDial(t *testing.T) (*websocket.Conn, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, ts.url, nil)
	if err != nil {
		if resp == nil {
			t.Fatal(err)
		}
		return nil, resp.StatusCode
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	return ws, http.StatusSwitchingProtocols
}

func TestMaxConns(t *testing.T) {
	ts := newTestServer(t, func(c *Config) { c.MaxConns = 2 })
	a, _ := ts.dial(t, "alpha"), ts.dial(t, "beta")
	if _, status := ts.tryDial(t); status != http.StatusServiceUnavailable {
		t.Fatalf("status over the limit = %d, want 503", status)
	}

	_ = a.ws.Close(websocket.StatusNormalClosure, "bye")
	deadline := time.Now().Add(5 * time.Second)
	for { // the server frees the slot asynchronously
		if ws, _ := ts.tryDial(t); ws != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no free slot after a disconnect")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, status := ts.tryDial(t); status != http.StatusServiceUnavailable {
		t.Fatalf("status over the limit = %d, want 503", status)
	}
}

// dialTCP upgrades a bare TCP connection, so that the test controls every byte
// sent and nothing answers a close frame.
func (ts *testServer) dialTCP(t *testing.T) (net.Conn, *bufio.Reader) {
	t.Helper()
	u, err := url.Parse(ts.url)
	if err != nil {
		t.Fatal(err)
	}
	nc, err := net.Dial("tcp", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = nc.Close() })
	if err := nc.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	req := "GET " + u.Path + " HTTP/1.1\r\nHost: " + u.Host + "\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n" +
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n"
	if _, err := io.WriteString(nc, req); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(nc)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status = %d, want 101", resp.StatusCode)
	}
	return nc, br
}

// waitCloseFrame reads the server's frames (unmasked, short) up to the close frame.
func waitCloseFrame(t *testing.T, br *bufio.Reader) {
	t.Helper()
	for {
		var h [2]byte
		if _, err := io.ReadFull(br, h[:]); err != nil {
			t.Fatal(err)
		}
		n := int(h[1])
		if n == 126 {
			var ext [2]byte
			if _, err := io.ReadFull(br, ext[:]); err != nil {
				t.Fatal(err)
			}
			n = int(binary.BigEndian.Uint16(ext[:]))
		}
		if _, err := br.Discard(n); err != nil {
			t.Fatal(err)
		}
		if h[0]&0x0f == 0x8 {
			return
		}
	}
}

// A client that answers the close frame with the header of a data frame, and
// never sends its payload, must not keep its slot.
func TestStalledCloseFreesSlot(t *testing.T) {
	ts := newTestServer(t, func(c *Config) {
		c.MaxConns = 1
		c.HelloTimeout = 100 * time.Millisecond
		c.closeTimeout = 200 * time.Millisecond
	})
	nc, br := ts.dialTCP(t)
	waitCloseFrame(t, br)
	time.Sleep(20 * time.Millisecond) // let the server start waiting for the reply
	// A masked text frame announcing 4096 bytes.
	if _, err := nc.Write([]byte{0x81, 0xfe, 0x10, 0x00, 0, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}

	// Shorter than the 5s after which the library gives up in the easy cases.
	deadline := time.Now().Add(3 * time.Second)
	for {
		if ws, _ := ts.tryDial(t); ws != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the stalled connection still holds its slot")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestIdleTimeout(t *testing.T) {
	idle := func(c *Config) { c.IdleTimeout = testIdle }

	t.Run("waiting in the queue", func(t *testing.T) {
		ts := newTestServer(t, idle)
		c := ts.dial(t, "alpha")
		c.send(proto.Queue{})
		waitQueueLen(t, ts.Server, 1)
		c.recvError(proto.CodeIdleTimeout)
		waitQueueLen(t, ts.Server, 0)
		c.recvClosed()
		match(t, ts.dial(t, "beta"), ts.dial(t, "gamma"), "beta", "gamma")
	})
	t.Run("messages in the queue do not extend it", func(t *testing.T) {
		ts := newTestServer(t, idle)
		c := ts.dial(t, "alpha")
		c.send(proto.Queue{})
		start := time.Now()
		for time.Since(start) < testIdle*3/5 {
			c.send(proto.Queue{})
			c.recvError(proto.CodeBusy)
			time.Sleep(testIdle / 10)
		}
		c.recvError(proto.CodeIdleTimeout)
		if d := time.Since(start); d > testIdle*3/2 {
			t.Errorf("disconnected after %v, want about %v", d, testIdle)
		}
		c.recvClosed()
	})
	t.Run("silent after hello", func(t *testing.T) {
		ts := newTestServer(t, idle)
		c := ts.dial(t, "alpha")
		c.recvError(proto.CodeIdleTimeout)
		c.recvClosed()
	})
	t.Run("messages keep an idle connection", func(t *testing.T) {
		ts := newTestServer(t, idle)
		c := ts.dial(t, "alpha")
		start := time.Now()
		for time.Since(start) < testIdle*2 {
			c.sendRaw("{")
			c.recvError(proto.CodeBadMessage)
			time.Sleep(testIdle / 10)
		}
		c.send(proto.Queue{})
		waitQueueLen(t, ts.Server, 1)
	})
	t.Run("not during a game, and again after it", func(t *testing.T) {
		ts := newTestServer(t, idle)
		p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
		turn := p.black.recvTurn()
		time.Sleep(testIdle * 7 / 5) // both players are silent
		p.black.send(proto.MoveMsg{Game: turn.Game, Move: turn.Legal[0]})
		turn = p.white.recvTurn()
		p.white.send(proto.MoveMsg{Game: turn.Game, Move: "１一歩(11)"}) // ends the game
		for _, c := range []*client{p.black, p.white} {
			c.recvEnd()
		}
		for _, c := range []*client{p.black, p.white} {
			c.recvError(proto.CodeIdleTimeout)
			c.recvClosed()
		}
	})
}
