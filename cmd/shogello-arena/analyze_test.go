package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunAnalyze(t *testing.T) {
	dir := t.TempDir()
	runOK(t, "--a", "greedy", "--games", "2", "--kifu-dir", dir)
	out := runOK(t, "--analyze", dir, "--mates", "2", "--skip", "1")
	for _, w := range []string{"greedy: 2 games", "random: 2 games", "ends:", "drops", "missed", "unreadable: 0"} {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%s", w, out)
		}
	}

	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "x.kifu"), []byte("nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{"--analyze", dir, "--a", "greedy"}, 2},
		{[]string{"--mates", "2"}, 2},
		{[]string{"--skip", "2"}, 2},
		{[]string{"--analyze", dir, "--mates", "-1"}, 2},
		{[]string{"--analyze", ""}, 2},
		{[]string{"--analyze", t.TempDir()}, 1},
		{[]string{"--analyze", broken}, 1},
	} {
		var out, errOut strings.Builder
		if code := run(c.args, &out, &errOut); code != c.code || errOut.Len() == 0 {
			t.Errorf("%v: exit %d, stderr %q; want exit %d", c.args, code, errOut.String(), c.code)
		}
	}
}

// Names come from the records, which others may have written.
func TestRunAnalyzeQuotesNames(t *testing.T) {
	dir := t.TempDir()
	// A game of one move that white lost by running out of time.
	record := "# shogello棋譜 v1\n先手：a\x1b[2Jb\n後手：y\n   1 ７六歩(77)\n# 理由：時間切れ\n"
	if err := os.WriteFile(filepath.Join(dir, "x.kifu"), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	out := runOK(t, "--analyze", dir)
	if strings.ContainsRune(out, 0x1b) || !strings.Contains(out, `"a\x1b[2Jb": 1 games`) {
		t.Errorf("the name is not quoted: %q", out)
	}
}
