package main

import (
	"context"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"shogello/engine"
	"shogello/kifu"
	"shogello/opening"
	"shogello/strength"
)

// sectionNames are the parts of the document that this tool writes.
var sectionNames = []string{"default", "timed", "param", "style", "conditions"}

// render replaces what doc holds between the markers
// <!-- strength:begin NAME --> and <!-- strength:end NAME --> of each section.
func render(doc string, sections map[string]string) (string, error) {
	for _, name := range slices.Sorted(maps.Keys(sections)) {
		begin, end := "<!-- strength:begin "+name+" -->\n", "<!-- strength:end "+name+" -->"
		head, rest, ok := strings.Cut(doc, begin)
		if !ok {
			return "", fmt.Errorf("no marker %q", strings.TrimSpace(begin))
		}
		_, tail, ok := strings.Cut(rest, end)
		if !ok {
			return "", fmt.Errorf("no marker %q after its begin", end)
		}
		doc = head + begin + sections[name] + end + tail
	}
	return doc, nil
}

// table renders a Markdown table.
func table(head []string, rows [][]string) string {
	var sb strings.Builder
	line := func(cells []string) { sb.WriteString("| " + strings.Join(cells, " | ") + " |\n") }
	line(head)
	line(slices.Repeat([]string{"---"}, len(head)))
	for _, row := range rows {
		line(row)
	}
	return sb.String()
}

// strengthCells are the games, the win rate, its interval and the Elo
// difference of A.
func strengthCells(r result) []string {
	sum := r.summary()
	lo, hi := sum.Wilson95()
	elo := fmt.Sprintf("%+.0f", sum.Elo())
	if math.IsInf(sum.Elo(), 0) {
		elo = strings.Replace(elo, "Inf", "∞", 1)
	}
	return []string{fmt.Sprint(r.Games), fmt.Sprintf("%.1f%%", 100*sum.Score()), fmt.Sprintf("%.1f - %.1f%%", 100*lo, 100*hi), elo}
}

func millis(ms float64) string { return fmt.Sprintf("%.1f", ms) }

// tables renders the sections that come from the record alone.
func tables(rec record) map[string]string {
	head := []string{"局数", "A の勝率", "95% 信頼区間", "Elo 差", "A の 1 手 (ms)", "B の 1 手 (ms)", "時間切れ負け A / B", "反則負け A / B"}
	var defaults, timed, param, conditions [][]string
	count := map[[5]string]int{}
	var order [][5]string
	for _, r := range rec.Results {
		rest := []string{millis(r.AMillisPerMove), millis(r.BMillisPerMove), fmt.Sprintf("%d / %d", r.ATimeouts, r.BTimeouts), fmt.Sprintf("%d / %d", r.AIllegal, r.BIllegal)}
		switch r.Kind {
		case kindDefault:
			defaults = append(defaults, slices.Concat([]string{r.A, r.B}, strengthCells(r), rest))
		case kindTimed:
			timed = append(timed, slices.Concat([]string{r.MoveTime.String(), r.A, r.B}, strengthCells(r), rest))
		case kindParam:
			param = append(param, slices.Concat([]string{r.A}, strengthCells(r), rest))
		}
		c := [5]string{r.Date, r.Commit, r.CPU, fmt.Sprint(r.Seed), fmt.Sprint(r.Parallel)}
		if count[c] == 0 {
			order = append(order, c)
		}
		count[c]++
	}
	for _, c := range order {
		conditions = append(conditions, append(c[:], fmt.Sprint(count[c])))
	}
	return map[string]string{
		"default": table(append([]string{"A", "B"}, head...), defaults),
		"timed":   table(append([]string{"1 手の時間", "A", "B"}, head...), timed),
		"param":   table(append([]string{"A（B は同じ AI の既定値）"}, head...), param),
		"conditions": fmt.Sprintf("持ち石 %d、手数上限 %d。序盤はランダムな %d 手で、1 つの序盤につき先後を入れ替えて 2 局。\n\n",
			engine.DefaultStones, engine.DefaultMoveLimit, opening.DefaultPlies) +
			table([]string{"日付", "commit", "CPU", "乱数の種", "並列数", "組の数"}, conditions),
	}
}

// styleTable renders how the agents of the default matches won and lost.
func styleTable(a strength.Analysis) string {
	var rows, ends [][]string
	for _, name := range slices.Sorted(maps.Keys(a.Agents)) {
		s := a.Agents[name]
		per := func(n int) string { return fmt.Sprintf("%.1f", float64(n)/float64(max(s.Games, 1))) }
		rows = append(rows, []string{kifu.PrintableName(name), fmt.Sprint(s.Games),
			fmt.Sprintf("%d / %d / %d", s.Wins, s.Losses, s.Draws), fmt.Sprintf("%d/%d", s.BlackWins, s.BlackGames),
			per(s.Plies), per(s.Drops), per(s.Flips), per(s.Flipped),
			fmt.Sprintf("%d 局", s.MateGames), fmt.Sprintf("%d (%d)", s.Missed, s.MissedUnsure), fmt.Sprintf("%d (%d)", s.Gave, s.GaveUnsure)})
		kinds := map[string][]string{}
		for _, key := range slices.Sorted(maps.Keys(s.Ends)) {
			outcome, reason, _ := strings.Cut(key, ":")
			kinds[outcome] = append(kinds[outcome], fmt.Sprintf("%s %d", reason, s.Ends[key]))
		}
		cell := func(outcome string) string { return strings.Join(kinds[outcome], "、") }
		ends = append(ends, []string{kifu.PrintableName(name), cell("won"), cell("lost"), cell("draw")})
	}
	return table([]string{"AI", "局数", "勝 / 敗 / 分", "先手の勝ち", "平均手数", "石打ち/局", "寝返らせた駒/局", "寝返られた駒/局",
		"詰みを調べた局数", "詰みを逃した手（不明）", "詰みを与えた手（不明）"}, rows) +
		"\n" + table([]string{"AI", "勝ち方", "負け方", "引き分け"}, ends) +
		"\n`king` は王を取る（寝返らせる）、`move_limit` は手数上限での駒の差、`no_moves` は指せる手が無い、`timeout` は時間切れ、`illegal` は反則。\n"
}

// analyzeDefaults sums up the records of the default matches of a run.
func analyzeDefaults(ctx context.Context, matches []match, dir string, mateGames, mateNodes int) (strength.Analysis, error) {
	all := strength.Analysis{Agents: map[string]*strength.Side{}}
	for _, m := range matches {
		if m.Kind != kindDefault {
			continue
		}
		a, err := strength.Analyze(ctx, filepath.Join(dir, matchDir(m)), opening.DefaultPlies, mateGames, mateNodes)
		if err != nil {
			return all, err
		}
		all.Merge(a)
	}
	return all, nil
}
