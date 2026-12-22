package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRejectsEmptyVerify(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"--verify", ""}, &out, &errOut)
	if code != 2 || !strings.Contains(errOut.String(), "--verify must not be empty") {
		t.Errorf("code = %d, stderr = %q", code, errOut.String())
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want no game", out.String())
	}
}

func TestRunRejectsFlagsWithVerify(t *testing.T) {
	dir := t.TempDir()
	kifuDir := filepath.Join(dir, "kifu")
	cases := [][2]string{
		{"a", "random"}, {"b", "random"}, {"games", "1"}, {"seed", "1"},
		{"kifu-dir", kifuDir}, {"move-timeout", "1s"},
		{"elo0", "0"}, {"elo1", "50"}, {"alpha", "0.05"}, {"beta", "0.05"}, {"max-games", "1"},
		{"openings", "openings.txt"}, {"openings-count", "1"}, {"opening-plies", "1"}, {"book", "book.txt"},
	}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		code := run([]string{"--verify", dir, "--" + c[0], c[1]}, &out, &errOut)
		want := "--" + c[0] + " cannot be used with --verify"
		if code != 2 || !strings.Contains(errOut.String(), want) {
			t.Errorf("--%s: code = %d, stderr = %q, want %q", c[0], code, errOut.String(), want)
		}
		if out.Len() != 0 {
			t.Errorf("--%s: stdout = %q, want nothing", c[0], out.String())
		}
	}
	if _, err := os.Stat(kifuDir); !os.IsNotExist(err) {
		t.Errorf("kifu dir was created: %v", err)
	}
}
