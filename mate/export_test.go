package mate

import (
	"context"

	"shogello/engine"
)

// SharedTableVerdicts searches the states one after another in one
// transposition table, as the nodes of a single search share it. It lets a test
// put positions that differ only in the plies played into the same table.
func SharedTableVerdicts(states ...*engine.State) []Verdict {
	table := map[position]entry{}
	verdicts := make([]Verdict, 0, len(states))
	for _, s := range states {
		t := &search{ctx: context.Background(), state: s.Clone(), attacker: s.Turn(), table: table}
		root := t.position()
		t.visit(root, infinite, infinite)
		v := NoMate
		if table[root].phi == 0 {
			v = Mate
		}
		verdicts = append(verdicts, v)
	}
	return verdicts
}
