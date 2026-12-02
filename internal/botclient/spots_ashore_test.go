package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestSpotFromWater: a bot standing in water claims a spot that fits it and
// swims out to it. The hierarchy keeps out of water and calls that ground
// isolated, so the human mystics of #809 standing in the pond by their
// start point (WaterZone.xml 17_25_water1) picked from no SCC, claimed
// nothing and sent no move for half an hour. Without a swim speed (its
// stats not in yet) no landing is in reach: no claim, no escape out of the
// water (leaveWater), and a look again spotRetry later.
func TestSpotFromWater(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		swim  int32
		claim bool
	}{
		{"swims out", 50, true},
		{"cannot swim", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := DefaultPersona()
			p.IdleChance = 0
			b, _, _ := newNavBrain(t, n, p, Point{X: 5500, Y: 500})
			b.world.Self.Level, b.world.Self.SwimSpeed = 5, tc.swim
			b.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("shore", 3500, 500, 3, 6, 9)}, 1)
			now := at(time.Second)
			a, ok := b.ruleSpot(now)
			if b.spot.held != tc.claim {
				t.Fatalf("spot held %v, want %v", b.spot.held, tc.claim)
			}
			if !tc.claim {
				if ok || !b.spot.retryAt.Equal(now.Add(spotRetry)) {
					t.Fatalf("rule took %v (kind %v), looks again at %v, want no move and spotRetry later", ok, a.kind, b.spot.retryAt)
				}
				return
			}
			if !ok || a.kind != actMove || moveTarget(a.payload).X >= 5500 {
				t.Fatalf("rule took %v, kind %v, want a move west out of the lake", ok, a.kind)
			}
		})
	}
}
