package client

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"shogello/engine"
	"shogello/kifu"
	"shogello/opening"
	"shogello/proto"
)

func testOpenings(t *testing.T, plies int) [][]engine.Move {
	t.Helper()
	o, err := opening.Generate(opening.Config{Count: 3, Plies: plies, Seed: 5})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// parseRecord writes the record of a game and reads it back.
func parseRecord(t *testing.T, res GameResult) []engine.Move {
	t.Helper()
	h := kifu.Header{Stones: engine.DefaultStones, MoveLimit: engine.DefaultMoveLimit}
	_, _, moves, err := kifu.Parse(kifu.Write(h, res.Moves, res.Result))
	if err != nil {
		t.Fatal(err)
	}
	return moves
}

func TestPlayStartsFromOpening(t *testing.T) {
	// An odd number of moves: white is the first to choose.
	o := testOpenings(t, 3)[0]
	res, err := Play(NewRandomAgent(1), NewRandomAgent(2), Options{Opening: o})
	if err != nil {
		t.Fatal(err)
	}
	moves := parseRecord(t, res)
	if len(moves) <= len(o) || !slices.Equal(moves[:len(o)], o) {
		t.Errorf("record %v does not start with the opening %v", moves, o)
	}

	// A loss by the rules of the match keeps the opening in the record.
	res, err = Play(NewRandomAgent(1), illegalAgent{}, Options{Opening: o})
	if err != nil {
		t.Fatal(err)
	}
	if res.Reason != proto.ReasonIllegalMove || len(res.Moves) != len(o) {
		t.Errorf("reason %q, %d moves; want an illegal move after the opening", res.Reason, len(res.Moves))
	}
}

func TestPlayRejectsBadOpening(t *testing.T) {
	bad := []engine.Move{{From: 0, To: 80}}
	if _, err := Play(NewRandomAgent(1), NewRandomAgent(2), Options{Opening: bad}); err == nil {
		t.Error("no error for an illegal opening")
	}
	// The opening uses up the move limit, so there is no game left to play.
	o := testOpenings(t, 3)[0]
	if _, err := Play(NewRandomAgent(1), NewRandomAgent(2), Options{Opening: o, MoveLimit: 3}); err == nil {
		t.Error("no error for an opening that ends the game")
	}
}

func TestMatchOpeningsSwapsColors(t *testing.T) {
	openings := testOpenings(t, 8)
	var games []MatchGame
	opt := Options{OnGame: func(g MatchGame) error { games = append(games, g); return nil }}
	sum, err := MatchOpenings(NewRandomAgent(1), NewRandomAgent(2), openings, opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(games) != 6 || sum.Games() != 6 {
		t.Fatalf("%d games, %d counted; want 6", len(games), sum.Games())
	}
	var want Summary
	for i, g := range games {
		if g.Number != i+1 || g.ABlack != (i%2 == 0) {
			t.Errorf("game %d: number %d, A black %v", i+1, g.Number, g.ABlack)
		}
		o := openings[i/2]
		if moves := parseRecord(t, g.Result); len(moves) < len(o) || !reflect.DeepEqual(moves[:len(o)], o) {
			t.Errorf("game %d: record does not start with opening %d", i+1, i/2+1)
		}
		switch {
		case g.Result.Result == engine.Draw:
			want.Draws++
		case (g.Result.Result == engine.BlackWin) == g.ABlack:
			want.AWins++
		default:
			want.BWins++
		}
	}
	if sum != want {
		t.Errorf("summary %+v, want %+v", sum, want)
	}
}

func TestMatchOpeningsChecksOpeningsFirst(t *testing.T) {
	openings := append(testOpenings(t, 4), []engine.Move{{From: 0, To: 80}})
	games := 0
	opt := Options{OnGame: func(MatchGame) error { games++; return nil }}
	_, err := MatchOpenings(NewRandomAgent(1), NewRandomAgent(2), openings, opt)
	if err == nil || !strings.Contains(err.Error(), "opening 4") || games != 0 {
		t.Errorf("err %v after %d games; want an error naming opening 4 before any game", err, games)
	}
}

func TestMatchOpeningsNeedsOpenings(t *testing.T) {
	if _, err := MatchOpenings(NewRandomAgent(1), NewRandomAgent(2), nil, Options{}); err == nil {
		t.Error("no error without openings")
	}
}
