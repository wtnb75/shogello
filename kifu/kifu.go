// Package kifu writes and reads game records in the v1 format of docs/kifu.md.
package kifu

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"shogello/engine"
	"shogello/proto"
)

// Version is the format version written in the heading.
const Version = "v1"

// Header is the heading of a record: the game parameters and the player names.
type Header struct {
	Stones, MoveLimit int
	Black, White      string
}

// Write renders a record. moves are move texts (engine.State.FormatMove) without
// move numbers. A result line is added only when res is not Ongoing.
// The text has no trailing newline.
func Write(h Header, moves []string, res engine.Result) string {
	return WriteEnded(h, moves, res, "")
}

// reasonPrefix starts a reason line.
const reasonPrefix = "# 理由："

// reasonNames are the ends that the board does not show. A record names them in
// a comment line, which Parse ignores.
var reasonNames = map[string]string{
	proto.ReasonTimeout:     "時間切れ",
	proto.ReasonIllegalMove: "反則",
	proto.ReasonDisconnect:  "切断",
}

// WriteEnded is Write for a game that ended for reason, an end reason of package
// proto. A timeout, an illegal move and a disconnection add a reason line at the
// end; any other reason adds nothing.
func WriteEnded(h Header, moves []string, res engine.Result, reason string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "# shogello棋譜 %s\n", Version)
	fmt.Fprintf(&sb, "# 持ち石：%d　手数上限：%d\n", h.Stones, h.MoveLimit)
	sb.WriteString("手合割：平手\n")
	fmt.Fprintf(&sb, "先手：%s\n", oneLine(h.Black))
	fmt.Fprintf(&sb, "後手：%s\n", oneLine(h.White))
	sb.WriteString("手数----指手---------")
	for i, m := range moves {
		fmt.Fprintf(&sb, "\n%4d %s", i+1, m)
	}
	if line := FormatResult(res, len(moves)); line != "" {
		sb.WriteString("\n" + line)
	}
	if name, ok := reasonNames[reason]; ok {
		sb.WriteString("\n" + reasonPrefix + name)
	}
	return sb.String()
}

// LineReason returns the end reason of package proto that line, a line of a
// record, names, or "" if it is not a reason line.
func LineReason(line string) string {
	name, ok := strings.CutPrefix(strings.TrimSpace(line), reasonPrefix)
	if !ok {
		return ""
	}
	for reason, n := range reasonNames {
		if n == name {
			return reason
		}
	}
	return ""
}

// FormatResult returns the result line of a game that ended with res after plies
// moves, or "" while it is going on.
func FormatResult(res engine.Result, plies int) string {
	switch res {
	case engine.BlackWin:
		return fmt.Sprintf("まで%d手で先手の勝ち", plies)
	case engine.WhiteWin:
		return fmt.Sprintf("まで%d手で後手の勝ち", plies)
	case engine.Draw:
		return fmt.Sprintf("まで%d手で引き分け", plies)
	}
	return ""
}

func oneLine(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

// Render replays moves from the initial position of h and writes the record,
// including the result line if the game has ended.
func Render(h Header, moves []engine.Move) (string, error) {
	s := engine.NewGame(h.Stones, h.MoveLimit)
	texts := make([]string, 0, len(moves))
	for i, m := range moves {
		text, err := s.FormatMove(m)
		if err != nil {
			return "", fmt.Errorf("move %d: %w", i+1, err)
		}
		if err := s.Apply(m); err != nil {
			return "", fmt.Errorf("move %d: %w", i+1, err)
		}
		texts = append(texts, text)
	}
	return Write(h, texts, s.Result()), nil
}

// ParseError reports why a record was rejected. Ply is the number of the move
// being read (0 for errors in the heading).
type ParseError struct {
	Line int
	Ply  int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Ply > 0 {
		return fmt.Sprintf("line %d (move %d): %s", e.Line, e.Ply, e.Msg)
	}
	return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
}

var (
	reVersion = regexp.MustCompile(`^#\s*shogello棋譜(?:\s+(\S+))?`)
	reParams  = regexp.MustCompile(`^#\s*持ち石:\s*(\S+)\s+手数上限:\s*(\S+)`)
)

const turnMarks = "▲△▽☗☖"

// fold maps full-width ASCII (including digits and the colon) and the ideographic
// space to their half-width forms, and drops a BOM: the part of NFKC that
// docs/kifu.md asks for.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\ufeff':
			return -1
		case r == '\u3000':
			return ' '
		case r >= '！' && r <= '～':
			return r - 0xFEE0
		}
		return r
	}, s)
}

