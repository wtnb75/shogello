package engine

// State is a game position plus its history. Not safe for concurrent use.
type State struct {
	board     [NumSq]Piece
	stones    [2]int
	turn      Color
	ply       int
	moveLimit int
	result    Result
	reason    EndReason
	hist      []undoRec
}

// NewGame returns the initial position with the given stones in hand and move limit.
func NewGame(stones, moveLimit int) *State {
	s := &State{moveLimit: moveLimit}
	s.stones = [2]int{stones, stones}

	// Back rank by file index x (same order for both sides).
	back := [Size]Kind{Lance, Knight, Silver, Gold, King, Gold, Silver, Knight, Lance}
	for x := 0; x < Size; x++ {
		s.board[sq(x, 8)] = Piece{back[x], Black}
		s.board[sq(x, 0)] = Piece{back[x], White}
		s.board[sq(x, 6)] = Piece{Pawn, Black}
		s.board[sq(x, 2)] = Piece{Pawn, White}
	}
	s.board[sq(7, 7)] = Piece{Rook, Black}
	s.board[sq(1, 7)] = Piece{Bishop, Black}
	s.board[sq(1, 1)] = Piece{Rook, White}
	s.board[sq(7, 1)] = Piece{Bishop, White}
	return s
}

func sq(x, y int) Square { return Square(y*Size + x) }

// At returns the piece on a square.
func (s *State) At(q Square) Piece { return s.board[q] }

// Stones returns the stones in hand of a player.
func (s *State) Stones(c Color) int { return s.stones[c] }

// Turn returns the player to move.
func (s *State) Turn() Color { return s.turn }

// Ply returns the number of moves played so far.
func (s *State) Ply() int { return s.ply }

// MoveLimit returns the move limit of this game.
func (s *State) MoveLimit() int { return s.moveLimit }

// Result returns the game result (Ongoing until the game ends).
func (s *State) Result() Result { return s.result }

// EndReason returns why the game ended (NotEnded while it is going on).
func (s *State) EndReason() EndReason { return s.reason }
