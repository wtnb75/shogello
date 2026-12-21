// Package engine implements the Shogello rules (shogi with Othello-style flipping).
package engine

// Color is a player. Black moves first and starts at the bottom (y=8 side).
type Color uint8

const (
	Black Color = iota
	White
)

// Opp returns the other player.
func (c Color) Opp() Color { return c ^ 1 }

func (c Color) String() string {
	if c == Black {
		return "black"
	}
	return "white"
}

// Kind is a piece type. The zero value is NoPiece (an empty square).
type Kind uint8

const (
	NoPiece Kind = iota
	King
	Rook
	Bishop
	Gold
	Silver
	Knight
	Lance
	Pawn
	Dragon     // promoted rook
	Horse      // promoted bishop
	PromSilver // narigin
	PromKnight // narikei
	PromLance  // narikyo
	Tokin      // promoted pawn
	Stone
)

// Piece is a piece on the board. The zero value is an empty square.
type Piece struct {
	Kind  Kind
	Owner Color
}

// Square is y*9+x with x=0,y=0 at the top left. NoSquare is the From of a stone drop.
type Square int8

const (
	NoSquare Square = -1
	Size            = 9
	NumSq           = Size * Size
)

// XY splits a square into its file index x and rank index y.
func (s Square) XY() (x, y int) { return int(s) % Size, int(s) / Size }

// Move is one move: a piece move (with optional promotion) or a stone drop (From == NoSquare).
type Move struct {
	From, To Square
	Promote  bool
}

// IsDrop reports whether the move places a stone from hand.
func (m Move) IsDrop() bool { return m.From == NoSquare }

// Result is the outcome of a game.
type Result uint8

const (
	Ongoing Result = iota
	BlackWin
	WhiteWin
	Draw
)

func (r Result) String() string {
	switch r {
	case BlackWin:
		return "black"
	case WhiteWin:
		return "white"
	case Draw:
		return "draw"
	}
	return "ongoing"
}

const (
	DefaultStones    = 10
	DefaultMoveLimit = 100
)

// EndReason is why a game ended.
type EndReason uint8

const (
	NotEnded         EndReason = iota
	KingLost                   // a king was captured or flipped
	MoveLimitReached           // the move limit was reached
	NoMoves                    // the next player has no legal move
)
