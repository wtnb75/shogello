package kifu

import (
	"strings"
	"testing"
	"unicode"
)

// Commands print parse errors on a terminal, so text taken from a record must
// not carry raw control characters into them.
func TestParseErrorsQuoteControlCharacters(t *testing.T) {
	const esc, csi = "\x1b[2J", "\u009b2J"
	tests := []struct {
		name, text, want string
	}{
		{"stones", "# 持ち石：" + esc + "　手数上限：100", "持ち石 is not an integer"},
		{"stones C1", "# 持ち石：" + csi + "　手数上限：100", "持ち石 is not an integer"},
		{"move limit", "# 持ち石：5　手数上限：" + esc, "手数上限 is not an integer"},
		{"move limit C1", "# 持ち石：5　手数上限：" + csi, "手数上限 is not an integer"},
		{"version", "# shogello棋譜 " + esc, "unsupported version"},
		{"destination", esc, "bad destination"},
		{"piece", "７六" + esc, "unknown piece"},
		{"origin", "７六歩" + esc, "bad origin square"},
		{"origin C1", "７六歩" + csi, "bad origin square"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, err := Parse(tt.text)
			if err == nil {
				t.Fatal("Parse succeeded")
			}
			msg := err.Error()
			if !strings.Contains(msg, tt.want) {
				t.Errorf("error %q does not contain %q", msg, tt.want)
			}
			if strings.ContainsFunc(msg, unicode.IsControl) {
				t.Errorf("error %q has a raw control character", msg)
			}
			if !strings.Contains(msg, `\x1b`) && !strings.Contains(msg, `\u009b`) {
				t.Errorf("error %q does not show the value escaped", msg)
			}
		})
	}
}
