package client

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"shogello/engine"
	"shogello/kifu"
	"shogello/proto"
	"shogello/server"
)

func testOptions() Options {
	return Options{Stones: 10, MoveLimit: 100}
}

func TestPlayRandomGames(t *testing.T) {
	for i := 0; i < 200; i++ {
		res, err := Play(NewRandomAgent(int64(2*i)), NewRandomAgent(int64(2*i+1)), testOptions())
		if err != nil {
			t.Fatalf("game %d: %v", i, err)
		}
		if res.Result == engine.Ongoing || len(res.Moves) == 0 {
			t.Fatalf("game %d did not finish: %+v", i, res)
		}
		switch res.Reason {
		case proto.ReasonKingCaptured, proto.ReasonMoveLimit, proto.ReasonNoMoves:
		default:
			t.Fatalf("game %d: reason %q", i, res.Reason)
		}
		text := kifu.Write(kifu.Header{Stones: 10, MoveLimit: 100, Black: "a", White: "b"}, res.Moves, res.Result)
		st, _, _, err := kifu.Parse(text)
		if err != nil || st.Result() != res.Result {
			t.Fatalf("game %d: kifu does not replay: %v (result %v vs %v)", i, err, st.Result(), res.Result)
		}
	}
}

func TestPlayIsReproducible(t *testing.T) {
	a, _ := Play(NewRandomAgent(1), NewRandomAgent(2), testOptions())
	b, _ := Play(NewRandomAgent(1), NewRandomAgent(2), testOptions())
	if strings.Join(a.Moves, ",") != strings.Join(b.Moves, ",") {
		t.Error("the same seeds must give the same game")
	}
}

// slowAgent ignores its context and answers late.
type slowAgent struct {
	delay time.Duration
	inner Agent
}

func (a slowAgent) Choose(ctx context.Context, s *engine.State, legal []engine.Move) (engine.Move, error) {
	time.Sleep(a.delay)
	return a.inner.Choose(ctx, s, legal)
}

func TestPlayTimeout(t *testing.T) {
	opt := testOptions()
	opt.MoveTimeout = 50 * time.Millisecond
	res, err := Play(slowAgent{delay: 500 * time.Millisecond, inner: NewRandomAgent(1)}, NewRandomAgent(2), opt)
	if err != nil {
		t.Fatal(err)
	}
	if res.Result != engine.WhiteWin || res.Reason != proto.ReasonTimeout || len(res.Moves) != 0 {
		t.Errorf("result = %+v, want white wins by timeout on move 1", res)
	}
}

// ctxAgent honors the deadline and reports its context error.
type ctxAgent struct{}

func (ctxAgent) Choose(ctx context.Context, _ *engine.State, _ []engine.Move) (engine.Move, error) {
	<-ctx.Done()
	return engine.Move{}, ctx.Err()
}

func TestPlayAgentThatGivesUpAtDeadlineLosesOnTime(t *testing.T) {
	opt := testOptions()
	opt.MoveTimeout = 50 * time.Millisecond
	res, err := Play(NewRandomAgent(1), ctxAgent{}, opt)
	if err != nil {
		t.Fatal(err)
	}
	if res.Result != engine.BlackWin || res.Reason != proto.ReasonTimeout {
		t.Errorf("result = %+v, want black wins by timeout", res)
	}
}

type illegalAgent struct{}

func (illegalAgent) Choose(context.Context, *engine.State, []engine.Move) (engine.Move, error) {
	return engine.Move{From: 0, To: 80}, nil
}

func TestPlayIllegalMoveLoses(t *testing.T) {
	res, err := Play(illegalAgent{}, NewRandomAgent(1), testOptions())
	if err != nil {
		t.Fatal(err)
	}
	if res.Result != engine.WhiteWin || res.Reason != proto.ReasonIllegalMove {
		t.Errorf("result = %+v", res)
	}
}

