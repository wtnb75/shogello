package server

import (
	"context"
	"math/rand"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"shogello/proto"
)

// stop stops the server and returns a channel closed once Wait returns.
func (ts *testServer) stop() <-chan struct{} {
	ts.Stop()
	done := make(chan struct{})
	go func() {
		ts.Wait()
		close(done)
	}()
	return done
}

func waitStopped(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the server did not stop")
	}
}

// recvGoingAway expects the server to have closed the connection to stop.
func (c *client) recvGoingAway() {
	c.t.Helper()
	msg, err := c.tryRecv(5 * time.Second)
	if err == nil {
		c.t.Fatalf("expected a closed connection, got %+v", msg)
	}
	if got := websocket.CloseStatus(err); got != websocket.StatusGoingAway {
		c.t.Fatalf("close status = %v (%v), want going away", got, err)
	}
}

func TestQueueAfterStop(t *testing.T) {
	ts := newTestServer(t)
	a, b := ts.dial(t, "alpha"), ts.dial(t, "beta")
	waitStopped(t, ts.stop())
	a.send(proto.Queue{})
	a.recvGoingAway()
	b.send(proto.Queue{})
	b.recvGoingAway()
	if n := ts.queueLen(); n != 0 {
		t.Errorf("queue length = %d, want 0", n)
	}
}

func TestStopClosesQueued(t *testing.T) {
	ts := newTestServer(t)
	a := ts.dial(t, "alpha")
	a.send(proto.Queue{})
	waitQueueLen(t, ts.Server, 1)
	done := ts.stop()
	a.recvGoingAway()
	waitStopped(t, done)
}

func TestStopClosesFinishedPlayers(t *testing.T) {
	ts := newTestServer(t, func(c *Config) { c.MoveTimeout = 100 * time.Millisecond })
	p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
	p.black.recvTurn()
	p.black.recvEnd() // timeout
	p.white.recvEnd()

	done := ts.stop()
	p.black.recvGoingAway()
	p.white.recvGoingAway()
	waitStopped(t, done)
}

func TestStopLetsRunningGameFinish(t *testing.T) {
	ts := newTestServer(t)
	p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
	done := ts.stop()
	select {
	case <-done:
		t.Fatal("stopped while a game is running")
	case <-time.After(100 * time.Millisecond):
	}

	var wg sync.WaitGroup
	var ends [2]proto.End
	for i, c := range []*client{p.black, p.white} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ends[i] = autoplay(c, rand.New(rand.NewSource(int64(i))))
			if _, err := c.tryRecv(5 * time.Second); websocket.CloseStatus(err) != websocket.StatusGoingAway {
				t.Errorf("after end: %v, want close status going away", err)
			}
		}()
	}
	wg.Wait()
	waitStopped(t, done)

	if ends[0].Game != p.blackM.Game || ends[1].Game != p.blackM.Game {
		t.Fatalf("ends = %+v", ends)
	}
	switch ends[0].Reason {
	case proto.ReasonKingCaptured, proto.ReasonMoveLimit, proto.ReasonNoMoves:
	default:
		t.Errorf("reason = %q: the game was not played out", ends[0].Reason)
	}
	if _, err := os.Stat(ends[0].KifuPath); err != nil {
		t.Errorf("kifu not saved: %v", err)
	}
	if recs := readRecords(t, ts.dir); len(recs) != 1 || recs[0].Game != p.blackM.Game || recs[0].Result != ends[0].Result {
		t.Errorf("results.jsonl = %+v", recs)
	}
}

func TestStopReturnsWhileClientsKeepQueueing(t *testing.T) {
	ts := newTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	games := make(chan struct{}, 1024)
	for i, name := range []string{"a", "b", "c", "d"} {
		c := ts.dial(t, name)
		rng := rand.New(rand.NewSource(int64(i)))
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Queue again after every game, and in the middle of one, until the
			// server closes the connection.
			send := func(msg any) bool {
				data, err := proto.Encode(msg)
				return err == nil && c.ws.Write(ctx, websocket.MessageText, data) == nil
			}
			send(proto.Queue{})
			for {
				_, data, err := c.ws.Read(ctx)
				if err != nil {
					if got := websocket.CloseStatus(err); got != websocket.StatusGoingAway {
						t.Errorf("%s: %v, want close status going away", name, err)
					}
					return
				}
				msg, err := proto.Decode(data)
				if err != nil {
					t.Error(err)
					return
				}
				switch m := msg.(type) {
				case proto.Turn:
					if rng.Intn(10) == 0 {
						send(proto.Queue{})
					}
					send(proto.MoveMsg{Game: m.Game, Move: m.Legal[rng.Intn(len(m.Legal))]})
				case proto.End:
					select {
					case games <- struct{}{}:
					default:
					}
					send(proto.Queue{})
				}
			}
		}()
	}
	for range 8 { // four games, seen by both players
		select {
		case <-games:
		case <-ctx.Done():
			t.Fatal("no games were played")
		}
	}
	waitStopped(t, ts.stop())
	wg.Wait()
}

// queueStalled queues a client that never reads after the upgrade.
func (ts *testServer) queueStalled(t *testing.T) {
	t.Helper()
	nc, _ := ts.dialTCP(t)
	for _, msg := range []any{proto.Hello{Name: "stalled", Protocol: proto.Version}, proto.Queue{}} {
		data, err := proto.Encode(msg)
		if err != nil {
			t.Fatal(err)
		}
		// A short masked text frame with a zero mask.
		frame := append([]byte{0x81, 0x80 | byte(len(data)), 0, 0, 0, 0}, data...)
		if _, err := nc.Write(frame); err != nil {
			t.Fatal(err)
		}
	}
	waitQueueLen(t, ts.Server, 1)
}

// A client that does not take what is queued for it must not delay the stop.
func TestStopDoesNotWaitForStalledClient(t *testing.T) {
	ts := newTestServer(t, func(c *Config) { c.closeTimeout = 200 * time.Millisecond })
	ts.queueStalled(t)
	ts.mu.Lock()
	for range 4 { // far more than the socket buffers hold
		ts.queue[0].push(make([]byte, 8<<20))
	}
	ts.mu.Unlock()

	select {
	case <-ts.stop():
	case <-time.After(5 * time.Second):
		t.Fatal("the stalled client delays the stop")
	}
}

// A client whose send buffer overflows is dropped, even by a push made with
// Server.mu held.
func TestFullBufferDropsClient(t *testing.T) {
	ts := newTestServer(t)
	ts.queueStalled(t)
	ts.mu.Lock()
	c := ts.queue[0]
	c.push(make([]byte, 8<<20)) // blocks the writer
	for range 2 * cap(c.out) {  // the writer may still take a few
		c.push([]byte("x"))
	}
	ts.mu.Unlock()

	// Well before the write timeout of writeLoop would close it anyway.
	select {
	case <-c.done:
	case <-time.After(3 * time.Second):
		t.Fatal("the client with a full buffer was not disconnected")
	}
	waitQueueLen(t, ts.Server, 0)
}
