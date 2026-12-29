package walk

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestSpecRecallSeated holds that a seated bot stands up before it asks
// /unstuck, which the server refuses a seated caster (#1678): the stand, then
// the ask, the stand counting against no try of the breaker.
func TestSpecRecallSeated(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		pos   Point
		leave func(*Walker, time.Time) (botclient.Action, bool)
	}{
		{"cut off ground", Point{X: 3500, Y: 500}, (*Walker).LeaveGround},
		{"in water", Point{X: 5500, Y: 500}, (*Walker).LeaveWater},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newRig(t, n, tc.pos)
			sit := func(wait botwire.WaitType, now time.Time) {
				if err := b.handle([]Event{botclient.ChangeWaitType{ObjectID: selfID, Type: wait, Pos: tc.pos}}, now); err != nil {
					t.Fatal(err)
				}
			}
			for i := range escapeTries {
				now := at(time.Duration(i+1) * 2 * escapeRetry)
				sit(botclient.WaitSitting, now)
				a, ok := tc.leave(b.walk, now)
				if !ok || a.Kind() != ActSitStand {
					t.Fatalf("try %d seated: %v %v, want the stand", i, a.Kind(), ok)
				}
				now = now.Add(time.Second)
				sit(botclient.WaitStanding, now)
				a, ok = tc.leave(b.walk, now)
				if !ok || a.Kind() != ActUserCommand {
					t.Fatalf("try %d standing: %v %v, want /unstuck", i, a.Kind(), ok)
				}
				if sent, err := b.send(a, now); !sent || err != nil {
					t.Fatalf("try %d: send %v, %v", i, sent, err)
				}
			}
		})
	}
}
