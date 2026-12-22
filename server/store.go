// Package server implements the Shogello match server.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"shogello/engine"
	"shogello/kifu"
)

// Record is one line of results.jsonl: how and why a game ended.
type Record struct {
	Game     string    `json:"game"`
	Black    string    `json:"black"`
	White    string    `json:"white"`
	Result   string    `json:"result"`
	Reason   string    `json:"reason"`
	Plies    int       `json:"plies"`
	KifuPath string    `json:"kifu_path"`
	Time     time.Time `json:"time"`
}

// Store writes finished games under a data directory:
// kifu/<time>-<game>.kifu and an append-only results.jsonl.
type Store struct {
	dir string
	mu  sync.Mutex // serializes appends to results.jsonl
}

// NewStore returns a store rooted at dir (created on the first Save).
func NewStore(dir string) *Store { return &Store{dir: dir} }

var gameIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Save writes the kifu of a finished game and appends rec (with Plies and
// KifuPath filled in) to results.jsonl. It returns the kifu path.
func (s *Store) Save(h kifu.Header, moves []string, res engine.Result, rec Record) (string, error) {
	if !gameIDPattern.MatchString(rec.Game) {
		return "", fmt.Errorf("bad game id %q", rec.Game)
	}
	if rec.Time.IsZero() {
		rec.Time = time.Now()
	}
	kifuDir := filepath.Join(s.dir, "kifu")
	if err := os.MkdirAll(kifuDir, 0o755); err != nil {
		return "", err
	}
	name := rec.Time.UTC().Format("20060102-150405") + "-" + rec.Game + ".kifu"
	path := filepath.Join(kifuDir, name)
	if err := writeFileAtomic(path, []byte(kifu.WriteEnded(h, moves, res, rec.Reason))); err != nil {
		return "", err
	}

	rec.Plies = len(moves)
	rec.KifuPath = path
	line, err := json.Marshal(rec)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return path, appendLine(filepath.Join(s.dir, "results.jsonl"), line)
}

// appendLine appends line and a newline to the file at path. If the file ends
// in the middle of a line (an earlier write was cut short), it ends that line
// first, so that the new one stays readable.
func appendLine(path string, line []byte) (err error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if size := info.Size(); size > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, size-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	_, err = f.Write(append(line, '\n'))
	return err
}

// writeFileAtomic writes data to a temporary file next to path and renames it.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".kifu-*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}
