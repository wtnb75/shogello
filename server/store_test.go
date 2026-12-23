package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"shogello/engine"
	"shogello/kifu"
)

var testMoves = []string{"７六歩(77)", "３四歩(33)", "２二角成(88)", "２二銀(31)"}

func testHeader() kifu.Header {
	return kifu.Header{Stones: 10, MoveLimit: 100, Black: "alpha", White: "beta"}
}

func testRecord(game, reason string) Record {
	return Record{
		Game: game, Black: "alpha", White: "beta", Result: "white", Reason: reason,
		Time: time.Date(2026, 12, 21, 9, 30, 15, 0, time.UTC),
	}
}

func readRecords(t *testing.T, dir string) []Record {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, "results.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var out []Record
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r Record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("bad results line %q: %v", sc.Text(), err)
		}
		out = append(out, r)
	}
	return out
}

func TestSaveWritesKifuAndRecord(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data") // does not exist yet
	st := NewStore(dir)

	path, err := st.Save(testHeader(), testMoves, engine.WhiteWin, testRecord("abc123", "king_captured"))
	if err != nil {
		t.Fatal(err)
	}
	wantName := "20261221-093015-abc123.kifu"
	if filepath.Base(path) != wantName || filepath.Base(filepath.Dir(path)) != "kifu" {
		t.Errorf("path = %s, want .../kifu/%s", path, wantName)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := kifu.Write(testHeader(), testMoves, engine.WhiteWin); string(data) != want {
		t.Errorf("kifu file =\n%s\nwant\n%s", data, want)
	}
	if _, _, _, err := kifu.Parse(string(data)); err != nil {
		t.Errorf("saved kifu does not parse: %v", err)
	}

	recs := readRecords(t, dir)
	if len(recs) != 1 {
		t.Fatalf("results.jsonl has %d lines, want 1", len(recs))
	}
	r := recs[0]
	if r.Game != "abc123" || r.Black != "alpha" || r.White != "beta" || r.Result != "white" ||
		r.Reason != "king_captured" || r.Plies != 4 || r.KifuPath != path {
		t.Errorf("record = %+v", r)
	}
}

func TestSaveAbnormalEndings(t *testing.T) {
	st := NewStore(filepath.Join(t.TempDir(), "d"))
	lines := map[string]string{"illegal_move": "反則", "timeout": "時間切れ", "disconnect": "切断"}
	for i, reason := range []string{"illegal_move", "timeout", "disconnect"} {
		path, err := st.Save(testHeader(), testMoves[:2], engine.BlackWin, testRecord(fmt.Sprintf("g%d", i), reason))
		if err != nil {
			t.Fatalf("%s: %v", reason, err)
		}
		data, _ := os.ReadFile(path)
		if !strings.HasSuffix(string(data), "まで2手で先手の勝ち\n# 理由："+lines[reason]) {
			t.Errorf("%s: kifu must end with the result and reason lines, got %q", reason, data)
		}
	}
}

func TestSaveLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)
	if _, err := st.Save(testHeader(), testMoves, engine.Draw, testRecord("g", "move_limit")); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "kifu"))
	if len(entries) != 1 || strings.HasPrefix(entries[0].Name(), ".") || strings.Contains(entries[0].Name(), "tmp") {
		t.Errorf("kifu dir = %v, want exactly the final file", entries)
	}
}

func TestSaveKifuMode(t *testing.T) {
	st := NewStore(t.TempDir())
	path, err := st.Save(testHeader(), testMoves, engine.Draw, testRecord("g", "move_limit"))
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("%v, %v, want mode 0644", info, err)
	}
}

func TestSaveRejectsBadGameID(t *testing.T) {
	st := NewStore(t.TempDir())
	for _, id := range []string{"", "../x", "a/b", `a\b`} {
		if _, err := st.Save(testHeader(), testMoves, engine.Draw, testRecord(id, "move_limit")); err == nil {
			t.Errorf("game id %q must be rejected", id)
		}
	}
}

func TestSaveConcurrent(t *testing.T) {
	dir := t.TempDir()
	st := NewStore(dir)
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := st.Save(testHeader(), testMoves, engine.Draw, testRecord(fmt.Sprintf("g%02d", i), "move_limit")); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if recs := readRecords(t, dir); len(recs) != 30 {
		t.Errorf("results.jsonl has %d records, want 30", len(recs))
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "kifu"))
	if len(entries) != 30 {
		t.Errorf("kifu files = %d, want 30", len(entries))
	}
}

// saveOver saves one record into a data directory whose results.jsonl already
// has content, and returns the lines of the file afterwards.
func saveOver(t *testing.T, content string) []string {
	t.Helper()
	dir := t.TempDir()
	results := filepath.Join(dir, "results.jsonl")
	if err := os.WriteFile(results, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(dir).Save(testHeader(), testMoves, engine.Draw, testRecord("next", "move_limit")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(results)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := strings.CutSuffix(string(data), "\n")
	if !ok || !strings.HasPrefix(got, content) {
		t.Fatalf("results.jsonl = %q, want %q kept and a final newline", data, content)
	}
	return strings.Split(got, "\n")
}

func checkSavedLine(t *testing.T, line string) {
	t.Helper()
	var r Record
	if err := json.Unmarshal([]byte(line), &r); err != nil || r.Game != "next" {
		t.Errorf("saved line %q: game = %q, err = %v", line, r.Game, err)
	}
}

func TestSaveAfterPartialLine(t *testing.T) {
	const partial = `{"game":"cut","black":"al`
	lines := saveOver(t, partial)
	if len(lines) != 2 || lines[0] != partial {
		t.Fatalf("lines = %q, want the partial line and the new record", lines)
	}
	checkSavedLine(t, lines[1])
}

func TestSaveAddsNoBlankLine(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "newline": "{\"game\":\"old\"}\n"} {
		t.Run(name, func(t *testing.T) {
			lines := saveOver(t, content)
			if want := strings.Count(content, "\n") + 1; len(lines) != want {
				t.Fatalf("lines = %q, want %d", lines, want)
			}
			checkSavedLine(t, lines[len(lines)-1])
		})
	}
}
