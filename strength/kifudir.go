package strength

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"shogello/client"
	"shogello/engine"
	"shogello/kifu"
)

// KifuWriter creates dir and returns a callback that writes the record of each
// game of a match between nameA and nameB to it. The file names carry the start
// time of the run and the game number, so they sort in game order and a later
// run does not overwrite them.
func KifuWriter(dir, nameA, nameB string, start time.Time) (func(client.MatchGame) error, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	prefix := start.UTC().Format("20060102-150405.000000")
	return func(g client.MatchGame) error {
		h := kifu.Header{Stones: engine.DefaultStones, MoveLimit: engine.DefaultMoveLimit, Black: nameA, White: nameB}
		if !g.ABlack {
			h.Black, h.White = nameB, nameA
		}
		path := filepath.Join(dir, fmt.Sprintf("%s-%06d.kifu", prefix, g.Number))
		if err := os.WriteFile(path, []byte(kifu.WriteEnded(h, g.Result.Moves, g.Result.Result, g.Result.Reason)), 0o644); err != nil {
			return fmt.Errorf("kifu: %w", err)
		}
		return nil
	}, nil
}
