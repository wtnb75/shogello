package tui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"shogello/engine"
)

var nonASCII = regexp.MustCompile(`[^\x00-\x7f]`)

func TestEveryCell(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		for kind := engine.King; kind <= engine.Stone; kind++ {
			for _, owner := range []engine.Color{engine.Black, engine.White} {
				for _, flipped := range []bool{false, true} {
					b := Board{ASCII: ascii}
					b.Pieces[0] = engine.Piece{Kind: kind, Owner: owner}
					b.Flipped[0] = flipped
					cell := ansi.Strip(b.cell(0))
					if ansi.StringWidth(cell) != 4 || strings.Trim(cell, " v*") == "" {
						t.Errorf("ascii=%v kind=%d: cell %q", ascii, kind, cell)
					}
					if ascii && nonASCII.MatchString(cell) {
						t.Errorf("kind=%d: non-ASCII cell %q", kind, cell)
					}
				}
			}
		}
	}
}
