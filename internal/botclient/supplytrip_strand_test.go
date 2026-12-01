package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPlanTownFarms checks the supply trip's any-town fallback keeps the
// way to a spot of the bot's level (#915): with Wander shrunk to 5000 and
// no gatekeeper path to the trip's town (eastTown), planTown takes the bot
// to farTown, by a spot of its level (1000 adena), before outTown, 7000
// from any spot (500), and plans no trip when no town in reach farms, or
// none farms at all.
func TestPlanTownFarms(t *testing.T) {
	outTown := Point{X: 16000, Y: 1000}
	tests := []struct {
		name  string
		dests []destination
		level int32
		// wantIndex is the planned destination's index, -1 for no trip.
		wantIndex int
	}{
		{
			name:      "a farther town that farms before a cheaper one",
			dests:     []destination{{index: 0, at: Point{X: 15000, Y: 8000}, price: 1000}, {index: 1, at: Point{X: 15500, Y: 1000}, price: 500}},
			level:     5,
			wantIndex: 0,
		},
		{
			name:      "only a town that does not farm: no trip",
			dests:     []destination{{index: 1, at: Point{X: 15500, Y: 1000}, price: 500}},
			level:     5,
			wantIndex: -1,
		},
		{
			name:      "no town farms: no trip",
			dests:     []destination{{index: 0, at: Point{X: 15000, Y: 8000}, price: 1000}, {index: 1, at: Point{X: 15500, Y: 1000}, price: 500}},
			level:     40,
			wantIndex: -1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newGateTripBrain(t, 5000)
			b.world.Self.Level = tt.level
			b.cfg.Spots = NewSpotRegistry([]datapack.Spot{testSpot("s", 0, 0, 3, 6, 9), testSpot("f", 16000, 8000, 3, 6, 9)}, 1)
			b.persona.Spots.MaxTravel, b.persona.Spots.Wander = 5000, 5000
			m := b.cfg.Travel
			m.gatekeepers[0].dests = tt.dests
			m.gatekeepers = append(m.gatekeepers, gatekeeper{npcID: 30061, at: outTown})
			b.supplyTrip.town = eastTown
			got := b.planTown(at(time.Minute))
			switch {
			case tt.wantIndex < 0 && got:
				t.Fatalf("planTown = true to destination %d, want no trip", b.trip.dest.index)
			case tt.wantIndex >= 0 && (!got || b.trip.dest.index != tt.wantIndex):
				t.Fatalf("planTown = %v to destination %d, want destination %d", got, b.trip.dest.index, tt.wantIndex)
			}
		})
	}
}

// TestStrandCache checks farmsNear and wayBack are memoized at the bot's
// level (#915): a spot gone from the registry changes no answer at the
// same level, a level change asks again.
func TestStrandCache(t *testing.T) {
	b := newGateTripBrain(t, 5000)
	b.persona.Spots.MaxTravel, b.persona.Spots.Wander = 2000, 5000
	if !b.farmsNear(Point{X: 2000}) {
		t.Fatal("farmsNear((2000, 0)) = false, want the spot at the origin in Wander")
	}
	if back, ok := b.wayBack(farTown); ok {
		t.Fatalf("wayBack(farTown) = %d true, want none: no gatekeeper leaves it", back)
	}
	b.cfg.Travel.gatekeepers[2].dests = []destination{{index: 0, at: Point{X: 2500}, price: 700}}
	b.cfg.Spots.spots = nil
	if !b.farmsNear(Point{X: 2000}) {
		t.Fatal("farmsNear((2000, 0)) = false at the same level, want the memoized true")
	}
	if back, ok := b.wayBack(farTown); ok {
		t.Fatalf("wayBack(farTown) = %d true at the same level, want the memoized none", back)
	}
	b.world.Self.Level++
	if b.farmsNear(Point{X: 2000}) {
		t.Fatal("farmsNear((2000, 0)) = true after a level change, want asked again: no spot left")
	}
}
