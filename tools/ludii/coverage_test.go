package ludii

import (
	"slices"
	"testing"

	"shogello/engine"
)

func TestClassify(t *testing.T) {
	plain := engine.Move{From: 18, To: 9}
	promo := engine.Move{From: 18, To: 9, Promote: true}
	drop := engine.Move{From: engine.NoSquare, To: 9}
	king := engine.Piece{Kind: engine.King, Owner: engine.White}
	cases := []struct {
		name string
		hit  played
		want []category
	}{
		{"quiet move", played{move: plain, legal: []engine.Move{plain}}, nil},
		{"optional promotion", played{move: promo, legal: []engine.Move{plain, promo}}, nil},
		{"forced promotion", played{move: promo, legal: []engine.Move{promo}}, []category{forcedPromotion}},
		{"no moves", played{move: plain, reason: engine.NoMoves}, []category{noMovesEnd}},
		{"stone flips the king", played{move: drop, reason: engine.KingLost}, []category{stoneKingFlip}},
		{"piece flips the king", played{move: plain, reason: engine.KingLost}, nil},
		{"promoting king capture", played{move: promo, legal: []engine.Move{plain, promo}, target: king, reason: engine.KingLost},
			[]category{kingPromoCapture}},
		{"king capture without promotion", played{move: plain, target: king, reason: engine.KingLost}, nil},
		{"ply at the limit", played{move: plain, atLimit: true, reason: engine.MoveLimitReached}, []category{limitPly}},
	}
	for _, c := range cases {
		if got := classify(c.hit); !slices.Equal(got, c.want) {
			t.Errorf("%s: classify = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMissingCategories(t *testing.T) {
	var all tally
	if got := all.missing(); len(got) != int(numCategories) {
		t.Errorf("empty tally: missing = %v", got)
	}
	for c := range numCategories {
		all[c] = 1
	}
	if got := all.missing(); len(got) != 0 {
		t.Errorf("full tally: missing = %v", got)
	}
	all[noMovesEnd] = 0
	if got := all.missing(); !slices.Equal(got, []category{noMovesEnd}) {
		t.Errorf("missing = %v, want %v", got, noMovesEnd)
	}
}

// The fixture reaches the move limit by taking the king without promoting.
func TestCompareGameCountsCategories(t *testing.T) {
	moves, _ := loadMoves(t, limitCapturePath)
	var hits tally
	if err := compareGame(engineGame(t, moves), &hits); err != nil {
		t.Fatal(err)
	}
	if want := (tally{limitPly: 1}); hits != want {
		t.Errorf("tally = %v, want %v", hits, want)
	}
}
