package nav

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/walk"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// TestWalkChain pins the shared step chain of a player's walk, which the
// planner's step checks and the walker's predictions stand on: whole
// milliseconds of the update speed (at least one), the start speed for the
// first five updates, the step measured from the current cell with the
// landing cell rounded half up, the ground height at most two cell heights
// above, an update of no time moving nothing, and the walk ending where
// CanMove refuses a step.
func TestWalkChain(t *testing.T) {
	e := testPlanner(t).Engine
	open := geotest.CorridorWest
	from := func(p geotest.Point, dx, dy int) location.Location { return at(p, dx, dy, 0) }
	repeat := func(n int, d time.Duration) []time.Duration {
		out := make([]time.Duration, n)
		for i := range out {
			out[i] = d
		}
		return out
	}
	tests := []struct {
		name              string
		from, to          location.Location
		speed, startSpeed float64
		durations         []time.Duration
		stop              location.Location
		updates           int
		reached, blocked  bool
	}{
		{
			name: "diagonal step rounds half up", from: from(open, 0, 0), to: from(open, 100, 100),
			speed: 100, startSpeed: 100, durations: repeat(1, 100*time.Millisecond),
			stop: from(open, 7, 7), updates: 1,
		},
		{
			name: "sub-millisecond time is dropped", from: from(open, 0, 0), to: from(open, 100, 0),
			speed: 1000, startSpeed: 1000, durations: []time.Duration{2*time.Millisecond + 900*time.Microsecond},
			stop: from(open, 2, 0), updates: 1,
		},
		{
			name: "under a millisecond still moves one", from: from(open, 0, 0), to: from(open, 100, 0),
			speed: 3000, startSpeed: 3000, durations: []time.Duration{time.Microsecond},
			stop: from(open, 3, 0), updates: 1,
		},
		{
			name: "no elapsed time moves nothing", from: from(open, 0, 0), to: from(open, 100, 0),
			speed: 3000, startSpeed: 3000, durations: []time.Duration{0},
			stop: from(open, 0, 0), updates: 1,
		},
		{
			name: "start speed for five updates, then run speed", from: from(open, 0, 0), to: from(open, 500, 0),
			speed: 100, startSpeed: 10, durations: repeat(6, time.Second),
			stop: from(open, 150, 0), updates: 6,
		},
		{
			name: "the step reaching the destination lands on it", from: from(open, 0, 0), to: from(open, 50, 0),
			speed: 120, startSpeed: 120, durations: repeat(10, 100*time.Millisecond),
			stop: from(open, 50, 0), updates: 5, reached: true,
		},
		{
			name: "walking into the corridor wall stops blocked", from: from(open, 0, 0), to: from(open, 0, -200),
			speed: 160, startSpeed: 160, durations: repeat(10, 100*time.Millisecond),
			stop: from(open, 0, -16), updates: 2, blocked: true,
		},
		{
			name: "dropping off the ledge lands on the ground", from: from(geotest.LedgeHigh, 0, 0), to: from(geotest.LedgeLow, 0, 0),
			speed: 300, startSpeed: 300, durations: repeat(10, 100*time.Millisecond),
			stop: from(geotest.LedgeLow, 0, 0), updates: 8, reached: true,
		},
		{
			name: "climbing the ledge stops at its foot", from: from(geotest.LedgeLow, 0, 0), to: from(geotest.LedgeHigh, 0, 0),
			speed: 300, startSpeed: 300, durations: repeat(10, 100*time.Millisecond),
			stop: from(geotest.LedgeLow, 150, 0), updates: 6, blocked: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := walk.Steps(e, tt.from, tt.to, tt.speed, tt.startSpeed, tt.durations)
			if err != nil {
				t.Fatal(err)
			}
			// Points holds one entry per update that ran, the blocked one too.
			if got.Stop != tt.stop || len(got.Points) != tt.updates || got.Reached != tt.reached || got.Blocked != tt.blocked {
				t.Errorf("walk.Steps() = %+v, want stop %v, %d updates, reached %v, blocked %v", got, tt.stop, tt.updates, tt.reached, tt.blocked)
			}
		})
	}
}

// BenchmarkCanMoveShort measures one short CanMove, a few cells across
// complex blocks, the unit the planner thresholds are set in.
func BenchmarkCanMoveShort(b *testing.B) {
	e := testPlanner(b).Engine
	ox, oy, oz := geotest.CorridorWest.World()
	tx, ty := ox+64, oy+16
	b.ReportAllocs()
	for b.Loop() {
		if !e.CanMove(ox, oy, oz, tx, ty, oz) {
			b.Fatal("CanMove() = false along the corridor")
		}
	}
}
