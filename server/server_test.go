package server

import (
	"context"
	"math/rand"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"shogello/kifu"
	"shogello/proto"
)

type testServer struct {
	*Server
	url string
	dir string
}

func newTestServer(t *testing.T, mutate ...func(*Config)) *testServer {
	t.Helper()
	dir := t.TempDir()
	cfg := Config{DataDir: dir, Stones: 10, MoveLimit: 100, MoveTimeout: 5 * time.Second}
	for _, f := range mutate {
		f(&cfg)
	}
	srv := New(cfg)
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	// Runs after the clients' cleanups (LIFO): their disconnects end the games,
	// which must be saved before the temp dir is removed.
	t.Cleanup(srv.Wait)
	return &testServer{Server: srv, url: "ws" + strings.TrimPrefix(hs.URL, "http") + "/ws", dir: dir}
}

type client struct {
	t  *testing.T
	ws *websocket.Conn
}

func (ts *testServer) dialRaw(t *testing.T) *client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, ts.url, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	return &client{t: t, ws: ws}
}

// dial connects and completes the hello/welcome exchange.
func (ts *testServer) dial(t *testing.T, name string) *client {
	t.Helper()
	c := ts.dialRaw(t)
	c.send(proto.Hello{Name: name, Protocol: proto.Version})
	if _, ok := c.recv().(proto.Welcome); !ok {
		t.Fatalf("%s: expected welcome", name)
	}
	return c
}

func (c *client) sendRaw(data string) {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.ws.Write(ctx, websocket.MessageText, []byte(data)); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) send(msg any) {
	c.t.Helper()
	data, err := proto.Encode(msg)
	if err != nil {
		c.t.Fatal(err)
	}
	c.sendRaw(string(data))
}

func (c *client) recv() any {
	c.t.Helper()
	msg, err := c.tryRecv(5 * time.Second)
	if err != nil {
		c.t.Fatalf("recv: %v", err)
	}
	return msg
}

func (c *client) tryRecv(d time.Duration) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	_, data, err := c.ws.Read(ctx)
	if err != nil {
		return nil, err
	}
	return proto.Decode(data)
}

func (c *client) recvError(code string) {
	c.t.Helper()
	e, ok := c.recv().(proto.ErrorMsg)
	if !ok || e.Code != code {
		c.t.Fatalf("expected error %q, got %+v", code, e)
	}
}

func (c *client) recvTurn() proto.Turn {
	c.t.Helper()
	m, ok := c.recv().(proto.Turn)
	if !ok {
		c.t.Fatalf("expected turn, got %+v", m)
	}
	return m
}

func (c *client) recvEnd() proto.End {
	c.t.Helper()
	m, ok := c.recv().(proto.End)
	if !ok {
		c.t.Fatalf("expected end, got %+v", m)
	}
	return m
}

type pair struct {
	black, white   *client
	blackName      string
	whiteName      string
	blackM, whiteM proto.Matched
}

// match queues two clients and sorts them by the color the server gave them.
func match(t *testing.T, a, b *client, an, bn string) pair {
	t.Helper()
	a.send(proto.Queue{})
	b.send(proto.Queue{})
	am, ok1 := a.recv().(proto.Matched)
	bm, ok2 := b.recv().(proto.Matched)
	if !ok1 || !ok2 {
		t.Fatal("expected matched for both")
	}
	if am.Game != bm.Game || am.Color == bm.Color || am.Opponent != bn || bm.Opponent != an {
		t.Fatalf("inconsistent matches: %+v / %+v", am, bm)
	}
	if am.Color == proto.ColorBlack {
		return pair{a, b, an, bn, am, bm}
	}
	return pair{b, a, bn, an, bm, am}
}

func autoplay(c *client, rng *rand.Rand) proto.End {
	for {
		switch m := c.recv().(type) {
		case proto.Turn:
			c.send(proto.MoveMsg{Game: m.Game, Move: m.Legal[rng.Intn(len(m.Legal))]})
		case proto.End:
			return m
		default:
			c.t.Errorf("unexpected message %+v", m)
			return proto.End{}
		}
	}
}

