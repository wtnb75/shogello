// Package ludii checks the Go rules engine against Ludii (docs/shogello.lud).
//
// The test compiles and runs Harness.java, which plays random games in Ludii,
// then replays every game in the Go engine and compares, at every ply, the set
// of legal moves, the board after the chosen move, the stones in hand and the result.
// The only accepted difference is the one described at allowedDifference.
package ludii

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"

	"shogello/engine"
)

const (
	jarPath = "../../Ludii-1.3.14.jar"
	ludPath = "../../docs/shogello.lud"

	// limitCapturePath is shared with the engine test: 100 moves, the last of
	// which captures the king with a move that could optionally promote.
	limitCapturePath = "../../engine/testdata/limit_king_capture.txt"
)

type harnessPly struct {
	Legal  [][3]any `json:"legal"`
	Chosen [3]any   `json:"chosen"`
	Board  string   `json:"board"`
	Result string   `json:"result"`
}

type harnessGame struct {
	Plies  []harnessPly `json:"plies"`
	Result string       `json:"result"`
}

// triple is a move as (from, to, promote); from is -1 for a stone drop.
type triple struct {
	from, to int
	promote  bool
}

func (t triple) String() string { return fmt.Sprintf("[%d,%d,%v]", t.from, t.to, t.promote) }

func parseTriple(v [3]any) triple {
	return triple{int(v[0].(float64)), int(v[1].(float64)), v[2].(bool)}
}

func fromEngine(m engine.Move) triple {
	return triple{int(m.From), int(m.To), m.Promote}
}

func toEngine(t triple) engine.Move {
	return engine.Move{From: engine.Square(t.from), To: engine.Square(t.to), Promote: t.promote}
}

func lessTriple(a, b triple) int {
	switch {
	case a.from != b.from:
		return a.from - b.from
	case a.to != b.to:
		return a.to - b.to
	case a.promote != b.promote:
		if !a.promote {
			return -1
		}
		return 1
	}
	return 0
}

var kindChar = map[engine.Kind]byte{
	engine.King: 'K', engine.Rook: 'R', engine.Bishop: 'B', engine.Gold: 'G',
	engine.Silver: 'S', engine.Knight: 'N', engine.Lance: 'L', engine.Pawn: 'P',
	engine.Dragon: 'D', engine.Horse: 'H', engine.PromSilver: 'A',
	engine.PromKnight: 'E', engine.PromLance: 'M', engine.Tokin: 'T', engine.Stone: 'X',
}

// boardString encodes the board as in tools/ludii/README.md: 81 characters
// (top row first), then "|black stones,white stones".
func boardString(s *engine.State) string {
	var sb strings.Builder
	for q := engine.Square(0); q < engine.NumSq; q++ {
		p := s.At(q)
		if p.Kind == engine.NoPiece {
			sb.WriteByte('.')
			continue
		}
		ch := kindChar[p.Kind]
		if p.Owner == engine.White {
			ch += 'a' - 'A'
		}
		sb.WriteByte(ch)
	}
	fmt.Fprintf(&sb, "|%d,%d", s.Stones(engine.Black), s.Stones(engine.White))
	return sb.String()
}

func resultString(r engine.Result) string {
	if r == engine.Ongoing {
		return ""
	}
	return r.String()
}

// runHarness runs Harness with args after the lud path and returns the games it printed.
func runHarness(t *testing.T, games int, args ...string) []harnessGame {
	t.Helper()
	if _, err := os.Stat(jarPath); err != nil {
		t.Skip("Ludii jar not found: " + jarPath)
	}
	if _, err := exec.LookPath("java"); err != nil {
		t.Skip("java not found")
	}
	classes := t.TempDir()
	if out, err := exec.Command("javac", "-cp", jarPath, "-d", classes, "Harness.java").CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	cp := jarPath + string(os.PathListSeparator) + classes
	cmd := exec.Command("java", append([]string{"-cp", cp, "Harness", ludPath}, args...)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var out []harnessGame
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var g harnessGame
		if err := json.Unmarshal(sc.Bytes(), &g); err != nil {
			t.Fatalf("bad harness output: %v", err)
		}
		out = append(out, g)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("harness: %v", err)
	}
	if len(out) != games {
		t.Fatalf("harness produced %d games, want %d", len(out), games)
	}
	return out
}

