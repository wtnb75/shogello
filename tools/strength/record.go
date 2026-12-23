package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"shogello/client"
)

// result is what one match gave, and the conditions it was played in.
type result struct {
	match
	Games, AWins, BWins, Draws     int
	ATimeouts, BTimeouts           int
	AIllegal, BIllegal             int
	AMillisPerMove, BMillisPerMove float64
	Commit, CPU, Date              string // Commit ends in "-dirty" with uncommitted changes
	Seed                           int64
	Parallel                       int
}

// summary rebuilds the counts, from which the win rate, the interval and the Elo
// difference are computed: the latter can be infinite, which JSON cannot hold.
func (r result) summary() client.Summary {
	return client.Summary{AWins: r.AWins, BWins: r.BWins, Draws: r.Draws, ATimeouts: r.ATimeouts, BTimeouts: r.BTimeouts, AIllegal: r.AIllegal, BIllegal: r.BIllegal}
}

// record is the results kept to compare a later measurement with.
type record struct{ Results []result }

func (rec record) find(m match) (result, bool) {
	i := slices.IndexFunc(rec.Results, func(r result) bool { return r.match == m })
	if i < 0 {
		return result{}, false
	}
	return rec.Results[i], true
}

// put replaces the result of the same match, or adds r.
func (rec *record) put(r result) {
	i := slices.IndexFunc(rec.Results, func(o result) bool { return o.match == r.match })
	if i < 0 {
		rec.Results = append(rec.Results, r)
		return
	}
	rec.Results[i] = r
}

// loadRecord reads the record at path; a missing file is an empty record.
func loadRecord(path string) (record, error) {
	var rec record
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return rec, nil
	}
	if err != nil {
		return rec, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return rec, fmt.Errorf("%s: %w", path, err)
	}
	return rec, nil
}

// save replaces the file at path, so that an interrupted run keeps what it had.
func (rec record) save(path string) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(path, append(data, '\n'))
}

func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func matchTitle(m match) string {
	title := m.A + " vs " + m.B
	if m.MoveTime > 0 {
		title += " (" + m.MoveTime.String() + " per move)"
	}
	return title
}

// printResult shows r beside the result of the same match in old.
func printResult(w io.Writer, r result, old record) {
	printf := func(format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }
	sum := r.summary()
	lo, hi := sum.Wilson95()
	printf("%s: %d games, A %.1f%% (%.1f-%.1f%%), Elo %+.0f, %.1fms / %.1fms per move\n",
		matchTitle(r.match), r.Games, 100*sum.Score(), 100*lo, 100*hi, sum.Elo(), r.AMillisPerMove, r.BMillisPerMove)
	if r.ATimeouts+r.BTimeouts > 0 {
		printf("  timeout losses: A %d, B %d\n", r.ATimeouts, r.BTimeouts)
	}
	if r.AIllegal+r.BIllegal > 0 {
		printf("  illegal move losses: A %d, B %d\n", r.AIllegal, r.BIllegal)
	}
	o, ok := old.find(r.match)
	if !ok {
		printf("  no record\n")
		return
	}
	sum = o.summary()
	lo, hi = sum.Wilson95()
	printf("  previous %.1f%% (%.1f-%.1f%%), %.1fms / %.1fms per move, commit %s, %s",
		100*sum.Score(), 100*lo, 100*hi, o.AMillisPerMove, o.BMillisPerMove, o.Commit, o.Date)
	var differs []string
	for _, d := range []struct {
		name string
		same bool
	}{
		{"Games", r.Games == o.Games}, {"Seed", r.Seed == o.Seed}, {"CPU", r.CPU == o.CPU}, {"Parallel", r.Parallel == o.Parallel},
	} {
		if !d.same {
			differs = append(differs, d.name)
		}
	}
	if len(differs) > 0 {
		printf("; differs: %s", strings.Join(differs, ", "))
	}
	printf("\n")
}
