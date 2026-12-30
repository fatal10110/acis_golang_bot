package botclient

import (
	"testing"
	"time"
)

// TestPostItemSaleUnitsAgain: a second post of an unclaimed entry sets its count too.
func TestPostItemSaleUnitsAgain(t *testing.T) {
	const holder, buyer, item = int32(31), int32(2), int32(57)
	r := NewStoreRegistry([]Point{{}}, nil, 5, 150)
	now := time.Unix(1000, 0)
	id := r.PostItemSaleUnits(holder, item, 0, []int32{buyer}, 10, 24, time.Hour, now)
	if again := r.PostItemSaleUnits(holder, item, 0, []int32{buyer}, 10, 6, time.Hour, now); again != id {
		t.Fatalf("second post %d, want entry %d", again, id)
	}
	if got, ok := r.ClaimHandoverUnits(id, buyer, 0, 24, now); !ok || got != 6 {
		t.Fatalf("claim of %d (%v), want the 6 posted again", got, ok)
	}
}
