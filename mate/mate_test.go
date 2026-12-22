package mate_test

import (
	"context"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"shogello/engine"
	"shogello/mate"
)

// mate3 is a game after which black, to move, mates in 3 plies but not in 1.
const mate3 = "７六歩(77) ３二金(41) ７八銀(79) ６二金(61) １六歩(17) ４二金(32) ３三角成(88) ４一玉(51)"

// refuted is a game after which black can threaten the king, but white can
// then win at once.
const refuted = "４八飛(28) ３四歩(33) ３八金(49) ７七角成(22) ６八玉(59) ６七馬(77)"

// shuffle moves both kings out and back: the same position, 4 plies later.
const shuffle = "５八玉(59) ５二玉(51) ５九玉(58) ５一玉(52) "

func replay(t *testing.T, limit int, game string) *engine.State {
	t.Helper()
	s := engine.NewGame(engine.DefaultStones, limit)
	for _, text := range strings.Fields(game) {
		m, err := s.ParseMove(text)
		if err == nil {
			err = s.Apply(m)
		}
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
	}
	return s
}

func solve(t *testing.T, sv *mate.Solver, s *engine.State) mate.Result {
	t.Helper()
	before, ply := s.Key(), s.Ply()
	r := sv.Solve(context.Background(), s)
	if s.Key() != before || s.Ply() != ply {
		t.Fatal("Solve changed the state")
	}
	return r
}

// checkWin replays a mating line and checks that the player to move wins.
func checkWin(t *testing.T, s *engine.State, moves []engine.Move) *engine.State {
	t.Helper()
	s = s.Clone()
	attacker := s.Turn()
	for i, m := range moves {
		if err := s.Apply(m); err != nil {
			t.Fatalf("move %d: %v", i, err)
		}
	}
	if !wins(s, attacker) {
		t.Fatalf("after %v: result %v, reason %v", moves, s.Result(), s.EndReason())
	}
	return s
}

// checkLine is checkWin for a line that wins by taking the king.
func checkLine(t *testing.T, s *engine.State, moves []engine.Move) {
	t.Helper()
	if end := checkWin(t, s, moves); end.EndReason() != engine.KingLost {
		t.Fatalf("after %v: reason %v", moves, end.EndReason())
	}
}

func TestMate(t *testing.T) {
	// The position after the first move of the mate in 3 and a reply is a mate in 1.
	start := replay(t, engine.DefaultMoveLimit, mate3)
	line := solve(t, &mate.Solver{}, start).Moves
	if len(line) != 3 {
		t.Fatalf("mate in 3: line %v", line)
	}
	mate1 := start.Clone()
	for _, m := range line[:2] {
		if err := mate1.Apply(m); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		name  string
		s     *engine.State
		plies int
	}{
		{"mate in 1", mate1, 1},
		{"mate in 3", start, 3},
		{"mate in 3 for the same position later", replay(t, engine.DefaultMoveLimit, shuffle+mate3), 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := solve(t, &mate.Solver{}, c.s)
			if r.Verdict != mate.Mate || len(r.Moves) != c.plies {
				t.Fatalf("got %v %v, want mate in %d plies", r.Verdict, r.Moves, c.plies)
			}
			if !bruteMate(c.s.Clone(), c.plies) || bruteMate(c.s.Clone(), c.plies-2) && c.plies > 1 {
				t.Fatalf("the position is not a mate in %d", c.plies)
			}
			checkLine(t, c.s, r.Moves)
		})
	}
}

func TestNoMate(t *testing.T) {
	over := replay(t, 1, "７六歩(77)")
	for name, s := range map[string]*engine.State{
		"no threat":  replay(t, engine.DefaultMoveLimit, ""),
		"game over":  over,
		"move limit": replay(t, 10, mate3), // 2 plies left
	} {
		t.Run(name, func(t *testing.T) {
			r := solve(t, &mate.Solver{}, s)
			if r.Verdict != mate.NoMate || r.Moves != nil {
				t.Errorf("got %v %v, want no mate", r.Verdict, r.Moves)
			}
		})
	}
}