func TestAgainstLudii(t *testing.T) {
	games, seed := 300, 1
	if testing.Short() {
		games = 20
	}
	// LUDII_GAMES and LUDII_SEED override the defaults (e.g. for a long soak run).
	if v, err := strconv.Atoi(os.Getenv("LUDII_GAMES")); err == nil {
		games = v
	}
	if v, err := strconv.Atoi(os.Getenv("LUDII_SEED")); err == nil {
		seed = v
	}
	for gi, g := range runHarness(t, games, fmt.Sprint(seed), fmt.Sprint(games)) {
		if err := compareGame(g); err != nil {
			t.Fatalf("seed=%d game=%d %v", seed, gi, err)
		}
	}
}

// countResult is the result by the number of pieces on the board (stones
// included, stones in hand excluded), as used at the move limit.
func countResult(s *engine.State) string {
	var n [2]int
	for q := engine.Square(0); q < engine.NumSq; q++ {
		if p := s.At(q); p.Kind != engine.NoPiece {
			n[p.Owner]++
		}
	}
	switch {
	case n[engine.Black] > n[engine.White]:
		return "black"
	case n[engine.Black] < n[engine.White]:
		return "white"
	}
	return "draw"
}

// optionalPromotion reports whether the player to move may play m's squares both
// with and without promotion.
func optionalPromotion(s *engine.State, m engine.Move) bool {
	legal := s.Legal()
	return slices.Contains(legal, engine.Move{From: m.From, To: m.To}) &&
		slices.Contains(legal, engine.Move{From: m.From, To: m.To, Promote: true})
}

// allowedDifference reports whether Ludii may disagree with the engine on the
// result of the move just applied to s. There is one such case (see README.md):
// the move that reaches the move limit takes the king and could optionally
// promote. The engine lets the king loss win; Ludii judges the move limit before
// the promotion choice and counts the pieces.
func allowedDifference(s *engine.State, optional bool, ludii string) bool {
	return s.Ply() == s.MoveLimit() && s.EndReason() == engine.KingLost &&
		optional && ludii == countResult(s)
}

// compareGame replays a harness game in the engine and returns the first difference.
func compareGame(g harnessGame) error {
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	// free mirrors s with one more move allowed, because s offers no optional
	// promotion on the move that reaches the limit.
	free := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit+1)
	excused := false
	for pi, ply := range g.Plies {
		where := fmt.Sprintf("ply=%d", pi+1)

		var want []triple
		for _, v := range ply.Legal {
			want = append(want, parseTriple(v))
		}
		slices.SortFunc(want, lessTriple)
		var got []triple
		for _, m := range s.Legal() {
			got = append(got, fromEngine(m))
		}
		slices.SortFunc(got, lessTriple)
		if !slices.Equal(got, want) {
			return fmt.Errorf("%s: legal moves differ\n go-only:  %v\n ludii-only: %v\n board before: %s",
				where, diff(got, want), diff(want, got), boardString(s))
		}

		chosen := parseTriple(ply.Chosen)
		m := toEngine(chosen)
		optional := s.Ply()+1 == s.MoveLimit() && optionalPromotion(free, m)
		if err := s.Apply(m); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		// free ends only where s ends too, so there is nothing left to mirror then.
		if s.Result() == engine.Ongoing {
			if err := free.Apply(m); err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
		}
		if b := boardString(s); b != ply.Board {
			return fmt.Errorf("%s: board after %v differs\n go:    %s\n ludii: %s", where, chosen, b, ply.Board)
		}
		if r := resultString(s.Result()); r != ply.Result {
			if !allowedDifference(s, optional, ply.Result) {
				return fmt.Errorf("%s: result after %v = %q, ludii says %q (ply count %d)", where, chosen, r, ply.Result, s.Ply())
			}
			excused = true
		}
	}
	final := resultString(s.Result())
	if excused {
		final = countResult(s)
	}
	if final != g.Result {
		return fmt.Errorf("final result %q, ludii %q", final, g.Result)
	}
	return nil
}

// loadMoves reads a move list in kifu notation, one move per line, and returns
// the moves and the state after them.
func loadMoves(t *testing.T, path string) ([]engine.Move, *engine.State) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	var moves []engine.Move
	for _, line := range strings.Fields(string(data)) {
		m, err := s.ParseMove(line)
		if err != nil {
			t.Fatalf("move %d: %v", len(moves)+1, err)
		}
		if err := s.Apply(m); err != nil {
			t.Fatalf("move %d: %v", len(moves)+1, err)
		}
		moves = append(moves, m)
	}
	return moves, s
}