func TestTwoClientsPlayToEnd(t *testing.T) {
	ts := newTestServer(t)
	a, b := ts.dial(t, "alpha"), ts.dial(t, "beta")
	p := match(t, a, b, "alpha", "beta")
	if p.blackM.Stones != 10 || p.blackM.MoveLimit != 100 || p.blackM.MoveTimeoutMs != 5000 {
		t.Errorf("matched parameters = %+v", p.blackM)
	}

	var wg sync.WaitGroup
	var endB, endW proto.End
	wg.Add(2)
	go func() { defer wg.Done(); endB = autoplay(p.black, rand.New(rand.NewSource(1))) }()
	go func() { defer wg.Done(); endW = autoplay(p.white, rand.New(rand.NewSource(2))) }()
	wg.Wait()

	if !reflect.DeepEqual(endB, endW) || endB.Game != p.blackM.Game {
		t.Fatalf("ends differ: %+v vs %+v", endB, endW)
	}
	switch endB.Reason {
	case proto.ReasonKingCaptured, proto.ReasonMoveLimit, proto.ReasonNoMoves:
	default:
		t.Errorf("reason = %q", endB.Reason)
	}
	data, err := os.ReadFile(endB.KifuPath)
	if err != nil {
		t.Fatal(err)
	}
	state, h, _, err := kifu.Parse(string(data))
	if err != nil {
		t.Fatalf("saved kifu does not parse: %v", err)
	}
	if h.Black != p.blackName || h.White != p.whiteName {
		t.Errorf("kifu names = %q/%q, want %q/%q", h.Black, h.White, p.blackName, p.whiteName)
	}
	if state.Result().String() != endB.Result {
		t.Errorf("kifu result %v, end says %s", state.Result(), endB.Result)
	}
	recs := readRecords(t, ts.dir)
	if len(recs) != 1 || recs[0].Game != endB.Game || recs[0].Reason != endB.Reason || recs[0].Result != endB.Result {
		t.Errorf("results.jsonl = %+v", recs)
	}
}

func TestIllegalMoveLoses(t *testing.T) {
	ts := newTestServer(t)
	p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
	turn := p.black.recvTurn()
	p.black.send(proto.MoveMsg{Game: turn.Game, Move: "１一歩(11)"})

	for _, c := range []*client{p.black, p.white} {
		end := c.recvEnd()
		if end.Result != proto.ResultWhite || end.Reason != proto.ReasonIllegalMove {
			t.Errorf("end = %+v, want white wins by illegal_move", end)
		}
	}
	data, _ := os.ReadFile(readRecords(t, ts.dir)[0].KifuPath)
	if !strings.HasSuffix(string(data), "手数----指手---------\nまで0手で後手の勝ち\n# 理由：反則") {
		t.Errorf("an illegal move must not be recorded:\n%s", data)
	}
}

func TestMoveInLegalListButWrongNotation(t *testing.T) {
	ts := newTestServer(t)
	p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
	turn := p.black.recvTurn()
	p.black.send(proto.MoveMsg{Game: turn.Game, Move: "7六歩(77)"}) // ASCII digit: not canonical
	if end := p.black.recvEnd(); end.Reason != proto.ReasonIllegalMove {
		t.Errorf("end = %+v", end)
	}
}

func TestTimeout(t *testing.T) {
	ts := newTestServer(t, func(c *Config) { c.MoveTimeout = 100 * time.Millisecond })
	p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
	p.black.recvTurn() // and never answers
	for _, c := range []*client{p.black, p.white} {
		end := c.recvEnd()
		if end.Result != proto.ResultWhite || end.Reason != proto.ReasonTimeout {
			t.Errorf("end = %+v, want white wins by timeout", end)
		}
	}
	checkReasonLine(t, ts, "# 理由：時間切れ")
}

// checkReasonLine checks that the record of the only game ends with line.
func checkReasonLine(t *testing.T, ts *testServer, line string) {
	t.Helper()
	data, err := os.ReadFile(readRecords(t, ts.dir)[0].KifuPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(data), "\n"+line) {
		t.Errorf("kifu lacks the line %q:\n%s", line, data)
	}
}

func TestDisconnectMidGame(t *testing.T) {
	t.Run("player on move leaves", func(t *testing.T) {
		ts := newTestServer(t)
		p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
		p.black.recvTurn()
		_ = p.black.ws.Close(websocket.StatusNormalClosure, "bye")
		end := p.white.recvEnd()
		if end.Result != proto.ResultWhite || end.Reason != proto.ReasonDisconnect {
			t.Errorf("end = %+v", end)
		}
		if recs := readRecords(t, ts.dir); len(recs) != 1 || recs[0].Reason != proto.ReasonDisconnect {
			t.Errorf("records = %+v", recs)
		}
		checkReasonLine(t, ts, "# 理由：切断")
	})
	t.Run("waiting player leaves", func(t *testing.T) {
		ts := newTestServer(t)
		p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
		p.black.recvTurn()
		_ = p.white.ws.Close(websocket.StatusNormalClosure, "bye")
		end := p.black.recvEnd()
		if end.Result != proto.ResultBlack || end.Reason != proto.ReasonDisconnect {
			t.Errorf("end = %+v", end)
		}
	})
}

