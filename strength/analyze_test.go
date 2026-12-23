package strength

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"shogello/engine"
	"shogello/kifu"
	"shogello/proto"
)

// findGame plays random games until stop accepts one after a move, and returns
// its moves and state.
func findGame(t *testing.T, limit int, stop func(s *engine.State, moves []engine.Move) bool) ([]engine.Move, *engine.State) {
	t.Helper()
	for seed := range 2000 {
		rng := rand.New(rand.NewSource(int64(seed)))
		s := engine.NewGame(engine.DefaultStones, limit)
		var moves []engine.Move
		for s.Result() == engine.Ongoing {
			legal := s.Legal()
			m := legal[rng.Intn(len(legal))]
			if err := s.Apply(m); err != nil {
				t.Fatal(err)
			}
			moves = append(moves, m)
			if stop(s, moves) {
				return moves, s
			}
		}
	}
	t.Fatal("no such game found")
	return nil, nil
}

// record renders moves as a kifu that ended for reason.
func record(t *testing.T, limit int, black, white string, moves []engine.Move, result engine.Result, reason string) string {
	t.Helper()
	s := engine.NewGame(engine.DefaultStones, limit)
	texts := make([]string, len(moves))
	for i, m := range moves {
		var err error
		if texts[i], err = s.FormatMove(m); err != nil {
			t.Fatal(err)
		}
		if err := s.Apply(m); err != nil {
			t.Fatal(err)
		}
	}
	if result == engine.Ongoing {
		result = s.Result()
	}
	h := kifu.Header{Stones: engine.DefaultStones, MoveLimit: limit, Black: black, White: white}
	return kifu.WriteEnded(h, texts, result, reason)
}