// TestLimitKingCaptureDiffers reproduces the accepted difference in Ludii.
func TestLimitKingCaptureDiffers(t *testing.T) {
	moves, s := loadMoves(t, limitCapturePath)
	args := []string{"replay"}
	for _, m := range moves {
		args = append(args, fmt.Sprintf("%d,%d,%v", m.From, m.To, m.Promote))
	}
	g := runHarness(t, 1, args...)[0]

	if len(g.Plies) != engine.DefaultMoveLimit {
		t.Fatalf("ludii played %d plies, want %d", len(g.Plies), engine.DefaultMoveLimit)
	}
	if got := resultString(s.Result()); got != "white" {
		t.Errorf("engine result = %q, want white", got)
	}
	if g.Result != "black" {
		t.Errorf("ludii result = %q, want black (by piece count)", g.Result)
	}
	if err := compareGame(g); err != nil {
		t.Errorf("the difference must be the accepted one: %v", err)
	}
}

// engineGame builds the harness output that would agree with the engine on moves.
func engineGame(t *testing.T, moves []engine.Move) harnessGame {
	t.Helper()
	asJSON := func(m engine.Move) [3]any {
		return [3]any{float64(m.From), float64(m.To), m.Promote}
	}
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	var g harnessGame
	for _, m := range moves {
		var ply harnessPly
		for _, l := range s.Legal() {
			ply.Legal = append(ply.Legal, asJSON(l))
		}
		if err := s.Apply(m); err != nil {
			t.Fatal(err)
		}
		ply.Chosen, ply.Board, ply.Result = asJSON(m), boardString(s), resultString(s.Result())
		g.Plies = append(g.Plies, ply)
	}
	g.Result = resultString(s.Result())
	return g
}

func TestCompareGameAcceptsOnlyTheLimitCapture(t *testing.T) {
	capture, _ := loadMoves(t, limitCapturePath)
	// The first four moves of the fixture restore the position, so repeating
	// them reaches the move limit with both kings on the board (a draw).
	var quiet []engine.Move
	for range engine.DefaultMoveLimit / 4 {
		quiet = append(quiet, capture[:4]...)
	}
	// Quiet cycles followed by eight moves, so that ply 100 takes the king with
	// a horse, which has no promotion to choose. The piece count is a draw.
	horse := slices.Clone(quiet[:engine.DefaultMoveLimit-8])
	s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
	for _, m := range horse {
		if err := s.Apply(m); err != nil {
			t.Fatal(err)
		}
	}
	for _, text := range strings.Fields("７六歩(77) ５二金(61) ６六角(88) ３四歩(33) ９三角成(66) ７七角成(22) ６六馬(93) ５九馬(77)") {
		m, err := s.ParseMove(text)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Apply(m); err != nil {
			t.Fatal(err)
		}
		horse = append(horse, m)
	}
	if s.Ply() != s.MoveLimit() || s.EndReason() != engine.KingLost ||
		resultString(s.Result()) != "white" || countResult(s) != "draw" {
		t.Fatalf("horse game: ply %d, reason %v, result %v, count %s", s.Ply(), s.EndReason(), s.Result(), countResult(s))
	}
	cases := []struct {
		name       string
		moves      []engine.Move
		ply        int // ply whose Ludii result is replaced
		ludii      string
		acceptable bool
	}{
		{"king capture at the limit, ludii counts pieces", capture, 100, "black", true},
		{"ludii result that is not the piece count", capture, 100, "draw", false},
		{"difference before the limit", capture, 99, "black", false},
		{"difference at the limit without king loss", quiet, 100, "white", false},
		{"king capture at the limit without optional promotion", horse, 100, "draw", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := engineGame(t, c.moves)
			g.Plies[c.ply-1].Result = c.ludii
			if c.ply == len(g.Plies) {
				g.Result = c.ludii
			}
			if err := compareGame(g); (err == nil) != c.acceptable {
				t.Errorf("compareGame = %v, want acceptable %v", err, c.acceptable)
			}
		})
	}
}

// A king lost at the limit by a move without an optional promotion (a gold, a
// drop, a forced promotion, ...) is not excused.
func TestNoDifferenceAllowedWithoutOptionalPromotion(t *testing.T) {
	moves, s := loadMoves(t, limitCapturePath)
	if allowedDifference(s, false, "black") {
		t.Error("allowed without an optional promotion")
	}
	// The first fixture move is a gold move, which never promotes.
	if optionalPromotion(engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit), moves[0]) {
		t.Error("a gold move has no optional promotion")
	}
}

func diff(a, b []triple) []triple {
	var out []triple
	for _, x := range a {
		if !slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}
