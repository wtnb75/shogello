package kifu

import (
	"strconv"
	"strings"
	"unicode"
)

// PrintableName quotes a player name of a record that would break a table,
// control the terminal or look like another name: the server accepts any
// non-empty name. A name with a double quote is quoted too, so that it cannot
// pass for a quoted one.
func PrintableName(name string) string {
	if strings.TrimSpace(name) != name || strings.Contains(name, `"`) || strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.Quote(name)
	}
	return name
}
