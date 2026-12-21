package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	"shogello/proto"
	"shogello/server"
)

// reasons are the end reasons in the order they are shown.
var reasons = []string{
	proto.ReasonKingCaptured, proto.ReasonMoveLimit, proto.ReasonNoMoves,
	proto.ReasonIllegalMove, proto.ReasonTimeout, proto.ReasonDisconnect,
}

// filter selects the games to count.
type filter struct {
	name  string    // either player; "" selects every player
	since time.Time // games that ended at or after it; zero selects every time
}

func (f filter) match(r server.Record) bool {
	return (f.name == "" || r.Black == f.name || r.White == f.name) && !r.Time.Before(f.since)
}

// faults counts the abnormal ends a player caused, by reason.
type faults struct {
	IllegalMove int `json:"illegal_move"`
	Timeout     int `json:"timeout"`
	Disconnect  int `json:"disconnect"`
}

// add counts reason and reports whether it is an abnormal end.
func (f *faults) add(reason string) bool {
	switch reason {
	case proto.ReasonIllegalMove:
		f.IllegalMove++
	case proto.ReasonTimeout:
		f.Timeout++
	case proto.ReasonDisconnect:
		f.Disconnect++
	default:
		return false
	}
	return true
}

func abnormal(reason string) bool { return new(faults).add(reason) }

// tally is the record of one AI. Wins, Losses, Draws and WinRate cover only the
// games that ended normally.
type tally struct {
	Wins    int      `json:"wins"`
	Losses  int      `json:"losses"`
	Draws   int      `json:"draws"`
	WinRate *float64 `json:"win_rate"` // a draw is half a win; null without games

	AbnormalWins   int    `json:"abnormal_wins"` // the opponent was at fault
	AbnormalLosses faults `json:"abnormal_losses"`
}

// add counts a game the player won, lost or (neither) drew.
func (t *tally) add(won, lost bool, reason string) {
	switch {
	case abnormal(reason) && won:
		t.AbnormalWins++
	case abnormal(reason):
		t.AbnormalLosses.add(reason)
	case won:
		t.Wins++
	case lost:
		t.Losses++
	default:
		t.Draws++
	}
}

func (t *tally) setWinRate() {
	if n := t.Wins + t.Losses + t.Draws; n > 0 {
		rate := (float64(t.Wins) + 0.5*float64(t.Draws)) / float64(n)
		t.WinRate = &rate
	}
}

type agentStats struct {
	Name  string `json:"name"`
	Black tally  `json:"black"` // as the first player
	White tally  `json:"white"`
	Total tally  `json:"total"`
}

// matchup is the record between two AIs, A <= B by name. When an AI plays
// itself, A is the black side and B the white side.
type matchup struct {
	A               string `json:"a"`
	B               string `json:"b"`
	AWins           int    `json:"a_wins"` // normal ends only, as are BWins and Draws
	BWins           int    `json:"b_wins"`
	Draws           int    `json:"draws"`
	AAbnormalLosses faults `json:"a_abnormal_losses"`
	BAbnormalLosses faults `json:"b_abnormal_losses"`
}

// report is the aggregate that both output formats show.
type report struct {
	Games    int            `json:"games"`
	Agents   []agentStats   `json:"agents"`
	Matchups []matchup      `json:"matchups"`
	Reasons  map[string]int `json:"reasons"`
}

// parseRecord parses one line of results.jsonl and checks the fields that the
// aggregation relies on.
func parseRecord(line []byte) (server.Record, error) {
	var r server.Record
	if err := json.Unmarshal(line, &r); err != nil {
		return r, err
	}
	switch {
	case r.Black == "" || r.White == "":
		return r, errors.New("missing player name")
	case r.Time.IsZero():
		return r, errors.New("missing time")
	case !slices.Contains(reasons, r.Reason):
		return r, fmt.Errorf("unknown reason %q", r.Reason)
	case r.Result != proto.ResultBlack && r.Result != proto.ResultWhite && r.Result != proto.ResultDraw:
		return r, fmt.Errorf("unknown result %q", r.Result)
	case r.Result == proto.ResultDraw && abnormal(r.Reason):
		return r, fmt.Errorf("a draw cannot end by %s", r.Reason)
	}
	return r, nil
}

// aggregate counts the games of a results.jsonl stream that f selects. A broken
// line is passed to warn with its line number and skipped.
func aggregate(in io.Reader, f filter, warn func(line int, err error)) (report, error) {
	rep := report{Reasons: map[string]int{}}
	for _, reason := range reasons {
		rep.Reasons[reason] = 0
	}
	agents := map[string]*agentStats{}
	matchups := map[[2]string]*matchup{}
	// Not a bufio.Scanner: a broken line of any length must not stop the read.
	br := bufio.NewReader(in)
	for n := 1; ; n++ {
		line, err := br.ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return report{}, err
		}
		if len(bytes.TrimSpace(line)) > 0 {
			if r, perr := parseRecord(line); perr != nil {
				warn(n, perr)
			} else if f.match(r) {
				rep.add(r, f.name, agents, matchups)
			}
		}
		if err != nil {
			break
		}
	}

	rep.Agents = make([]agentStats, 0, len(agents))
	for _, name := range slices.Sorted(maps.Keys(agents)) {
		a := agents[name]
		a.Black.setWinRate()
		a.White.setWinRate()
		a.Total.setWinRate()
		rep.Agents = append(rep.Agents, *a)
	}
	rep.Matchups = make([]matchup, 0, len(matchups))
	for _, m := range matchups {
		rep.Matchups = append(rep.Matchups, *m)
	}
	slices.SortFunc(rep.Matchups, func(x, y matchup) int {
		return cmp.Or(cmp.Compare(x.A, y.A), cmp.Compare(x.B, y.B))
	})
	return rep, nil
}

// add counts one game. With a name, only that AI gets a row of its own: the
// rows of its opponents would cover only their games against it.
func (rep *report) add(r server.Record, name string, agents map[string]*agentStats, matchups map[[2]string]*matchup) {
	rep.Games++
	rep.Reasons[r.Reason]++
	blackWon, whiteWon := r.Result == proto.ResultBlack, r.Result == proto.ResultWhite

	side := func(player string, black bool) {
		if name != "" && player != name {
			return
		}
		a := agents[player]
		if a == nil {
			a = &agentStats{Name: player}
			agents[player] = a
		}
		won, lost, color := blackWon, whiteWon, &a.Black
		if !black {
			won, lost, color = whiteWon, blackWon, &a.White
		}
		color.add(won, lost, r.Reason)
		a.Total.add(won, lost, r.Reason)
	}
	side(r.Black, true)
	side(r.White, false)

	a, b, aWon, bWon := r.Black, r.White, blackWon, whiteWon
	if a > b {
		a, b, aWon, bWon = b, a, bWon, aWon
	}
	m := matchups[[2]string{a, b}]
	if m == nil {
		m = &matchup{A: a, B: b}
		matchups[[2]string{a, b}] = m
	}
	switch {
	case abnormal(r.Reason) && aWon:
		m.BAbnormalLosses.add(r.Reason)
	case abnormal(r.Reason):
		m.AAbnormalLosses.add(r.Reason)
	case aWon:
		m.AWins++
	case bWon:
		m.BWins++
	default:
		m.Draws++
	}
}
