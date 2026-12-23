package kifu

import (
	"testing"

	"shogello/proto"
)

func TestLineReason(t *testing.T) {
	for line, want := range map[string]string{
		"# 理由：時間切れ":     proto.ReasonTimeout,
		"# 理由：反則":       proto.ReasonIllegalMove,
		"# 理由：切断":       proto.ReasonDisconnect,
		"  # 理由：切断\r\n": proto.ReasonDisconnect,
		"# 理由：投了":       "",
		"# 理由：":         "",
		"理由：反則":         "",
		"時間切れ":          "",
		"まで2手で先手の勝ち":    "",
		"":              "",
	} {
		if got := LineReason(line); got != want {
			t.Errorf("LineReason(%q) = %q, want %q", line, got, want)
		}
	}
}
