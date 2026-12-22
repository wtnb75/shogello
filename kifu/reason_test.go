package kifu

import (
	"strings"
	"testing"

	"shogello/engine"
	"shogello/proto"
)

func TestWriteEndedReasonLine(t *testing.T) {
	h := Header{Stones: 10, MoveLimit: 100, Black: "a", White: "b"}
	moves := []string{"７六歩(77)", "３四歩(33)"}
	for reason, line := range map[string]string{
		proto.ReasonTimeout:      "# 理由：時間切れ",
		proto.ReasonIllegalMove:  "# 理由：反則",
		proto.ReasonDisconnect:   "# 理由：切断",
		proto.ReasonKingCaptured: "",
		proto.ReasonMoveLimit:    "",
		proto.ReasonNoMoves:      "",
		"":                       "",
	} {
		for _, ms := range [][]string{moves, nil} {
			want := Write(h, ms, engine.BlackWin)
			if line != "" {
				want += "\n" + line
			}
			got := WriteEnded(h, ms, engine.BlackWin, reason)
			if got != want {
				t.Errorf("%q: got\n%s\nwant\n%s", reason, got, want)
			}
			if _, _, parsed, err := Parse(got); err != nil || len(parsed) != len(ms) {
				t.Errorf("%q: Parse = %d moves, %v; want %d moves", reason, len(parsed), err, len(ms))
			}
			if res := ResultLine(got); !strings.HasSuffix(res, "先手の勝ち") {
				t.Errorf("%q: ResultLine = %q", reason, res)
			}
		}
	}
}
