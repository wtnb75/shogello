package client

import "shogello/engine"

// kindExtra is how much more than a pawn a piece of each kind is worth, in the
// units that EvalWeights.Kind weighs. A king is never lost by one side only, and
// a stone is what every captured piece turns into.
var kindExtra = [engine.Stone + 1]int{
	engine.Lance: 2, engine.Knight: 2, engine.Silver: 3, engine.Gold: 4,
	engine.PromSilver: 4, engine.PromKnight: 4, engine.PromLance: 4, engine.Tokin: 4,
	engine.Bishop: 6, engine.Rook: 7, engine.Horse: 8, engine.Dragon: 9,
}

// boardTerms is the sum of the terms that look at every piece (Kind, Edge and
// KingEdge), seen by the player to move.
func (w EvalWeights) boardTerms(s *engine.State) int {
	me := s.Turn()
	v := 0
	for q := engine.Square(0); q < engine.NumSq; q++ {
		p := s.At(q)
		if p.Kind == engine.NoPiece {
			continue
		}
		x, y := q.XY()
		edge := 0 // 1 on an edge, 2 in a corner
		if x == 0 || x == engine.Size-1 {
			edge++
		}
		if y == 0 || y == engine.Size-1 {
			edge++
		}
		n := w.Kind*kindExtra[p.Kind] + w.Edge*edge
		if p.Kind == engine.King {
			n += w.KingEdge * edge
		}
		if p.Owner == me {
			v += n
		} else {
			v -= n
		}
	}
	return v
}
