package engine

import (
	"math/rand"
	"testing"
)

// Positions have the same hash exactly when they have the same key.
func TestHashFollowsKey(t *testing.T) {
	byKey, byHash := map[string]uint64{}, map[uint64]string{}
	for seed := range int64(200) {
		rng := rand.New(rand.NewSource(seed))
		s := NewGame(DefaultStones, DefaultMoveLimit)
		for s.Result() == Ongoing {
			key, hash := s.Key(), s.Hash()
			if h, ok := byKey[key]; ok && h != hash {
				t.Fatalf("%q: hashes %x and %x", key, h, hash)
			}
			if k, ok := byHash[hash]; ok && k != key {
				t.Fatalf("hash %x: %q and %q", hash, k, key)
			}
			byKey[key], byHash[hash] = hash, key
			moves := s.Legal()
			m := moves[rng.Intn(len(moves))]
			mustApply(t, s, m)
			s.Undo()
			if got := s.Hash(); got != hash {
				t.Fatalf("%q: hash %x after Undo, want %x", key, got, hash)
			}
			mustApply(t, s, m)
		}
	}
}

// The numbers for the stones in hand are not those of pieces on squares: these
// two positions would have the same hash if they were.
func TestHashStonesDoNotCancelPieces(t *testing.T) {
	var hashes []uint64
	for _, position := range []string{"g3k4/9/9/9/9/9/9/9/4K4 b 4 0 0 100", "s3k4/9/9/9/9/9/9/9/4K4 b 5 0 0 100"} {
		s, err := ParsePosition(position)
		if err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, s.Hash())
	}
	if hashes[0] == hashes[1] {
		t.Errorf("both positions have the hash %x", hashes[0])
	}
}

// The side to move and each stone in hand count, however many there are.
func TestHashWithManyStones(t *testing.T) {
	seen := map[uint64]bool{}
	for _, stones := range [][2]int{{999, 999}, {1000, 999}, {999, 1000}, {1000, 1000}, {0, 0}} {
		for _, turn := range []Color{Black, White} {
			s := NewGame(1000, 100)
			s.stones, s.turn = stones, turn
			seen[s.Hash()] = true
		}
	}
	if len(seen) != 10 {
		t.Errorf("%d different hashes, want 10", len(seen))
	}
}
