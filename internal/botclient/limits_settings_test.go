package botclient

import (
	"errors"
	"testing"
	"time"
)

// TestStoreRegistrySetLimits: lowering the stores a town holds or raising
// the spacing refuses new stores and closes none open (#855).
func TestStoreRegistrySetLimits(t *testing.T) {
	tests := []struct {
		name    string
		perTown int
		spacing int32
		// next is where a new store asks to open.
		next Point
		want bool
	}{
		{"unchanged has room", 3, 150, Point{X: 400}, true},
		{"fewer per town than open", 1, 150, Point{X: 400}, false},
		{"as many as open", 2, 150, Point{X: 400}, false},
		{"wider spacing", 3, 250, Point{X: 400}, false},
		{"wider spacing, far enough", 3, 250, Point{X: 450}, true},
		{"no spacing", 3, 0, Point{X: 100}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{{}}, nil, 3, 150)
			for _, at := range []Point{{X: 0}, {X: 200}} {
				if _, ok := r.claim(at, true); !ok {
					t.Fatalf("store at %v refused", at)
				}
			}
			r.SetLimits(tt.perTown, tt.spacing)
			if n, s := r.Limits(); n != tt.perTown || s != tt.spacing {
				t.Fatalf("limits %d, %d, want %d, %d", n, s, tt.perTown, tt.spacing)
			}
			if got := r.Open(); got != 2 {
				t.Fatalf("%d stores open after the change, want 2: none closed", got)
			}
			if room := r.hasRoom(tt.next, true); room != tt.want {
				t.Fatalf("room at %v = %v, want %v", tt.next, room, tt.want)
			}
		})
	}
}

// TestAdBoardSetLimits: the ad limits change while the bots run, never
// under their floors, and the claims made count under the new ones (#855).
func TestAdBoardSetLimits(t *testing.T) {
	refused := []struct {
		gap     time.Duration
		perHour int
	}{
		{MinAdRegionGap - time.Millisecond, 30},
		{0, 30},
		{time.Minute, 0},
		{time.Minute, -1},
	}
	a := NewAdBoard(DefaultAdRegionGap, DefaultAdProcessPerHour)
	for _, tt := range refused {
		if err := a.SetLimits(tt.gap, tt.perHour); !errors.Is(err, ErrAdLimits) {
			t.Fatalf("SetLimits(%s, %d) = %v, want ErrAdLimits", tt.gap, tt.perHour, err)
		}
	}
	if gap, n := a.Limits(); gap != DefaultAdRegionGap || n != DefaultAdProcessPerHour {
		t.Fatalf("limits %s, %d after refusals, want the board's own", gap, n)
	}
	for region := range 3 {
		if !a.Claim(region, t0) {
			t.Fatalf("claim in region %d refused", region)
		}
	}
	// Two an hour: the three claims made hold every region for the hour.
	if err := a.SetLimits(MinAdRegionGap, 2); err != nil {
		t.Fatal(err)
	}
	if a.Claim(5, at(time.Minute)) {
		t.Fatal("claim past the lowered hour cap accepted")
	}
	if !a.Claim(5, at(time.Hour)) {
		t.Fatal("claim once the hour passed refused")
	}
	// A wider region gap holds a region claimed before the change.
	if err := a.SetLimits(2*time.Hour, 100); err != nil {
		t.Fatal(err)
	}
	if a.Claim(5, at(90*time.Minute)) {
		t.Fatal("claim inside the widened region gap accepted")
	}
	if !a.Claim(6, at(90*time.Minute)) {
		t.Fatal("claim in a free region refused")
	}
}
