package kifu

import "testing"

func TestResultLine(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"   1 ７六歩(77)\nまで1手で先手の勝ち", "まで1手で先手の勝ち"},
		{"\ufeffまで0手で後手の勝ち\r\n", "まで0手で後手の勝ち"},
		{"  まで0手で引き分け  \n\n", "まで0手で引き分け"},
		{"# まで\n   1 ７六歩(77)", ""},
		{"", ""},
	} {
		if got := ResultLine(tc.text); got != tc.want {
			t.Errorf("ResultLine(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}