func writeRecords(t *testing.T, records ...string) string {
	t.Helper()
	dir := t.TempDir()
	for i, r := range records {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d.kifu", i)), []byte(r), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func analyze(t *testing.T, dir string, skip, mateGames, maxNodes int) Analysis {
	t.Helper()
	a, err := Analyze(t.Context(), dir, skip, mateGames, maxNodes)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAnalyzeEnds(t *testing.T) {
	ending := func(limit int, reason engine.EndReason, result engine.Result) []engine.Move {
		moves, _ := findGame(t, limit, func(s *engine.State, _ []engine.Move) bool {
			return s.EndReason() == reason && s.Result() == result
		})
		return moves
	}
	king := ending(engine.DefaultMoveLimit, engine.KingLost, engine.BlackWin)
	limit := ending(4, engine.MoveLimitReached, engine.Draw)
	// Black has moved once, so white runs out of time.
	short := []engine.Move{engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit).Legal()[0]}
	a := analyze(t, writeRecords(t,
		record(t, engine.DefaultMoveLimit, "x", "y", king, engine.Ongoing, ""),
		record(t, 4, "y", "x", limit, engine.Ongoing, ""),
		record(t, engine.DefaultMoveLimit, "x", "y", short, engine.BlackWin, proto.ReasonTimeout),
	), 0, 0, 0)

	x, y := a.Agents["x"], a.Agents["y"]
	if x.Games != 3 || x.Wins != 2 || x.Losses != 0 || x.Draws != 1 || x.BlackGames != 2 || x.BlackWins != 2 {
		t.Errorf("x: %+v", x)
	}
	if y.Games != 3 || y.Wins != 0 || y.Losses != 2 || y.Draws != 1 || y.BlackGames != 1 || y.BlackWins != 0 {
		t.Errorf("y: %+v", y)
	}
	for key, n := range map[string]int{"won:king": 1, "won:timeout": 1, "draw:move_limit": 1} {
		if x.Ends[key] != n {
			t.Errorf("x ends %q = %d, want %d: %v", key, x.Ends[key], n, x.Ends)
		}
	}
	for key, n := range map[string]int{"lost:king": 1, "lost:timeout": 1, "draw:move_limit": 1} {
		if y.Ends[key] != n {
			t.Errorf("y ends %q = %d, want %d: %v", key, y.Ends[key], n, y.Ends)
		}
	}
	if want := len(king) + len(limit) + len(short); x.Plies != want {
		t.Errorf("plies %d, want %d", x.Plies, want)
	}
}

// flipped counts the squares, other than the one moved to, whose piece changed
// sides with m.
func flipped(before, after *engine.State, m engine.Move) int {
	n := 0
	for q := range engine.Square(engine.Size * engine.Size) {
		b, a := before.At(q), after.At(q)
		if q != m.To && b.Kind != engine.NoPiece && a.Kind != engine.NoPiece && b.Owner != a.Owner {
			n++
		}
	}
	return n
}

// oneFlip finds a game whose moves hold exactly one drop and one flipped piece,
// and returns its moves and the colors that dropped and flipped.
func oneFlip(t *testing.T) (moves []engine.Move, dropper, flipper engine.Color) {
	t.Helper()
	moves, _ = findGame(t, engine.DefaultMoveLimit, func(s *engine.State, moves []engine.Move) bool {
		if s.Result() != engine.Ongoing {
			return false
		}
		r := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
		drops, flips := 0, 0
		for _, m := range moves {
			before, turn := r.Clone(), r.Turn()
			if err := r.Apply(m); err != nil {
				t.Fatal(err)
			}
			if m.IsDrop() {
				drops, dropper = drops+1, turn
			}
			if n := flipped(before, r, m); n > 0 {
				flips, flipper = flips+n, turn
			}
		}
		return drops == 1 && flips == 1
	})
	return moves, dropper, flipper
}

func TestAnalyzeFlips(t *testing.T) {
	moves, dropper, flipper := oneFlip(t)
	names := [2]string{"x", "y"} // of black and white
	a := analyze(t, writeRecords(t,
		record(t, engine.DefaultMoveLimit, names[0], names[1], moves, engine.BlackWin, proto.ReasonTimeout)), 0, 0, 0)
	for c, name := range names {
		side := a.Agents[name]
		var drops, flips, lost int
		if engine.Color(c) == dropper {
			drops = 1
		}
		if engine.Color(c) == flipper {
			flips = 1
		} else {
			lost = 1
		}
		if side.Drops != drops || side.Flips != flips || side.Flipped != lost {
			t.Errorf("%s: drops %d, flips %d, flipped %d, want %d, %d, %d", name, side.Drops, side.Flips, side.Flipped, drops, flips, lost)
		}
	}
}

func TestAnalyzeSkip(t *testing.T) {
	moves, _, _ := oneFlip(t)
	a := analyze(t, writeRecords(t,
		record(t, engine.DefaultMoveLimit, "x", "y", moves, engine.BlackWin, proto.ReasonTimeout)), len(moves), 0, 0)
	for name, side := range a.Agents {
		if side.Drops != 0 || side.Flips != 0 || side.Flipped != 0 || side.Plies != len(moves) {
			t.Errorf("%s: %+v", name, side)
		}
	}
}

// missedMateRecord is a game whose last move gives up a mate in one, and the
// number of moves before it.
func missedMateRecord(t *testing.T) (string, int) {
	t.Helper()
	moves, _ := findGame(t, engine.DefaultMoveLimit, func(s *engine.State, _ []engine.Move) bool {
		return s.Result() == engine.Ongoing && s.WinningMoves() != nil
	})
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	for _, m := range moves {
		if err := s.Apply(m); err != nil {
			t.Fatal(err)
		}
	}
	wins := s.WinningMoves()
	for _, m := range s.Legal() {
		if !slices.Contains(wins, m) {
			all := append(slices.Clip(moves), m)
			return record(t, engine.DefaultMoveLimit, "x", "y", all, engine.BlackWin, proto.ReasonTimeout), len(moves)
		}
	}
	t.Fatal("every move wins")
	return "", 0
}

func TestAnalyzeMates(t *testing.T) {
	game, skip := missedMateRecord(t)
	dir := writeRecords(t, game)
	mover := []string{"x", "y"}[skip%2]
	a := analyze(t, dir, skip, 1, 100000)
	if side := a.Agents[mover]; side.MateGames != 1 || side.Missed != 1 || side.MissedUnsure != 0 {
		t.Errorf("%s: %+v", mover, side)
	}
	a = analyze(t, dir, skip, 1, 1)
	if side := a.Agents[mover]; side.Missed != 0 || side.MissedUnsure != 1 {
		t.Errorf("%s with one node: %+v", mover, side)
	}
}

func TestMateSample(t *testing.T) {
	// Colors alternate with every game, so games are taken in pairs.
	if got, want := mateSample(8, 4), []int{0, 1, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("mateSample(8, 4) = %v, want %v", got, want)
	}
	if got, want := mateSample(3, 100), []int{0, 1, 2}; !slices.Equal(got, want) {
		t.Errorf("mateSample(3, 100) = %v, want %v", got, want)
	}
	if got := mateSample(8, 0); len(got) != 0 {
		t.Errorf("mateSample(8, 0) = %v", got)
	}
}

func TestAnalyzeBroken(t *testing.T) {
	short := []engine.Move{engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit).Legal()[0]}
	a := analyze(t, writeRecords(t,
		"# shogello棋譜 v1\n   1 nonsense",
		record(t, engine.DefaultMoveLimit, "x", "y", short, engine.BlackWin, proto.ReasonTimeout),
		// A game that has not ended.
		record(t, engine.DefaultMoveLimit, "x", "y", short, engine.Ongoing, ""),
	), 0, 0, 0)
	if a.Unreadable != 2 || a.Agents["x"].Games != 1 {
		t.Errorf("unreadable %d, x %+v", a.Unreadable, a.Agents["x"])
	}
	if _, err := Analyze(t.Context(), t.TempDir(), 0, 0, 0); err == nil {
		t.Error("empty directory: no error")
	}
}
