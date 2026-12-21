package engine

import (
	"fmt"
	"slices"
	"sort"
	"testing"
)

type pl struct {
	x, y int
	k    Kind
	c    Color
}

// setup builds a position containing only the given pieces.
func setup(turn Color, stones int, ps ...pl) *State {
	s := &State{moveLimit: DefaultMoveLimit, turn: turn}
	s.stones = [2]int{stones, stones}
	for _, p := range ps {
		s.board[sq(p.x, p.y)] = Piece{p.k, p.c}
	}
	return s
}

func destSet(moves []Move, from Square) []string {
	seen := map[string]bool{}
	for _, m := range moves {
		if m.From == from {
			x, y := m.To.XY()
			seen[fmt.Sprintf("%d,%d", x, y)] = true
		}
	}
	var out []string
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func strs(pairs ...[2]int) []string {
	var out []string
	for _, p := range pairs {
		out = append(out, fmt.Sprintf("%d,%d", p[0], p[1]))
	}
	sort.Strings(out)
	return out
}

func TestLegalInitial(t *testing.T) {
	s := NewGame(10, 100)
	moves := s.Legal()
	if len(moves) != 30 {
		t.Fatalf("initial legal moves = %d, want 30", len(moves))
	}
	for _, m := range moves {
		if m.IsDrop() {
			t.Errorf("unexpected drop in initial position: %+v", m)
		}
	}
}

func TestPieceMoves(t *testing.T) {
	type P = [2]int
	line := func(x, y, dx, dy, n int) []P {
		var out []P
		for i := 1; i <= n; i++ {
			out = append(out, P{x + dx*i, y + dy*i})
		}
		return out
	}
	cat := func(parts ...[]P) []string {
		var all []P
		for _, p := range parts {
			all = append(all, p...)
		}
		return strs(all...)
	}
	cases := []struct {
		name   string
		turn   Color
		pieces []pl
		from   P
		want   []string
	}{
		{"pawn forward", Black, []pl{{4, 4, Pawn, Black}}, P{4, 4}, strs(P{4, 3})},
		{"pawn blocked by own", Black, []pl{{4, 4, Pawn, Black}, {4, 3, Gold, Black}}, P{4, 4}, nil},
		{"pawn captures forward", Black, []pl{{4, 4, Pawn, Black}, {4, 3, Pawn, White}}, P{4, 4}, strs(P{4, 3})},
		{"two pawns on one file both move", Black, []pl{{4, 4, Pawn, Black}, {4, 6, Pawn, Black}}, P{4, 6}, strs(P{4, 5})},
		{"white pawn moves down", White, []pl{{4, 4, Pawn, White}}, P{4, 4}, strs(P{4, 5})},
		{"knight jumps", Black, []pl{{4, 4, Knight, Black}, {4, 3, Pawn, Black}, {4, 2, Pawn, White}}, P{4, 4}, strs(P{3, 2}, P{5, 2})},
		{"knight blocked by own at target", Black, []pl{{4, 4, Knight, Black}, {3, 2, Pawn, Black}}, P{4, 4}, strs(P{5, 2})},
		{"knight captures", Black, []pl{{4, 4, Knight, Black}, {5, 2, Pawn, White}}, P{4, 4}, strs(P{3, 2}, P{5, 2})},
		{"knight near top edge", Black, []pl{{4, 1, Knight, Black}}, P{4, 1}, nil},
		{"knight on left edge", Black, []pl{{0, 4, Knight, Black}}, P{0, 4}, strs(P{1, 2})},
		{"white knight moves down", White, []pl{{4, 4, Knight, White}}, P{4, 4}, strs(P{3, 6}, P{5, 6})},
		{"lance slides", Black, []pl{{4, 4, Lance, Black}}, P{4, 4}, cat(line(4, 4, 0, -1, 4))},
		{"lance stops at enemy", Black, []pl{{4, 4, Lance, Black}, {4, 2, Pawn, White}}, P{4, 4}, strs(P{4, 3}, P{4, 2})},
		{"rook blocked and capturing", Black, []pl{{4, 4, Rook, Black}, {4, 2, Pawn, Black}, {6, 4, Pawn, White}}, P{4, 4},
			cat([]P{{4, 3}}, []P{{5, 4}, {6, 4}}, line(4, 4, -1, 0, 4), line(4, 4, 0, 1, 4))},
		{"bishop alone", Black, []pl{{4, 4, Bishop, Black}}, P{4, 4},
			cat(line(4, 4, -1, -1, 4), line(4, 4, 1, -1, 4), line(4, 4, -1, 1, 4), line(4, 4, 1, 1, 4))},
		{"dragon", Black, []pl{{4, 4, Dragon, Black}}, P{4, 4},
			cat(line(4, 4, 0, -1, 4), line(4, 4, 0, 1, 4), line(4, 4, -1, 0, 4), line(4, 4, 1, 0, 4),
				[]P{{3, 3}, {5, 3}, {3, 5}, {5, 5}})},
		{"horse", Black, []pl{{4, 4, Horse, Black}}, P{4, 4},
			cat(line(4, 4, -1, -1, 4), line(4, 4, 1, -1, 4), line(4, 4, -1, 1, 4), line(4, 4, 1, 1, 4),
				[]P{{4, 3}, {4, 5}, {3, 4}, {5, 4}})},
		{"silver", Black, []pl{{4, 4, Silver, Black}}, P{4, 4}, strs(P{4, 3}, P{3, 3}, P{5, 3}, P{3, 5}, P{5, 5})},
		{"gold", Black, []pl{{4, 4, Gold, Black}}, P{4, 4}, strs(P{4, 3}, P{3, 3}, P{5, 3}, P{3, 4}, P{5, 4}, P{4, 5})},
		{"white gold", White, []pl{{4, 4, Gold, White}}, P{4, 4}, strs(P{4, 5}, P{3, 5}, P{5, 5}, P{3, 4}, P{5, 4}, P{4, 3})},
		{"tokin moves like gold", Black, []pl{{4, 4, Tokin, Black}}, P{4, 4}, strs(P{4, 3}, P{3, 3}, P{5, 3}, P{3, 4}, P{5, 4}, P{4, 5})},
		{"king", Black, []pl{{4, 4, King, Black}}, P{4, 4}, strs(P{3, 3}, P{4, 3}, P{5, 3}, P{3, 4}, P{5, 4}, P{3, 5}, P{4, 5}, P{5, 5})},
		{"stone never moves", Black, []pl{{4, 4, Stone, Black}}, P{4, 4}, nil},
		{"enemy stone is capturable", Black, []pl{{4, 4, Pawn, Black}, {4, 3, Stone, White}}, P{4, 4}, strs(P{4, 3})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := setup(c.turn, 0, c.pieces...)
			got := destSet(s.Legal(), sq(c.from[0], c.from[1]))
			if !slices.Equal(got, c.want) {
				t.Errorf("destinations = %v, want %v", got, c.want)
			}
		})
	}
}

