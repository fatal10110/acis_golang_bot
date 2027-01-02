package trip

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestTripSpotTrip holds the trip a demand claim takes (#1769): the gatekeeper toward the claimed
// spot where the path by a landing costs less than the walk, one teleport, under PlanQuery's guards.
// The bot walks 100 units a second, a second worth 10 adena.
func TestTripSpotTrip(t *testing.T) {
	keeper := func(price int32, at Point) gate {
		return gate{npc: 30006, at: Point{X: 500}, dests: []dest{{index: 0, at: at, price: price}}}
	}
	landing := Point{X: 7000, Y: 6000}
	tests := []struct {
		name  string
		gates []gate
		setup func(r *rig)
		trip  bool
	}{
		{name: "the landing by the claimed spot", gates: []gate{keeper(100, landing)}, trip: true},
		{name: "the fare past what the walk costs", gates: []gate{keeper(3000, landing)}},
		{name: "no landing within reach of the spot", gates: []gate{keeper(100, Point{X: 2000, Y: 1000})}, setup: func(r *rig) {
			r.p.Spots.MaxTravel = 3000
		}},
		{name: "within the gap of the last trip", gates: []gate{keeper(100, landing)}, setup: func(r *rig) {
			r.take().End(at(time.Second-time.Minute), 0)
		}},
		{name: "a path of two teleports", gates: []gate{
			keeper(100, Point{X: 1000, Y: 7000}),
			{npc: 30080, at: Point{X: 1200, Y: 7000}, dests: []dest{{index: 0, at: landing, price: 100}}},
		}, setup: func(r *rig) { r.p.Spots.MaxTravel = 3000 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// "other" lies by every landing: only the claimed spot is the trip's goal.
			r := newPlanRig(t, 5000, tt.gates,
				farmSpotAt("claimed", 7200, 6000, 3, 10, 9), farmSpotAt("other", 7000, 6200, 3, 10, 9), farmSpotAt("near", 2000, 1200, 3, 10, 9))
			if tt.setup != nil {
				tt.setup(r)
			}
			tr := r.take()
			got := tr.SpotTrip(r.here(), at(time.Second), 0)
			if got != tt.trip || tr.Active() != tt.trip {
				t.Fatalf("SpotTrip = %v, active %v, want %v", got, tr.Active(), tt.trip)
			}
			if !got {
				return
			}
			if goal := tr.Goal(); goal.X != 7200 || goal.Y != 6000 {
				t.Errorf("the trip goes to %v, want the claimed spot", goal)
			}
			if npc, index := r.planned(); npc != 30006 || index != 0 || tr.Dest().Price() != 100 {
				t.Errorf("planned gatekeeper %d destination %d for %d, want 30006, 0, 100", npc, index, tr.Dest().Price())
			}
		})
	}
	t.Run("a spot the registry has none of", func(t *testing.T) {
		r := newPlanRig(t, 5000, []gate{keeper(100, landing)}, farmSpotAt("claimed", 7200, 6000, 3, 10, 9))
		r.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
		if tr := r.take(); tr.SpotTrip(r.here(), at(time.Second), 0) {
			t.Error("a trip to no spot")
		}
	})
}
