package strength

import (
	"testing"

	"shogello/engine"
	"shogello/proto"
)

func TestAnalyzeReasonKeys(t *testing.T) {
	for reason, key := range map[string]string{
		proto.ReasonTimeout:     "timeout",
		proto.ReasonIllegalMove: "illegal",
		proto.ReasonDisconnect:  "disconnect",
	} {
		dir := writeRecords(t, record(t, 100, "x", "y", nil, engine.BlackWin, reason))
		a := analyze(t, dir, 0, 0, 1)
		if a.Unreadable != 0 || a.Agents["x"].Ends["won:"+key] != 1 || a.Agents["y"].Ends["lost:"+key] != 1 {
			t.Errorf("%s: unreadable %d, x %+v, y %+v", reason, a.Unreadable, a.Agents["x"], a.Agents["y"])
		}
	}
}