func TestPromotionOptions(t *testing.T) {
	const (
		none   = "none"
		both   = "both"
		forced = "forced"
	)
	type P = [2]int
	cases := []struct {
		name     string
		color    Color
		kind     Kind
		from, to P
		want     string
	}{
		{"black pawn enters zone", Black, Pawn, P{4, 3}, P{4, 2}, both},
		{"black pawn outside zone", Black, Pawn, P{4, 4}, P{4, 3}, none},
		{"black pawn last rank", Black, Pawn, P{4, 1}, P{4, 0}, forced},
		{"black silver enters zone", Black, Silver, P{4, 3}, P{4, 2}, both},
		{"black silver leaves zone", Black, Silver, P{4, 2}, P{3, 3}, both},
		{"black silver outside zone", Black, Silver, P{4, 4}, P{4, 3}, none},
		{"black knight enters zone", Black, Knight, P{4, 4}, P{3, 2}, both},
		{"black knight last two ranks", Black, Knight, P{4, 3}, P{3, 1}, forced},
		{"black knight outside zone", Black, Knight, P{4, 5}, P{3, 3}, none},
		{"black lance enters zone", Black, Lance, P{4, 4}, P{4, 2}, both},
		{"black lance second rank", Black, Lance, P{4, 4}, P{4, 1}, both},
		{"black lance last rank", Black, Lance, P{4, 4}, P{4, 0}, forced},
		{"black lance outside zone", Black, Lance, P{4, 4}, P{4, 3}, none},
		{"black rook enters zone", Black, Rook, P{4, 4}, P{4, 2}, both},
		{"black rook leaves zone", Black, Rook, P{0, 2}, P{0, 3}, both},
		{"black rook outside zone", Black, Rook, P{4, 4}, P{3, 4}, none},
		{"black bishop enters zone", Black, Bishop, P{4, 4}, P{2, 2}, both},
		{"black gold never promotes", Black, Gold, P{4, 3}, P{4, 2}, none},
		{"black dragon never promotes", Black, Dragon, P{4, 3}, P{4, 2}, none},
		{"white pawn enters zone", White, Pawn, P{4, 5}, P{4, 6}, both},
		{"white pawn last rank", White, Pawn, P{4, 7}, P{4, 8}, forced},
		{"white knight enters zone", White, Knight, P{4, 4}, P{3, 6}, both},
		{"white knight last two ranks", White, Knight, P{4, 5}, P{3, 7}, forced},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := setup(c.color, 0, pl{c.from[0], c.from[1], c.kind, c.color})
			from, to := sq(c.from[0], c.from[1]), sq(c.to[0], c.to[1])
			var plain, promoted bool
			for _, m := range s.Legal() {
				if m.From == from && m.To == to {
					if m.Promote {
						promoted = true
					} else {
						plain = true
					}
				}
			}
			got := none
			switch {
			case plain && promoted:
				got = both
			case promoted:
				got = forced
			case !plain:
				got = "missing"
			}
			if got != c.want {
				t.Errorf("promotion options = %s, want %s", got, c.want)
			}
		})
	}
}