func waitQueueLen(t *testing.T, s *Server, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for s.queueLen() != want {
		if time.Now().After(deadline) {
			t.Fatalf("queue length = %d, want %d", s.queueLen(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestQueueAndMessageEdgeCases(t *testing.T) {
	t.Run("queue before hello", func(t *testing.T) {
		ts := newTestServer(t)
		c := ts.dialRaw(t)
		c.send(proto.Queue{})
		c.recvError(proto.CodeNotReady)
		c.send(proto.Hello{Name: "late", Protocol: proto.Version})
		if _, ok := c.recv().(proto.Welcome); !ok {
			t.Fatal("hello must still work after an early queue")
		}
	})
	t.Run("malformed json", func(t *testing.T) {
		ts := newTestServer(t)
		c := ts.dial(t, "alpha")
		c.sendRaw("{")
		c.recvError(proto.CodeBadMessage)
		c.sendRaw(`{"type":"dance"}`)
		c.recvError(proto.CodeBadMessage)
		c.send(proto.Welcome{Session: "x"}) // a server-only message
		c.recvError(proto.CodeBadMessage)
		c.send(proto.Hello{Name: "again", Protocol: proto.Version})
		c.recvError(proto.CodeBadMessage)
		c.send(proto.Queue{}) // the connection still works
		waitQueueLen(t, ts.Server, 1)
	})
	t.Run("double queue", func(t *testing.T) {
		ts := newTestServer(t)
		a, b := ts.dial(t, "alpha"), ts.dial(t, "beta")
		a.send(proto.Queue{})
		a.send(proto.Queue{})
		a.recvError(proto.CodeBusy)
		b.send(proto.Queue{})
		if m, ok := a.recv().(proto.Matched); !ok || m.Opponent != "beta" {
			t.Fatalf("a must be matched with b, got %+v", m)
		}
		if m, ok := b.recv().(proto.Matched); !ok || m.Opponent != "alpha" {
			t.Fatalf("b must be matched with a, got %+v", m)
		}
	})
	t.Run("client that left the queue is not matched", func(t *testing.T) {
		ts := newTestServer(t)
		a := ts.dial(t, "alpha")
		a.send(proto.Queue{})
		waitQueueLen(t, ts.Server, 1)
		_ = a.ws.Close(websocket.StatusNormalClosure, "bye")
		waitQueueLen(t, ts.Server, 0)
		match(t, ts.dial(t, "beta"), ts.dial(t, "gamma"), "beta", "gamma")
	})
	t.Run("queue during a game", func(t *testing.T) {
		ts := newTestServer(t)
		p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
		turn := p.black.recvTurn()
		p.black.send(proto.Queue{})
		p.black.recvError(proto.CodeBusy)
		p.black.send(proto.MoveMsg{Game: turn.Game, Move: turn.Legal[0]})
		p.white.recvTurn() // the game went on
	})
	t.Run("move out of turn", func(t *testing.T) {
		ts := newTestServer(t)
		p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
		turn := p.black.recvTurn()
		p.white.send(proto.MoveMsg{Game: turn.Game, Move: "３四歩(33)"})
		p.white.recvError(proto.CodeNotYourTurn)
		p.black.send(proto.MoveMsg{Game: turn.Game, Move: turn.Legal[0]})
		p.white.recvTurn()
	})
	t.Run("unknown game id", func(t *testing.T) {
		ts := newTestServer(t)
		p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
		turn := p.black.recvTurn()
		p.black.send(proto.MoveMsg{Game: "nope", Move: turn.Legal[0]})
		p.black.recvError(proto.CodeUnknownGame)
		p.black.send(proto.MoveMsg{Game: turn.Game, Move: turn.Legal[0]})
		p.white.recvTurn()
	})
	t.Run("move without a game", func(t *testing.T) {
		ts := newTestServer(t)
		c := ts.dial(t, "alpha")
		c.send(proto.MoveMsg{Game: "g", Move: "７六歩(77)"})
		c.recvError(proto.CodeUnknownGame)
	})
}

func TestRematch(t *testing.T) {
	ts := newTestServer(t, func(c *Config) { c.MoveTimeout = 100 * time.Millisecond })
	a, b := ts.dial(t, "alpha"), ts.dial(t, "beta")
	first := match(t, a, b, "alpha", "beta")
	first.black.recvTurn()
	first.black.recvEnd() // timeout
	first.white.recvEnd()

	second := match(t, a, b, "alpha", "beta")
	if second.blackM.Game == first.blackM.Game {
		t.Error("a rematch needs a new game id")
	}
}

func TestKifuFilesAreCreatedUnderDataDir(t *testing.T) {
	ts := newTestServer(t, func(c *Config) {
		c.DataDir = filepath.Join(c.DataDir, "not", "yet")
		c.MoveTimeout = 50 * time.Millisecond
	})
	p := match(t, ts.dial(t, "alpha"), ts.dial(t, "beta"), "alpha", "beta")
	p.black.recvTurn()
	end := p.black.recvEnd()
	if _, err := os.Stat(end.KifuPath); err != nil {
		t.Errorf("kifu not written for a timed-out game: %v", err)
	}
}