// canonical rewrites an accepted variant of a move text into the canonical form
// that engine.State.ParseMove reads: 不成 dropped, 王→玉, 竜→龍, and an
// ASCII file / rank in the destination turned into full-width / kanji.
func canonical(text string) string {
	text = strings.NewReplacer("不成", "", "王", "玉", "竜", "龍").Replace(text)
	r := []rune(text)
	if len(r) >= 2 {
		if r[0] >= '1' && r[0] <= '9' {
			r[0] = []rune("１２３４５６７８９")[r[0]-'1']
		}
		if r[1] >= '1' && r[1] <= '9' {
			r[1] = []rune("一二三四五六七八九")[r[1]-'1']
		}
	}
	return string(r)
}

// moveText strips the optional turn mark and move number in front of a move.
func moveText(line string) string {
	skipMark := func(s string) string {
		s = strings.TrimLeft(s, " ")
		if r := []rune(s); len(r) > 0 && strings.ContainsRune(turnMarks, r[0]) {
			return strings.TrimLeft(string(r[1:]), " ")
		}
		return s
	}
	line = skipMark(line)
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i > 0 && i < len(line) {
		// A number is followed by a space or a turn mark: "76歩(77)" has no number.
		next := []rune(line[i:])[0]
		if next == ' ' || strings.ContainsRune(turnMarks, next) {
			line = skipMark(line[i:])
		}
	}
	return line
}

// Parse reads a record, replays it from the initial position and returns the final
// state, the heading and the moves. The result comes from the moves; result lines
// ("まで…") are ignored.
func Parse(text string) (*engine.State, Header, []engine.Move, error) {
	h := Header{Stones: engine.DefaultStones, MoveLimit: engine.DefaultMoveLimit}
	var state *engine.State
	var moves []engine.Move

	for i, raw := range strings.Split(text, "\n") {
		lineNo := i + 1
		raw = strings.TrimSpace(strings.TrimPrefix(strings.TrimRight(raw, "\r"), "\ufeff"))
		line := strings.TrimSpace(fold(raw))
		if line == "" {
			continue
		}
		fail := func(msg string) (*engine.State, Header, []engine.Move, error) {
			ply := 0
			if state != nil || !strings.HasPrefix(line, "#") {
				ply = len(moves) + 1
			}
			return nil, Header{}, nil, &ParseError{Line: lineNo, Ply: ply, Msg: msg}
		}

		switch {
		case strings.HasPrefix(line, "#"):
			if state != nil {
				continue // headings after the first move are comments
			}
			if m := reVersion.FindStringSubmatch(line); m != nil {
				if m[1] != Version {
					return fail(fmt.Sprintf("unsupported version %q (want %s)", m[1], Version))
				}
			} else if m := reParams.FindStringSubmatch(line); m != nil {
				stones, err1 := strconv.Atoi(m[1])
				limit, err2 := strconv.Atoi(m[2])
				switch {
				case err1 != nil:
					return fail(fmt.Sprintf("持ち石 is not an integer: %q", m[1]))
				case err2 != nil:
					return fail(fmt.Sprintf("手数上限 is not an integer: %q", m[2]))
				case stones < 0:
					return fail("持ち石 must not be negative")
				case limit < 1:
					return fail("手数上限 must be at least 1")
				}
				h.Stones, h.MoveLimit = stones, limit
			}
		case strings.HasPrefix(line, "先手"), strings.HasPrefix(line, "後手"):
			if state == nil {
				if strings.HasPrefix(line, "先手") {
					h.Black = rawName(raw)
				} else {
					h.White = rawName(raw)
				}
			}
		case strings.HasPrefix(line, "手合割"), strings.HasPrefix(line, "手数----"), strings.HasPrefix(line, "まで"):
			// ignored
		default:
			if state == nil {
				state = engine.NewGame(h.Stones, h.MoveLimit)
			}
			if state.Result() != engine.Ongoing {
				return fail("move after the game ended")
			}
			text := canonical(moveText(line))
			m, err := state.ParseMove(text)
			if err != nil {
				return fail(err.Error())
			}
			// The game is not over, so Apply only rejects an illegal move. Its
			// message shows square indexes; quote the move of the record instead.
			if err := state.Apply(m); err != nil {
				return fail(fmt.Sprintf("illegal move %q", text))
			}
			moves = append(moves, m)
		}
	}
	if state == nil {
		state = engine.NewGame(h.Stones, h.MoveLimit)
	}
	return state, h, moves, nil
}

// rawName returns the player name of a "先手：name" line, as written.
func rawName(raw string) string {
	r := []rune(raw)
	if len(r) < 3 {
		return ""
	}
	return strings.TrimSpace(string(r[3:]))
}

// ResultLine returns the last "まで…" line of a record as written, or "" if there
// is none. Parse ignores that line, but it is what tells the winner of a game that
// the board does not decide, such as a loss by timeout or by an illegal move.
func ResultLine(text string) string {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), "\ufeff"))
		if strings.HasPrefix(line, "まで") {
			return line
		}
	}
	return ""
}
