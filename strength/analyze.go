package strength

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"shogello/engine"
	"shogello/judge"
	"shogello/kifu"
	"shogello/proto"
)

// Side sums up the games of one agent.
type Side struct {
	Games, Wins, Losses, Draws int
	BlackGames, BlackWins      int
	// Ends counts how the games ended, keyed "won:king", "lost:timeout",
	// "draw:move_limit" and so on.
	Ends  map[string]int
	Plies int // total over the games, the openings included
	// Drops and Flips are what the agent did; Flipped is the pieces it lost to
	// a flip.
	Drops, Flips, Flipped int
	// MateGames is the games searched for mates.
	MateGames, Missed, Gave  int
	MissedUnsure, GaveUnsure int
}

// Analysis is what the records of a directory tell about each agent.
type Analysis struct {
	Agents     map[string]*Side
	Unreadable int // records that could not be used
}

// Merge adds what b tells to a.
func (a *Analysis) Merge(b Analysis) {
	a.Unreadable += b.Unreadable
	for name, o := range b.Agents {
		s := a.Agents[name]
		if s == nil {
			s = &Side{Ends: map[string]int{}}
			a.Agents[name] = s
		}
		s.Games += o.Games
		s.Wins += o.Wins
		s.Losses += o.Losses
		s.Draws += o.Draws
		s.BlackGames += o.BlackGames
		s.BlackWins += o.BlackWins
		s.Plies += o.Plies
		s.Drops += o.Drops
		s.Flips += o.Flips
		s.Flipped += o.Flipped
		s.MateGames += o.MateGames
		s.Missed += o.Missed
		s.Gave += o.Gave
		s.MissedUnsure += o.MissedUnsure
		s.GaveUnsure += o.GaveUnsure
		for end, n := range o.Ends {
			s.Ends[end] += n
		}
	}
}

// reasonEnds are the Ends keys of the ends that the board does not show.
var reasonEnds = map[string]string{
	proto.ReasonTimeout:     "timeout",
	proto.ReasonIllegalMove: "illegal",
	proto.ReasonDisconnect:  "disconnect",
}

var endNames = map[engine.EndReason]string{
	engine.KingLost:         "king",
	engine.MoveLimitReached: "move_limit",
	engine.NoMoves:          "no_moves",
}

// game is one record, replayed.
type game struct {
	names  [2]string // indexed by engine.Color
	moves  []engine.Move
	states []*engine.State // before each move, and the final one
	result engine.Result
	end    string
}

func readGame(path string) (game, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return game{}, err
	}
	text := string(data)
	final, h, moves, err := kifu.Parse(text)
	if err != nil {
		return game{}, err
	}
	g := game{names: [2]string{engine.Black: h.Black, engine.White: h.White}, moves: moves, result: final.Result()}
	s := engine.NewGame(h.Stones, h.MoveLimit)
	g.states = append(g.states, s.Clone())
	for _, m := range moves {
		if err := s.Apply(m); err != nil {
			return game{}, err
		}
		g.states = append(g.states, s.Clone())
	}
	for line := range strings.Lines(text) {
		if end, ok := reasonEnds[kifu.LineReason(line)]; ok {
			g.end = end
		}
	}
	if g.end == "" {
		if g.result == engine.Ongoing {
			return game{}, errors.New("the game has not ended")
		}
		g.end = endNames[final.EndReason()]
		return g, nil
	}
	// The record of such an end names the winner in its result line. Without
	// one, the player who was to move lost.
	switch line := kifu.ResultLine(text); {
	case strings.HasSuffix(line, "先手の勝ち"):
		g.result = engine.BlackWin
	case strings.HasSuffix(line, "後手の勝ち"):
		g.result = engine.WhiteWin
	case final.Turn() == engine.Black:
		g.result = engine.WhiteWin
	default:
		g.result = engine.BlackWin
	}
	return g, nil
}

// kifuFiles returns the .kifu files of dir and of the directories below it, in
// path order.
func kifuFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ".kifu" {
			files = append(files, path)
		}
		return err
	})
	slices.Sort(files)
	return files, err
}

