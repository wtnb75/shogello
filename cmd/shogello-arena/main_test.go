package main

import (
	"strings"
	"testing"
)

func TestRunShowsStrength(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"--games", "4"}, []string{"(of 4)", "score", "95% CI", "Elo diff"}},
		{[]string{"--a", "random", "--b", "random", "--max-games", "6"},
			[]string{"(of 6)", "score", "95% CI", "Elo diff", "SPRT", "no verdict"}},
		// A single SPRT flag is enough to run the test.
		{[]string{"--elo0", "-800", "--elo1", "800"}, []string{"SPRT", "accepted"}},
		{[]string{"--alpha", "0.1", "--beta", "0.1", "--max-games", "2"}, []string{"SPRT", "(of 2)"}},
	}
	for _, c := range cases {
		var out, errOut strings.Builder
		if code := run(c.args, &out, &errOut); code != 0 {
			t.Errorf("%v: exit %d: %s", c.args, code, errOut.String())
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(out.String(), w) {
				t.Errorf("%v: output lacks %q:\n%s", c.args, w, out.String())
			}
		}
	}
}

func TestRunRejectsBadFlags(t *testing.T) {
	cases := [][]string{
		{"--games", "10", "x", "--max-games", "20"},
		{"--a", "nobody"},
		{"--b", ""},
		{"--elo0", "x"},
		{"--elo1", "NaN"},
		{"--elo0", "10", "--elo1", "5"},
		{"--alpha", "0"},
		{"--beta", "1.5"},
		{"--max-games", "0"},
		{"--max-games", "-1"},
		{"--games", "10", "--max-games", "20"},
	}
	for _, args := range cases {
		var out, errOut strings.Builder
		if code := run(args, &out, &errOut); code == 0 || errOut.Len() == 0 {
			t.Errorf("%v: exit %d, stderr %q; want an error", args, code, errOut.String())
		}
	}
}