// The attacker can threaten the king, but every threat is answered.
func TestNoMateWithRefutedThreats(t *testing.T) {
	s := replay(t, engine.DefaultMoveLimit, refuted)
	threats, counters := 0, 0
	for _, m := range s.Legal() {
		if err := s.Apply(m); err != nil {
			t.Fatal(err)
		}
		if s.Result() == engine.Ongoing && s.KingThreatened(s.Turn()) {
			threats++
			if len(s.WinningMoves()) > 0 {
				counters++
			}
		}
		s.Undo()
	}
	if threats == 0 || counters == 0 {
		t.Fatalf("threats %d, answered by a win %d: want both", threats, counters)
	}
	if r := solve(t, &mate.Solver{}, s); r.Verdict != mate.NoMate {
		t.Errorf("got %v %v, want no mate", r.Verdict, r.Moves)
	}
}

// The table must not mix up positions that differ only in the plies left.
func TestTableKeepsPliesApart(t *testing.T) {
	early := replay(t, 14, mate3)        // 6 plies left
	late := replay(t, 14, shuffle+mate3) // 2 plies left
	if early.Key() != late.Key() || early.Ply() == late.Ply() {
		t.Fatal("want the same position after different numbers of plies")
	}
	// The mate is searched first: its proven entries must not be reused later.
	got := mate.SharedTableVerdicts(early, late)
	if want := []mate.Verdict{mate.Mate, mate.NoMate}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// The verdict depends on the plies left, also when a Solver is reused.
func TestMoveLimit(t *testing.T) {
	sv := &mate.Solver{}
	for _, c := range []struct {
		name  string
		limit int
		game  string
		want  mate.Verdict
	}{
		{"3 plies left", 11, mate3, mate.Mate},
		{"2 plies left", 10, mate3, mate.NoMate},
		{"6 plies left", 14, mate3, mate.Mate},
		{"same limit, 4 plies later", 14, shuffle + mate3, mate.NoMate},
		{"again with 3 plies left", 11, mate3, mate.Mate},
	} {
		s := replay(t, c.limit, c.game)
		r := solve(t, sv, s)
		if r.Verdict != c.want {
			t.Errorf("%s: got %v, want %v", c.name, r.Verdict, c.want)
		}
		if r.Verdict == mate.Mate {
			checkLine(t, s, r.Moves)
		}
	}
}

func TestUnknown(t *testing.T) {
	s := replay(t, engine.DefaultMoveLimit, mate3)
	full := solve(t, &mate.Solver{}, s)
	for _, limit := range []int{1, full.Nodes - 1} {
		r := solve(t, &mate.Solver{MaxNodes: limit}, s)
		if r.Verdict != mate.Unknown || r.Moves != nil || r.Nodes != limit {
			t.Errorf("limit %d: got %v %v after %d nodes", limit, r.Verdict, r.Moves, r.Nodes)
		}
	}
	if r := solve(t, &mate.Solver{MaxNodes: full.Nodes}, s); r.Verdict != mate.Mate {
		t.Errorf("limit %d: got %v", full.Nodes, r.Verdict)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := (&mate.Solver{}).Solve(ctx, s); r.Verdict != mate.Unknown || r.Moves != nil {
		t.Errorf("canceled: got %v %v", r.Verdict, r.Moves)
	}
}

// Compare with the plain search on positions from random games.
func TestMatchesBruteForce(t *testing.T) {
	found := map[mate.Verdict]int{}
	for seed := range 40 {
		rng := rand.New(rand.NewSource(int64(seed)))
		s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
		for s.Result() == engine.Ongoing && s.Ply() < 60 {
			if s.Ply()%4 == 0 {
				r := solve(t, &mate.Solver{MaxNodes: 2000}, s)
				found[r.Verdict]++
				switch {
				case r.Verdict == mate.Mate:
					checkWin(t, s, r.Moves)
					// A short line bounds the proof, so the plain search must agree.
					if n := len(r.Moves); n <= 3 && !bruteMate(s.Clone(), n) {
						t.Fatalf("seed %d ply %d: no mate within %d plies", seed, s.Ply(), n)
					}
				case r.Verdict == mate.NoMate && bruteMate(s.Clone(), 3):
					t.Fatalf("seed %d ply %d: no mate, but there is one within 3 plies", seed, s.Ply())
				}
			}
			moves := s.Legal()
			if err := s.Apply(moves[rng.Intn(len(moves))]); err != nil {
				t.Fatal(err)
			}
		}
	}
	if found[mate.Mate] == 0 || found[mate.NoMate] == 0 {
		t.Errorf("verdicts seen %v, want mates and no mates", found)
	}
}
