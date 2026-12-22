package mate_test

import "shogello/engine"

// wins reports whether the last move, played by c, won by the rules before the
// move limit: a king lost or no legal move left.
func wins(s *engine.State, c engine.Color) bool {
	win := engine.BlackWin
	if c == engine.White {
		win = engine.WhiteWin
	}
	return s.Result() == win && s.EndReason() != engine.MoveLimitReached
}

// bruteMate is a plain AND/OR search, independent of the solver: it reports
// whether the player to move can force a win within n plies by threats.
func bruteMate(s *engine.State, n int) bool {
	if len(s.WinningMoves()) > 0 {
		return true
	}
	me := s.Turn()
	for _, m := range s.Legal() {
		if err := s.Apply(m); err != nil {
			panic(err)
		}
		ok := wins(s, me) ||
			n >= 3 && s.KingThreatened(me.Opp()) && bruteAllReplies(s, n-1)
		s.Undo()
		if ok {
			return true
		}
	}
	return false
}

// bruteAllReplies reports whether every reply of the player to move still loses
// within n plies.
func bruteAllReplies(s *engine.State, n int) bool {
	if len(s.WinningMoves()) > 0 {
		return false
	}
	for _, m := range s.Legal() {
		if err := s.Apply(m); err != nil {
			panic(err)
		}
		ok := s.Result() == engine.Ongoing && bruteMate(s, n-1)
		s.Undo()
		if !ok {
			return false
		}
	}
	return true
}
