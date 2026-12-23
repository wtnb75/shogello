package main

import (
	"io"

	"shogello/strength"
)

func reportTimes(w io.Writer, t *strength.MoveTimes) {
	printf(w, "time per move: A %.1fms, B %.1fms\n", t.Millis(0), t.Millis(1))
}