// mateSample returns the indexes of the games, out of n, to search for mates:
// about mateGames of them, as evenly spaced pairs of consecutive games.
func mateSample(n, mateGames int) []int {
	pairs := (n + 1) / 2
	want := min((mateGames+1)/2, pairs)
	var games []int
	for k := range want {
		first := 2 * (k * pairs / want)
		games = append(games, first)
		if first+1 < n {
			games = append(games, first+1)
		}
	}
	return games
}

// Analyze reads the .kifu files of dir and of the directories below it. The
// first skip moves of every game are the opening: they are replayed but credited
// to nobody (no drops, flips or mates). mateGames games are also searched for
// mates with maxNodes per search, taken as evenly spaced pairs of consecutive
// games (in path order), so that each agent is sampled with both colors.
func Analyze(ctx context.Context, dir string, skip, mateGames, maxNodes int) (Analysis, error) {
	a := Analysis{Agents: map[string]*Side{}}
	files, err := kifuFiles(dir)
	if err != nil {
		return a, err
	}
	if len(files) == 0 {
		return a, errors.New("no .kifu file in " + dir)
	}
	sampled := mateSample(len(files), mateGames)
	for i, path := range files {
		g, err := readGame(path)
		if err != nil {
			a.Unreadable++
			continue
		}
		var sides [2]*Side
		for c, name := range g.names {
			if a.Agents[name] == nil {
				a.Agents[name] = &Side{Ends: map[string]int{}}
			}
			sides[c] = a.Agents[name]
		}
		count(sides, g, skip)
		if slices.Contains(sampled, i) {
			if err := countMates(ctx, sides, g, skip, maxNodes); err != nil {
				return a, err
			}
		}
	}
	return a, nil
}

// count adds everything about g but the mates.
func count(sides [2]*Side, g game, skip int) {
	for c, side := range sides {
		color := engine.Color(c)
		won := (g.result == engine.BlackWin) == (color == engine.Black)
		side.Games++
		side.Plies += len(g.moves)
		if color == engine.Black {
			side.BlackGames++
		}
		switch {
		case g.result == engine.Draw:
			side.Draws++
			side.Ends["draw:"+g.end]++
		case won:
			side.Wins++
			side.Ends["won:"+g.end]++
			if color == engine.Black {
				side.BlackWins++
			}
		default:
			side.Losses++
			side.Ends["lost:"+g.end]++
		}
	}
	for i := skip; i < len(g.moves); i++ {
		m, before, after := g.moves[i], g.states[i], g.states[i+1]
		mover := before.Turn()
		if m.IsDrop() {
			sides[mover].Drops++
		}
		for q := range engine.Square(engine.Size * engine.Size) {
			was, is := before.At(q), after.At(q)
			if q != m.To && was.Kind != engine.NoPiece && is.Kind != engine.NoPiece &&
				was.Owner != mover && is.Owner == mover {
				sides[mover].Flips++
				sides[mover.Opp()].Flipped++
			}
		}
	}
}

// countMates adds the mates that the players of g gave up or gave away.
func countMates(ctx context.Context, sides [2]*Side, g game, skip, maxNodes int) error {
	for _, side := range sides {
		side.MateGames++
	}
	for i := skip; i < len(g.moves); i++ {
		var line []judge.Ply
		for j := max(0, i-1); j <= i+1; j++ {
			p := judge.Ply{State: g.states[j].Clone()}
			if j > 0 {
				p.Move = g.moves[j-1]
			}
			line = append(line, p)
		}
		r := judge.Examine(ctx, maxNodes, line)
		if err := ctx.Err(); err != nil {
			return err
		}
		side := sides[g.states[i].Turn()]
		switch r.Missed {
		case judge.Yes:
			side.Missed++
		case judge.Unsure:
			side.MissedUnsure++
		}
		switch r.Gave {
		case judge.Yes:
			side.Gave++
		case judge.Unsure:
			side.GaveUnsure++
		}
	}
	return nil
}
