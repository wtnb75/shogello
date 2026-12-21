package engine

import (
	"errors"
	"fmt"
	"strings"
)

// Move notation is the body of a kifu line (docs/kifu.md): "７六歩(77)",
// "２二角成(88)", "５五石打". Files are 9-x (full-width digits) and ranks y+1
// (kanji); the origin square is two ASCII digits, file then rank.

const (
	fullDigits  = "１２３４５６７８９"
	kanjiDigits = "一二三四五六七八九"
	dropSuffix  = "石打"
)

var kindNames = map[Kind]string{
	King: "玉", Rook: "飛", Bishop: "角", Gold: "金", Silver: "銀", Knight: "桂",
	Lance: "香", Pawn: "歩", Dragon: "龍", Horse: "馬",
	PromSilver: "成銀", PromKnight: "成桂", PromLance: "成香", Tokin: "と",
}

// namePrefixes lists piece names longest first, so that "成銀" wins over "成".
var namePrefixes = []struct {
	name string
	kind Kind
}{
	{"成銀", PromSilver}, {"成桂", PromKnight}, {"成香", PromLance},
	{"玉", King}, {"飛", Rook}, {"角", Bishop}, {"金", Gold}, {"銀", Silver},
	{"桂", Knight}, {"香", Lance}, {"歩", Pawn}, {"龍", Dragon}, {"馬", Horse}, {"と", Tokin},
}

// runeIndex returns the index of r in the rune sequence s, or -1.
func runeIndex(s string, r rune) int {
	for i, c := range []rune(s) {
		if c == r {
			return i
		}
	}
	return -1
}

func destText(to Square) string {
	x, y := to.XY()
	return string([]rune(fullDigits)[8-x]) + string([]rune(kanjiDigits)[y])
}

// FormatMove returns the notation of m played in the current position.
func (s *State) FormatMove(m Move) (string, error) {
	if m.To < 0 || m.To >= NumSq {
		return "", fmt.Errorf("bad destination %d", m.To)
	}
	if m.IsDrop() {
		return destText(m.To) + dropSuffix, nil
	}
	if m.From < 0 || m.From >= NumSq {
		return "", fmt.Errorf("bad origin %d", m.From)
	}
	p := s.board[m.From]
	name, ok := kindNames[p.Kind]
	if !ok {
		return "", fmt.Errorf("no movable piece on square %d", m.From)
	}
	fx, fy := m.From.XY()
	promote := ""
	if m.Promote {
		promote = "成"
	}
	return fmt.Sprintf("%s%s%s(%d%d)", destText(m.To), name, promote, 9-fx, fy+1), nil
}

// ParseMove parses the canonical notation of a move for the player to move.
// It checks that the piece name matches the piece on the origin square and that
// the piece belongs to the mover; legality is checked by Apply.
func (s *State) ParseMove(text string) (Move, error) {
	r := []rune(text)
	if len(r) < 3 {
		return Move{}, errors.New("move too short")
	}
	file := runeIndex(fullDigits, r[0])
	rank := runeIndex(kanjiDigits, r[1])
	if file < 0 || rank < 0 {
		return Move{}, fmt.Errorf("bad destination %q", string(r[:2]))
	}
	to := sq(8-file, rank)
	rest := string(r[2:])

	if rest == dropSuffix {
		return Move{From: NoSquare, To: to}, nil
	}

	var kind Kind
	found := false
	for _, np := range namePrefixes {
		if strings.HasPrefix(rest, np.name) {
			kind, rest, found = np.kind, rest[len(np.name):], true
			break
		}
	}
	if !found {
		return Move{}, fmt.Errorf("unknown piece in %q", text)
	}
	promote := false
	if strings.HasPrefix(rest, "成") {
		promote, rest = true, rest[len("成"):]
	}
	if len(rest) != 4 || rest[0] != '(' || rest[3] != ')' ||
		rest[1] < '1' || rest[1] > '9' || rest[2] < '1' || rest[2] > '9' {
		return Move{}, fmt.Errorf("bad origin square in %q", text)
	}
	from := sq(9-int(rest[1]-'0'), int(rest[2]-'1'))

	p := s.board[from]
	switch {
	case p.Kind == NoPiece || p.Kind == Stone:
		return Move{}, fmt.Errorf("no piece on the origin square of %q", text)
	case p.Kind != kind:
		return Move{}, fmt.Errorf("piece name does not match the piece on the origin square in %q", text)
	case p.Owner != s.turn:
		return Move{}, fmt.Errorf("the piece on the origin square of %q is not the mover's", text)
	}
	return Move{From: from, To: to, Promote: promote}, nil
}
