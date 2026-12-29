package botclient

import (
	"testing"
	"time"
)

// TestPostItemSaleAgain: a second post of an item gets the holder's live entry of it, and a new
// one beside a done entry, which is a sale that is over (#1669); a holder with a done and a live
// entry of one item always gets the live one.
func TestPostItemSaleAgain(t *testing.T) {
	const holder, buyer, item = int32(1), int32(2), int32(57)
	now := time.Unix(1000, 0)
	tests := []struct {
		name  string
		state int // of the first post: 0 posted, 1 claimed, 2 ready, 3 done
		same  bool
	}{
		{"posted", 0, true},
		{"claimed", 1, true},
		{"ready", 2, true},
		{"done", 3, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{{}}, nil, 5, 50)
			post := func() int { return r.PostItemSale(holder, item, 0, []int32{buyer}, 10, time.Hour, now) }
			first := post()
			steps := []func() bool{
				func() bool { return r.ClaimHandover(first, buyer, 0, now) },
				func() bool { return r.ReadyHandover(first, buyer, Point{}, now) },
				func() bool { return r.DoneHandover(first, holder, now) },
			}
			for _, step := range steps[:tt.state] {
				if !step() {
					t.Fatal("the board refused a step")
				}
			}
			second := post()
			if (second == first) != tt.same {
				t.Fatalf("second post %d of first %d, same %v", second, first, tt.same)
			}
			// The map of hand-overs has no order: the live one, not the done one, each time.
			for range 20 {
				if got := post(); got != second {
					t.Fatalf("post %d, want the live %d", got, second)
				}
			}
			v, _ := r.Snapshot(0, now)
			if hs := v.Handovers(); !tt.same && (len(hs) != 2 || hs[1].State() != HandoverPosted) {
				t.Fatalf("board %v, want the done entry and the new post", hs)
			}
		})
	}
}
