package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"shogello/server"
)

func line(t *testing.T, black, white, result, reason, at string) string {
	t.Helper()
	tm, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(server.Record{
		Game: "g", Black: black, White: white, Result: result, Reason: reason, Time: tm,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// dataDir returns a data directory whose results.jsonl has the given lines.
func dataDir(t *testing.T, lines ...string) string {
	t.Helper()
	dir := t.TempDir()
	var content string
	for _, l := range lines {
		content += l + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// fixture has a and b with both colors, a draw, every abnormal reason, and c.
func fixture(t *testing.T) string {
	t.Helper()
	return dataDir(t,
		line(t, "a", "b", "black", "king_captured", "2026-12-01T00:00:00Z"),
		line(t, "b", "a", "black", "no_moves", "2026-12-02T00:00:00Z"),
		line(t, "a", "b", "draw", "move_limit", "2026-12-03T00:00:00Z"),
		line(t, "a", "b", "white", "illegal_move", "2026-12-04T00:00:00Z"),
		line(t, "b", "a", "black", "timeout", "2026-12-05T00:00:00Z"),
		line(t, "a", "b", "black", "disconnect", "2026-12-06T00:00:00Z"),
		line(t, "c", "a", "white", "king_captured", "2026-12-07T00:00:00Z"),
	)
}

func runJSON(t *testing.T, args ...string) (report, string) {
	t.Helper()
	var out, errOut strings.Builder
	if code := run(append(args, "--format", "json"), &out, &errOut); code != 0 {
		t.Fatalf("%v: exit %d: %s", args, code, errOut.String())
	}
	var r report
	if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
		t.Fatalf("%v: %v:\n%s", args, err, out.String())
	}
	return r, errOut.String()
}

func rate(v float64) *float64 { return &v }

func TestAggregate(t *testing.T) {
	got, warnings := runJSON(t, "--data-dir", fixture(t))
	if warnings != "" {
		t.Errorf("warnings: %q", warnings)
	}
	want := report{
		Games: 7,
		Agents: []agentStats{
			{
				Name: "a",
				// a as black: won, drew, lost by illegal_move, won by disconnect.
				Black: tally{Wins: 1, Draws: 1, WinRate: rate(0.75), AbnormalWins: 1,
					AbnormalLosses: faults{IllegalMove: 1}},
				// a as white: lost to b, lost by timeout, beat c.
				White: tally{Wins: 1, Losses: 1, WinRate: rate(0.5),
					AbnormalLosses: faults{Timeout: 1}},
				Total: tally{Wins: 2, Losses: 1, Draws: 1, WinRate: rate(0.625), AbnormalWins: 1,
					AbnormalLosses: faults{IllegalMove: 1, Timeout: 1}},
			},
			{
				Name:  "b",
				Black: tally{Wins: 1, WinRate: rate(1), AbnormalWins: 1},
				White: tally{Losses: 1, Draws: 1, WinRate: rate(0.25), AbnormalWins: 1,
					AbnormalLosses: faults{Disconnect: 1}},
				Total: tally{Wins: 1, Losses: 1, Draws: 1, WinRate: rate(0.5), AbnormalWins: 2,
					AbnormalLosses: faults{Disconnect: 1}},
			},
			{
				Name:  "c",
				Black: tally{Losses: 1, WinRate: rate(0)},
				Total: tally{Losses: 1, WinRate: rate(0)},
			},
		},
		Matchups: []matchup{
			{A: "a", B: "b", AWins: 1, BWins: 1, Draws: 1,
				AAbnormalLosses: faults{IllegalMove: 1, Timeout: 1},
				BAbnormalLosses: faults{Disconnect: 1}},
			{A: "a", B: "c", AWins: 1},
		},
		Reasons: map[string]int{
			"king_captured": 2, "move_limit": 1, "no_moves": 1,
			"illegal_move": 1, "timeout": 1, "disconnect": 1,
		},
	}
	if !reflect.DeepEqual(got, want) {
		g, _ := json.MarshalIndent(got, "", " ")
		w, _ := json.MarshalIndent(want, "", " ")
		t.Errorf("got %s\nwant %s", g, w)
	}
}

// rows splits a table output into its lines, each with single spaces.
func rows(out string) []string {
	var r []string
	for l := range strings.Lines(out) {
		r = append(r, strings.Join(strings.Fields(l), " "))
	}
	return r
}

func TestTable(t *testing.T) {
	var out, errOut strings.Builder
	if code := run([]string{"--data-dir", fixture(t)}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	got := rows(out.String())
	// W L D WIN% | abnormal wins | abnormal losses: illegal timeout disconnect
	for _, want := range []string{
		"games: 7",
		"a black 1 0 1 75.0% 1 1 0 0",
		"a white 1 1 0 50.0% 0 0 1 0",
		"a total 2 1 1 62.5% 1 1 1 0",
		"c white 0 0 0 - 0 0 0 0",
		"a b 1 1 1 1/1/0 0/0/1",
		"a c 1 0 0 0/0/0 0/0/0",
		"king_captured 2",
		"move_limit 1",
		"no_moves 1",
		"illegal_move 1",
		"timeout 1",
		"disconnect 1",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("output lacks row %q:\n%s", want, out.String())
		}
	}
}

func TestTableQuotesUnprintableNames(t *testing.T) {
	dir := dataDir(t, line(t, "x\ny\x1b", "a ", "black", "king_captured", "2026-12-01T00:00:00Z"))
	var out, errOut strings.Builder
	if code := run([]string{"--data-dir", dir}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if s := out.String(); !strings.Contains(s, `"x\ny\x1b"`) || !strings.Contains(s, `"a "`) {
		t.Errorf("names are not quoted:\n%s", s)
	}
}

// A name that looks like a quoted one must not print the same as that one.
func TestTableQuotesNamesWithQuotes(t *testing.T) {
	dir := dataDir(t, line(t, `"a "`, "a ", "black", "king_captured", "2026-12-01T00:00:00Z"))
	var out, errOut strings.Builder
	if code := run([]string{"--data-dir", dir}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	got := rows(out.String())
	for _, want := range []string{`"\"a \"" total 1 0 0 100.0% 0 0 0 0`, `"a " total 0 1 0 0.0% 0 0 0 0`} {
		if !slices.Contains(got, want) {
			t.Errorf("output lacks row %q:\n%s", want, out.String())
		}
	}
}

func TestSelfPlay(t *testing.T) {
	dir := dataDir(t,
		line(t, "a", "a", "black", "king_captured", "2026-12-01T00:00:00Z"),
		line(t, "a", "a", "black", "timeout", "2026-12-02T00:00:00Z"),
	)
	got, _ := runJSON(t, "--data-dir", dir)
	if got.Games != 2 || got.Reasons["timeout"] != 1 {
		t.Errorf("games %d, reasons %v", got.Games, got.Reasons)
	}
	wantAgent := agentStats{
		Name:  "a",
		Black: tally{Wins: 1, WinRate: rate(1), AbnormalWins: 1},
		White: tally{Losses: 1, WinRate: rate(0), AbnormalLosses: faults{Timeout: 1}},
		Total: tally{Wins: 1, Losses: 1, WinRate: rate(0.5), AbnormalWins: 1,
			AbnormalLosses: faults{Timeout: 1}},
	}
	if len(got.Agents) != 1 || !reflect.DeepEqual(got.Agents[0], wantAgent) {
		t.Errorf("agents: %+v", got.Agents)
	}
	// In a mirror matchup A is the black side and B the white side.
	wantMatchups := []matchup{{A: "a", B: "a", AWins: 1, BAbnormalLosses: faults{Timeout: 1}}}
	if !reflect.DeepEqual(got.Matchups, wantMatchups) {
		t.Errorf("matchups: %+v", got.Matchups)
	}
}

func TestFilters(t *testing.T) {
	dir := fixture(t)
	cases := []struct {
		args   []string
		games  int
		agents []string
	}{
		{[]string{"--name", "c"}, 1, []string{"c"}},
		{[]string{"--name", "a"}, 7, []string{"a"}},
		{[]string{"--name", "nobody"}, 0, []string{}},
		// The boundary itself is included.
		{[]string{"--since", "2026-12-06T00:00:00Z"}, 2, []string{"a", "b", "c"}},
		{[]string{"--since", "2026-12-06T00:00:01Z"}, 1, []string{"a", "c"}},
		{[]string{"--since", "2026-12-06T09:00:00+09:00"}, 2, []string{"a", "b", "c"}},
		{[]string{"--name", "b", "--since", "2026-12-05T00:00:00Z"}, 2, []string{"b"}},
	}
	for _, c := range cases {
		got, _ := runJSON(t, append([]string{"--data-dir", dir}, c.args...)...)
		names := []string{}
		for _, a := range got.Agents {
			names = append(names, a.Name)
		}
		if got.Games != c.games || !slices.Equal(names, c.agents) {
			t.Errorf("%v: games %d, agents %v; want %d, %v", c.args, got.Games, names, c.games, c.agents)
		}
	}
}

// A date without a time is midnight in the local time zone.
func TestSinceDate(t *testing.T) {
	midnight := time.Date(2026, 12, 6, 0, 0, 0, 0, time.Local)
	dir := dataDir(t,
		line(t, "a", "b", "black", "king_captured", midnight.Add(-time.Second).Format(time.RFC3339)),
		line(t, "a", "b", "black", "king_captured", midnight.Format(time.RFC3339)),
	)
	if got, _ := runJSON(t, "--data-dir", dir, "--since", "2026-12-06"); got.Games != 1 {
		t.Errorf("games %d, want 1", got.Games)
	}
}

func TestEmptyFile(t *testing.T) {
	dir := dataDir(t)
	var out, errOut strings.Builder
	if code := run([]string{"--data-dir", dir, "--format", "json"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, want := range []string{`"games": 0`, `"agents": []`, `"matchups": []`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %s:\n%s", want, out.String())
		}
	}
	out.Reset()
	if code := run([]string{"--data-dir", dir}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "games: 0\n") {
		t.Errorf("exit %d:\n%s%s", code, out.String(), errOut.String())
	}
}

func TestBrokenLinesAreWarned(t *testing.T) {
	good := line(t, "a", "b", "black", "king_captured", "2026-12-01T00:00:00Z")
	dir := dataDir(t,
		good,
		"{broken",
		"{}",
		"null",
		line(t, "a", "b", "sente", "king_captured", "2026-12-01T00:00:00Z"),
		line(t, "a", "b", "black", "resign", "2026-12-01T00:00:00Z"),
		line(t, "a", "b", "draw", "timeout", "2026-12-01T00:00:00Z"),
		"",
		strings.Repeat("x", 100_000),
		good,
		line(t, "", "b", "black", "king_captured", "2026-12-01T00:00:00Z"),
		line(t, "a", "", "black", "king_captured", "2026-12-01T00:00:00Z"),
		`{"black":"a","white":"b","result":"black","reason":"king_captured"}`,
	)
	// The last line has no newline, as when the server is still writing it.
	f, err := os.OpenFile(filepath.Join(dir, "results.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, werr := f.WriteString(`{"game":`)
	if cerr := f.Close(); werr != nil || cerr != nil {
		t.Fatal(werr, cerr)
	}

	got, warnings := runJSON(t, "--data-dir", dir)
	if got.Games != 2 {
		t.Errorf("games %d, want 2", got.Games)
	}
	lines := []int{2, 3, 4, 5, 6, 7, 9, 11, 12, 13, 14}
	for _, n := range lines {
		if !strings.Contains(warnings, fmt.Sprintf("results.jsonl:%d:", n)) {
			t.Errorf("no warning for line %d:\n%s", n, warnings)
		}
	}
	if n := strings.Count(warnings, "warning:"); n != len(lines) {
		t.Errorf("%d warnings, want %d:\n%s", n, len(lines), warnings)
	}
}

// A warning echoes only the start of a huge field.
func TestWarningsAreShort(t *testing.T) {
	long := strings.Repeat("x", 100_000)
	at := "2026-12-01T00:00:00Z"
	dir := dataDir(t,
		line(t, "a", "b", "black", long, at),
		line(t, "a", "b", long, "king_captured", at),
		`{"black":"a","white":"b","result":"black","reason":"king_captured","time":"`+long+`"}`,
		line(t, "a", "b", "black", "king_captured", at),
	)
	got, warnings := runJSON(t, "--data-dir", dir)
	if got.Games != 1 {
		t.Errorf("games %d, want 1", got.Games)
	}
	for n := 1; n <= 3; n++ {
		if !strings.Contains(warnings, fmt.Sprintf("results.jsonl:%d:", n)) {
			t.Errorf("no warning for line %d", n)
		}
	}
	// Three warnings, each with the path and at most 200 characters of error.
	if limit := 3 * (len(dir) + 300); len(warnings) > limit {
		t.Errorf("warnings have %d bytes, want at most %d", len(warnings), limit)
	}
}

func TestRunRejectsBadInput(t *testing.T) {
	dir := dataDir(t)
	cases := []struct {
		args []string
		code int
	}{
		{[]string{"--data-dir", dir, "--format", "xml"}, 2},
		{[]string{"--data-dir", dir, "--format", ""}, 2},
		{[]string{"--data-dir", dir, "--since", "yesterday"}, 2},
		{[]string{"--data-dir", dir, "extra", "--format", "json"}, 2},
		{[]string{"--data-dir", dir, "--name", ""}, 2},
		{[]string{"--data-dir", dir, "--since", ""}, 2},
		{[]string{"--nope"}, 2},
		{[]string{"--data-dir", filepath.Join(dir, "missing")}, 1},
	}
	for _, c := range cases {
		var out, errOut strings.Builder
		if code := run(c.args, &out, &errOut); code != c.code || errOut.Len() == 0 || out.Len() != 0 {
			t.Errorf("%v: exit %d, stdout %q, stderr %q; want exit %d and an error",
				c.args, code, out.String(), errOut.String(), c.code)
		}
	}
}
