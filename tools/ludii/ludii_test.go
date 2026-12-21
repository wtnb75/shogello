// Package ludii checks the Go rules engine against Ludii (docs/shogello.lud).
//
// The test compiles and runs Harness.java, which plays random games in Ludii,
// then replays every game in the Go engine and compares, at every ply, the set
// of legal moves, the board after the chosen move, the stones in hand and the result.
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

func runHarness(t *testing.T, seed, games int) []harnessGame {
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
	cmd := exec.Command("java", "-cp", cp, "Harness", ludPath, fmt.Sprint(seed), fmt.Sprint(games))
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
	for gi, g := range runHarness(t, seed, games) {
		s := engine.NewGame(engine.DefaultStones, engine.DefaultMoveLimit)
		for pi, ply := range g.Plies {
			where := fmt.Sprintf("seed=%d game=%d ply=%d", seed, gi, pi+1)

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
				t.Fatalf("%s: legal moves differ\n go-only:  %v\n ludii-only: %v\n board before: %s",
					where, diff(got, want), diff(want, got), boardString(s))
			}

			chosen := parseTriple(ply.Chosen)
			if err := s.Apply(toEngine(chosen)); err != nil {
				t.Fatalf("%s: %v", where, err)
			}
			if b := boardString(s); b != ply.Board {
				t.Fatalf("%s: board after %v differs\n go:    %s\n ludii: %s", where, chosen, b, ply.Board)
			}
			if r := resultString(s.Result()); r != ply.Result {
				t.Fatalf("%s: result after %v = %q, ludii says %q (ply count %d)", where, chosen, r, ply.Result, s.Ply())
			}
		}
		if resultString(s.Result()) != g.Result {
			t.Fatalf("game %d: final result %q, ludii %q", gi, resultString(s.Result()), g.Result)
		}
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
