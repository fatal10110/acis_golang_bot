package botclient

import (
	"testing"
	"time"
)

// TestReleaseHandover: its customer or its claimer takes a hand-over off the board before it is
// done, which moves the version; a stranger, and a done one, leave it (#1658).
func TestReleaseHandover(t *testing.T) {
	const holder, buyer, stranger = int32(1), int32(2), int32(3)
	now := time.Unix(1000, 0)
	tests := []struct {
		name  string
		state int // 0 posted, 1 claimed, 2 ready, 3 done
		by    int32
		want  bool
	}{
		{"posted, by its customer", 0, holder, true},
		{"posted, by a named claimer that has not claimed", 0, buyer, false},
		{"claimed, by its customer", 1, holder, true},
		{"claimed, by its crafter", 1, buyer, true},
		{"ready, by its customer", 2, holder, true},
		{"ready, by a stranger", 2, stranger, false},
		{"ready, by nobody", 2, 0, false},
		{"done, by its customer", 3, holder, false},
		{"done, by its crafter", 3, buyer, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{{}}, nil, 5, 50)
			id := r.PostItemSale(holder, 57, 0, []int32{buyer}, 10, time.Hour, now)
			steps := []func() bool{
				func() bool { return r.ClaimHandover(id, buyer, 0, now) },
				func() bool { return r.ReadyHandover(id, buyer, Point{}, now) },
				func() bool { return r.DoneHandover(id, buyer, now) },
			}
			for _, step := range steps[:tt.state] {
				if !step() {
					t.Fatal("the board refused a step")
				}
			}
			before := r.boardVersion(now)
			if got := r.ReleaseHandover(id, tt.by); got != tt.want {
				t.Fatalf("released %v, want %v", got, tt.want)
			}
			v, _ := r.Snapshot(0, now)
			if gone := len(v.Handovers()) == 0; gone != tt.want || (r.boardVersion(now) != before) != tt.want {
				t.Fatalf("gone %v, version %d after %d", gone, r.boardVersion(now), before)
			}
			if tt.want && (r.ClaimHandover(id, buyer, 0, now) || r.ReadyHandover(id, buyer, Point{}, now)) {
				t.Error("a released hand-over takes a claim")
			}
		})
	}
}