func TestMatchSwapsColors(t *testing.T) {
	var mu sync.Mutex
	blackA, blackB := 0, 0
	games := 10
	a := &countingAgent{inner: NewRandomAgent(1), mu: &mu, blackGames: &blackA}
	b := &countingAgent{inner: NewRandomAgent(2), mu: &mu, blackGames: &blackB}
	sum, err := Match(a, b, games, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	if blackA != 5 || blackB != 5 {
		t.Errorf("black games: a=%d b=%d, want 5 each", blackA, blackB)
	}
	if sum.AWins+sum.BWins+sum.Draws != games {
		t.Errorf("summary = %+v, want %d games in total", sum, games)
	}
}

// countingAgent counts the games in which it moved first (played black).
type countingAgent struct {
	inner      Agent
	mu         *sync.Mutex
	blackGames *int
}

func (a *countingAgent) Choose(ctx context.Context, s *engine.State, legal []engine.Move) (engine.Move, error) {
	if s.Ply() == 0 {
		a.mu.Lock()
		*a.blackGames++
		a.mu.Unlock()
	}
	return a.inner.Choose(ctx, s, legal)
}

func TestMatchSummaryCountsByAgent(t *testing.T) {
	// A random agent against one that always loses on time must win every game, in either color.
	opt := testOptions()
	opt.MoveTimeout = 20 * time.Millisecond
	sum, err := Match(NewRandomAgent(1), ctxAgent{}, 6, opt)
	if err != nil {
		t.Fatal(err)
	}
	if sum.AWins != 6 || sum.BWins != 0 || sum.Draws != 0 {
		t.Errorf("summary = %+v, want A to win all 6", sum)
	}
}

func TestRunAgainstServer(t *testing.T) {
	srv := server.New(server.Config{DataDir: t.TempDir(), Stones: 10, MoveLimit: 100, MoveTimeout: 5 * time.Second})
	hs := httptest.NewServer(srv.Handler())
	defer hs.Close()
	defer srv.Wait()
	url := "ws" + strings.TrimPrefix(hs.URL, "http") + "/ws"

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	const games = 4
	var wg sync.WaitGroup
	var ra, rb []GameResult
	var ea, eb error
	wg.Add(2)
	go func() { defer wg.Done(); ra, ea = Run(ctx, url, "alpha", NewRandomAgent(1), games) }()
	go func() { defer wg.Done(); rb, eb = Run(ctx, url, "beta", NewRandomAgent(2), games) }()
	wg.Wait()
	if ea != nil || eb != nil {
		t.Fatalf("Run errors: %v / %v", ea, eb)
	}
	if len(ra) != games || len(rb) != games {
		t.Fatalf("games played: %d / %d, want %d", len(ra), len(rb), games)
	}
	for i := range ra {
		if ra[i].Game == "" || ra[i].Game != rb[i].Game || ra[i].Result != rb[i].Result || ra[i].Reason != rb[i].Reason {
			t.Errorf("game %d: results differ: %+v vs %+v", i, ra[i], rb[i])
		}
		if ra[i].KifuPath == "" {
			t.Errorf("game %d: no kifu path", i)
		}
	}
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	srv := server.New(server.Config{DataDir: t.TempDir(), Stones: 10, MoveLimit: 100})
	hs := httptest.NewServer(srv.Handler())
	defer hs.Close()
	defer srv.Wait()
	url := "ws" + strings.TrimPrefix(hs.URL, "http") + "/ws"

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	// No opponent ever arrives: Run must return when the context ends.
	if _, err := Run(ctx, url, "lonely", NewRandomAgent(1), 1); err == nil {
		t.Error("Run must fail when its context is cancelled")
	}
}

func TestRunRejectsBadURL(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := Run(ctx, "ws://127.0.0.1:1/ws", "x", NewRandomAgent(1), 1); err == nil {
		t.Error("Run must fail when the server is unreachable")
	}
}
