// Package proto defines the WebSocket messages between a Shogello server and its
// clients. Every message is one JSON object with a "type" field.
package proto

import (
	"encoding/json"
	"errors"
	"fmt"

	"shogello/engine"
)

// Version is the protocol version a client announces in Hello.
const Version = 1

// Colors, results and end reasons used in the messages.
const (
	ColorBlack = "black"
	ColorWhite = "white"

	ResultBlack = "black"
	ResultWhite = "white"
	ResultDraw  = "draw"

	ReasonKingCaptured = "king_captured"
	ReasonMoveLimit    = "move_limit"
	ReasonNoMoves      = "no_moves"
	ReasonIllegalMove  = "illegal_move"
	ReasonTimeout      = "timeout"
	ReasonDisconnect   = "disconnect"
)

// Error codes of ErrorMsg.
const (
	CodeBadMessage  = "bad_message"
	CodeNotReady    = "not_ready"
	CodeBusy        = "busy"
	CodeNotYourTurn = "not_your_turn"
	CodeUnknownGame = "unknown_game"
	// The server closes the connection after sending one of these.
	CodeHelloTimeout = "hello_timeout"
	CodeIdleTimeout  = "idle_timeout"
)

// Hello is the first message of a client (C→S).
type Hello struct {
	Name     string `json:"name"`
	Protocol int    `json:"protocol"`
}

// Welcome answers Hello (S→C).
type Welcome struct {
	Session string `json:"session"`
}

// Queue asks to join the matching queue (C→S).
type Queue struct{}

// Matched announces a game (S→C).
type Matched struct {
	Game          string `json:"game"`
	Color         string `json:"color"`
	Opponent      string `json:"opponent"`
	Stones        int    `json:"stones"`
	MoveLimit     int    `json:"move_limit"`
	MoveTimeoutMs int    `json:"move_timeout_ms"`
}

// Turn asks the player to move (S→C). Moves is the whole move list so far, in
// kifu notation without move numbers; Legal lists the legal moves.
type Turn struct {
	Game  string   `json:"game"`
	Moves []string `json:"moves"`
	Legal []string `json:"legal"`
}

// MoveMsg is a player's move (C→S).
type MoveMsg struct {
	Game string `json:"game"`
	Move string `json:"move"`
}

// End announces the end of a game (S→C). Moves is the final move list in the
// same notation as Turn.Moves, without a move that lost the game by being illegal.
// It is omitted when no move was played.
type End struct {
	Game     string   `json:"game"`
	Result   string   `json:"result"`
	Reason   string   `json:"reason"`
	KifuPath string   `json:"kifu_path"`
	Moves    []string `json:"moves,omitempty"`
}

// ErrorMsg reports a problem with a client message (S→C).
type ErrorMsg struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

const (
	typeHello   = "hello"
	typeWelcome = "welcome"
	typeQueue   = "queue"
	typeMatched = "matched"
	typeTurn    = "turn"
	typeMove    = "move"
	typeEnd     = "end"
	typeError   = "error"
)

// Encode returns the JSON of a message, with its "type" field.
func Encode(msg any) ([]byte, error) {
	var typ string
	switch msg.(type) {
	case Hello:
		typ = typeHello
	case Welcome:
		typ = typeWelcome
	case Queue:
		typ = typeQueue
	case Matched:
		typ = typeMatched
	case Turn:
		typ = typeTurn
	case MoveMsg:
		typ = typeMove
	case End:
		typ = typeEnd
	case ErrorMsg:
		typ = typeError
	default:
		return nil, fmt.Errorf("proto: cannot encode %T", msg)
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	head := `{"type":"` + typ + `"`
	if string(body) == "{}" {
		return []byte(head + "}"), nil
	}
	return append([]byte(head+","), body[1:]...), nil
}

func decodeAs[T any](data []byte) (any, error) {
	var m T
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// Decode parses one message and returns it as one of the message structs (by value).
func Decode(data []byte) (any, error) {
	var env struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("proto: %w", err)
	}
	var (
		msg any
		err error
	)
	switch env.Type {
	case typeHello:
		msg, err = decodeAs[Hello](data)
		if h, ok := msg.(Hello); err == nil && ok {
			switch {
			case h.Protocol != Version:
				err = fmt.Errorf("unsupported protocol %d (want %d)", h.Protocol, Version)
			case h.Name == "":
				err = errors.New("hello needs a name")
			}
		}
	case typeWelcome:
		msg, err = decodeAs[Welcome](data)
	case typeQueue:
		msg, err = decodeAs[Queue](data)
	case typeMatched:
		msg, err = decodeAs[Matched](data)
	case typeTurn:
		msg, err = decodeAs[Turn](data)
	case typeMove:
		msg, err = decodeAs[MoveMsg](data)
	case typeEnd:
		msg, err = decodeAs[End](data)
	case typeError:
		msg, err = decodeAs[ErrorMsg](data)
	case "":
		return nil, errors.New("proto: message has no type")
	default:
		return nil, fmt.Errorf("proto: unknown message type %q", env.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("proto: %s: %w", env.Type, err)
	}
	return msg, nil
}

// ReasonName returns the wire name of a normal end reason.
func ReasonName(r engine.EndReason) string {
	switch r {
	case engine.KingLost:
		return ReasonKingCaptured
	case engine.MoveLimitReached:
		return ReasonMoveLimit
	}
	return ReasonNoMoves
}

// ResultName returns the wire name of a game result.
func ResultName(r engine.Result) string {
	switch r {
	case engine.BlackWin:
		return ResultBlack
	case engine.WhiteWin:
		return ResultWhite
	}
	return ResultDraw
}
