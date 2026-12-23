// Command strength measures how strong the agents are and keeps a record to
// compare a later measurement with.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"shogello/client"
	"shogello/engine"
	"shogello/mate"
	"shogello/opening"
	"shogello/strength"
)

const (
	// shardOpenings is the openings that one pair of agents plays. The split
	// does not depend on -parallel, so neither do the results.
	shardOpenings = 10
	// timedOpenings is the openings played one game at a time to measure the
	// time of a move when the match itself ran in parallel.
	timedOpenings = 5
)

var parse = strength.ParseAgent

// config is what the matches of a run share.
type config struct {
	games             int
	seed              int64
	parallel          int
	timedParallel     int // of the matches with a time limit
	openings          [][]engine.Move
	dir               string // of the records of this run
	commit, cpu, date string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	printf := func(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
	fs := flag.NewFlagSet("strength", flag.ContinueOnError)
	fs.SetOutput(stderr)
	games := fs.Int("games", 200, "games of each match: two from each opening")
	seed := fs.Int64("seed", 1, "random seed of the openings and the agents")
	parallel := fs.Int("parallel", 4, "shards of a match played at once")
	timedParallel := fs.Int("timed-parallel", 1, "shards played at once in a match with a move time: moves are slower side by side")
	timedList := fs.String("timed", "100ms,500ms", "move times of the alphabeta-mcts matches, comma separated (empty: none)")
	out := fs.String("out", "strength-out", "directory of the game records")
	recordPath := fs.String("record", "docs/strength/record.json", "file of the results to compare with")
	save := fs.Bool("save", false, "with an agent name: update the record and the document with the results")
	docPath := fs.String("doc", "docs/strength.md", "document whose tables are written")
	mateGames := fs.Int("mate-games", 20, "games of each default match searched for mates")
	mateNodes := fs.Int("mate-nodes", mate.DefaultMaxNodes, "node limit of one search for a mate")
	fs.Usage = func() {
		printf(stderr, "usage: strength [flags] [agent]\nWithout an agent name everything is measured and recorded.\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	bad := func(format string, a ...any) int {
		printf(stderr, "error: "+format+"\n", a...)
		return 2
	}
	// Parsing stops at the agent name, so flags after it would be lost.
	if fs.NArg() > 1 {
		return bad("unexpected argument %q (flags come before the agent name)", fs.Arg(1))
	}
	only := fs.Arg(0)
	if only != "" && !slices.Contains(strength.AgentNames(), only) {
		return bad("unknown agent %q; available: %s", only, strings.Join(strength.AgentNames(), ", "))
	}
	if *games < 2 || *games%2 != 0 {
		return bad("-games must be a positive even number")
	}
	if *parallel < 1 || *timedParallel < 1 {
		return bad("-parallel and -timed-parallel must be at least 1")
	}
	if *mateGames < 0 || *mateNodes < 1 {
		return bad("-mate-games must not be negative and -mate-nodes must be positive")
	}
	var timed []time.Duration
	if *timedList != "" {
		for _, s := range strings.Split(*timedList, ",") {
			d, err := time.ParseDuration(s)
			if err != nil || d <= 0 {
				return bad("-timed: want positive durations, got %q", s)
			}
			timed = append(timed, d)
		}
	}

	fail := func(err error) int {
		printf(stderr, "error: %v\n", err)
		return 1
	}
	old, err := loadRecord(*recordPath)
	if err != nil {
		return fail(err)
	}
	openings, err := opening.Generate(opening.Config{Count: *games / 2, Seed: *seed})
	if err != nil {
		return fail(err)
	}
	if len(openings) < *games/2 {
		printf(stderr, "warning: only %d openings, so %d games per match\n", len(openings), 2*len(openings))
	}
	start := time.Now()
	cfg := config{
		games: 2 * len(openings), seed: *seed, parallel: *parallel, timedParallel: *timedParallel, openings: openings,
		dir:    filepath.Join(*out, start.UTC().Format("20060102-150405.000000")),
		commit: commit(), cpu: cpu(), date: start.Format(time.DateOnly),
	}
	path := *recordPath
	write := only == "" || *save
	if !write {
		path = ""
	} else if err := checkDoc(*docPath); err != nil {
		// Better now than after hours of games.
		return fail(err)
	}
	matches := plan(only, timed)
	if err := measure(matches, cfg, old, path, stdout); err != nil {
		return fail(err)
	}
	if !write {
		return 0
	}
	rec, err := loadRecord(path)
	if err != nil {
		return fail(err)
	}
	var style string
	// The records of a run of one agent do not cover the other default matches.
	if only == "" {
		rec.Results = slices.DeleteFunc(rec.Results, func(r result) bool { return !slices.Contains(matches, r.match) })
		if err := rec.save(path); err != nil {
			return fail(err)
		}
		a, err := analyzeDefaults(context.Background(), matches, cfg.dir, *mateGames, *mateNodes)
		if err != nil {
			return fail(err)
		}
		style = styleTable(a)
	}
	if err := writeDoc(*docPath, rec, style); err != nil {
		return fail(err)
	}
	return 0
}

// checkDoc tells whether the document can take every section.
func checkDoc(path string) error {
	doc, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sections := map[string]string{}
	for _, name := range sectionNames {
		sections[name] = ""
	}
	if _, err := render(string(doc), sections); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// writeDoc writes the tables into the document; an empty style keeps the one
// it has.
func writeDoc(path string, rec record, style string) error {
	doc, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sections := tables(rec)
	if style != "" {
		sections["style"] = style
	}
	out, err := render(string(doc), sections)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return writeFile(path, []byte(out))
}

// measure plays the matches one after another and shows each result beside the
// one of old. With a path, the record is saved there after every match; a
// measurement of every match also drops the results that are no longer planned.
func measure(matches []match, cfg config, old record, path string, stdout io.Writer) error {
	rec := record{Results: slices.Clone(old.Results)}
	for i, m := range matches {
		start := time.Now()
		r, err := runMatch(m, cfg)
		if err != nil {
			return fmt.Errorf("%s: %w", matchTitle(m), err)
		}
		printResult(stdout, r, old)
		_, _ = fmt.Fprintf(stdout, "  [%d/%d, took %s]\n", i+1, len(matches), time.Since(start).Round(time.Second))
		if path == "" {
			continue
		}
		rec.put(r)
		if err := rec.save(path); err != nil {
			return err
		}
	}
	return nil
}

// matchDir names the directory of the records of a match.
func matchDir(m match) string {
	name := m.Kind + "_" + m.A + "_vs_" + m.B
	if m.MoveTime > 0 {
		name += "_" + m.MoveTime.String()
	}
	return strings.ReplaceAll(name, ":", "-")
}

// shard is a part of a match with its own agents, so that it plays the same
// games whatever runs beside it.
type shard struct {
	sum   client.Summary
	times strength.MoveTimes
	err   error
}

// playShard plays the openings between new agents. With a dir the records are
// written there.
func playShard(m match, seed int64, openings [][]engine.Move, dir string) shard {
	var s shard
	newA, errA := parse(m.A)
	newB, errB := parse(m.B)
	if s.err = errors.Join(errA, errB); s.err != nil {
		return s
	}
	opt := client.Options{MoveTimeout: m.MoveTime}
	if dir != "" {
		if opt.OnGame, s.err = strength.KifuWriter(dir, m.A, m.B, time.Now()); s.err != nil {
			return s
		}
	}
	opt.OnGame = s.times.Count(opt.OnGame)
	s.sum, s.err = client.MatchOpenings(newA(seed), newB(seed+1), openings, opt)
	return s
}

// runMatch plays one match, up to cfg.parallel shards at once.
func runMatch(m match, cfg config) (result, error) {
	r := result{match: m, Commit: cfg.commit, CPU: cfg.cpu, Date: cfg.date, Seed: cfg.seed, Parallel: cfg.parallel}
	if m.MoveTime > 0 {
		r.Parallel = max(cfg.timedParallel, 1)
	}
	chunks := slices.Collect(slices.Chunk(cfg.openings, shardOpenings))
	shards := make([]shard, len(chunks))
	slots := make(chan struct{}, r.Parallel)
	var wg sync.WaitGroup
	for i, chunk := range chunks {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			dir := filepath.Join(cfg.dir, matchDir(m), fmt.Sprintf("%03d", i))
			shards[i] = playShard(m, cfg.seed+2*int64(i), chunk, dir)
		})
	}
	wg.Wait()

	var times strength.MoveTimes
	for _, s := range shards {
		if s.err != nil {
			return r, s.err
		}
		r.AWins += s.sum.AWins
		r.BWins += s.sum.BWins
		r.Draws += s.sum.Draws
		r.ATimeouts += s.sum.ATimeouts
		r.BTimeouts += s.sum.BTimeouts
		r.AIllegal += s.sum.AIllegal
		r.BIllegal += s.sum.BIllegal
		times.Add(s.times)
	}
	r.Games = r.AWins + r.BWins + r.Draws

	// Games that ran side by side slow each other down.
	if r.Parallel > 1 {
		s := playShard(m, cfg.seed, cfg.openings[:min(timedOpenings, len(cfg.openings))], "")
		if s.err != nil {
			return r, s.err
		}
		times = s.times
	}
	r.AMillisPerMove, r.BMillisPerMove = times.Millis(0), times.Millis(1)
	return r, nil
}

// commit is the version of the code measured. Changes under docs/, where the
// measurement itself writes, do not count.
func commit() string {
	head, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return "unknown"
	}
	id := strings.TrimSpace(string(head))
	status, err := exec.Command("git", "status", "--porcelain", "--", ":/", ":(exclude,top)docs").Output()
	if err != nil || len(status) > 0 {
		id += "-dirty"
	}
	return id
}

// cpu names the processor, as far as the system tells.
func cpu() string {
	name := runtime.GOARCH
	if out, err := exec.Command("sysctl", "-n", "machdep.cpu.brand_string").Output(); err == nil {
		name = strings.TrimSpace(string(out))
	} else if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
		for line := range strings.Lines(string(data)) {
			if key, value, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(key) == "model name" {
				name = strings.TrimSpace(value)
				break
			}
		}
	}
	return fmt.Sprintf("%s (%d CPUs)", name, runtime.NumCPU())
}