func TestStoneDrops(t *testing.T) {
	pieces := []pl{{0, 4, Gold, Black}, {1, 4, Pawn, White}}

	s := setup(Black, 1, pieces...)
	var drops []Move
	for _, m := range s.Legal() {
		if m.IsDrop() {
			drops = append(drops, m)
		}
	}
	want := []Move{{From: NoSquare, To: sq(2, 4)}}
	if !slices.Equal(drops, want) {
		t.Errorf("drops = %+v, want %+v (only squares that flip something)", drops, want)
	}

	s = setup(Black, 0, pieces...)
	for _, m := range s.Legal() {
		if m.IsDrop() {
			t.Errorf("drop with no stones in hand: %+v", m)
		}
	}
}

func TestStoneDropFlipsStonesAndKingsLine(t *testing.T) {
	// A run of enemy king + stone between the drop and a friendly stone is flippable.
	s := setup(Black, 1, pl{0, 4, Stone, Black}, pl{1, 4, King, White}, pl{2, 4, Stone, White})
	found := false
	for _, m := range s.Legal() {
		if m.IsDrop() && m.To == sq(3, 4) {
			found = true
		}
	}
	if !found {
		t.Error("drop at (3,4) should be legal: it flips a king and a stone")
	}
}

func TestLegalIsSorted(t *testing.T) {
	moves := NewGame(10, 100).Legal()
	sorted := slices.IsSortedFunc(moves, func(a, b Move) int {
		switch {
		case a.From != b.From:
			return int(a.From) - int(b.From)
		case a.To != b.To:
			return int(a.To) - int(b.To)
		case a.Promote != b.Promote:
			if !a.Promote {
				return -1
			}
			return 1
		}
		return 0
	})
	if !sorted {
		t.Error("Legal() must be sorted by From, To, Promote")
	}
}
