package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"shogello/client"
	"shogello/engine"
)

// Games side by side slow each other down, so the matches with a time limit
// have their own number of shards at once.
func TestTimedMatchParallel(t *testing.T) {
	cfg := testConfig(t, 1, 4)
	cfg.timedParallel = 1
	m := match{Kind: kindTimed, A: "greedy", B: "random", MoveTime: time.Second}
	for _, want := range []int{1, 2} {
		cfg.timedParallel = want
		r, err := runMatch(m, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if r.Parallel != want {
			t.Errorf("timed match ran %d at once, want %d", r.Parallel, want)
		}
	}
}

type illegalAgent struct{}

func (illegalAgent) Choose(context.Context, *engine.State, []engine.Move) (engine.Move, error) {
	return engine.Move{}, nil
}

func TestIllegalLossesKept(t *testing.T) {
	original := parse
	t.Cleanup(func() { parse = original })
	parse = func(spec string) (func(int64) client.Agent, error) {
		if spec == "illegal" {
			return func(int64) client.Agent { return illegalAgent{} }, nil
		}
		return original(spec)
	}
	m := match{Kind: kindParam, A: "illegal", B: "random"}
	r, err := runMatch(m, testConfig(t, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	if r.AIllegal != 2 || r.BIllegal != 0 || r.summary().AIllegal != 2 {
		t.Errorf("%+v", r)
	}
	var out strings.Builder
	printResult(&out, r, record{})
	if !strings.Contains(out.String(), "illegal move losses: A 2, B 0") {
		t.Errorf("output lacks the illegal losses:\n%s", out.String())
	}
	if got := tables(record{Results: []result{r}})["param"]; !strings.Contains(got, "| 2 / 0 |") || !strings.Contains(got, "反則負け") {
		t.Errorf("table lacks the illegal losses:\n%s", got)
	}
}
