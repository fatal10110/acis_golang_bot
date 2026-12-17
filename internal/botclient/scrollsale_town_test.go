package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestScrollSaleTownZone posts the scroll sale of a bot whose Scroll of
// Escape landed past storeTownRadius of the town's gatekeeper but inside
// its town zone (#1060: Gludin's restart points stand up to about 4600
// from its gatekeepers), and none past the zone.
func TestScrollSaleTownZone(t *testing.T) {
	tests := []struct {
		name string
		at   Point
		post bool
	}{
		{name: "within the radius", at: Point{X: StoreTownRadius}, post: true},
		{name: "past the radius, in the town zone", at: Point{X: StoreTownRadius + 1500}, post: true},
		{name: "past the radius and the town zone", at: Point{X: 6000}},
		{name: "in the town zone, under its height band", at: Point{X: StoreTownRadius + 1500, Z: -2000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{{}, {X: 100000}}, nil, 5, 150)
			r.setRoster(selfID, &RosterEntry{createItem: 3})
			cust := newSaleCustomer(t, r)
			cust.cfg.Travel.gatekeepers = []Gatekeeper{{at: Point{}}, {at: Point{X: 100000}}}
			town := cuboidZone(-5000, 5000, -5000, 5000, -1000, 1000)
			town.TownID = 9
			cust.cfg.Travel.zones.Towns = []datapack.Zone{town}
			cust.towns = nil
			cust.world.Self.move = StopAt(tt.at)
			now := at(time.Second)
			_, held := cust.ruleHandover(now)
			if posted := cust.hand.id != 0; held != tt.post || posted != tt.post {
				t.Fatalf("held %v hand-over %+v, want posted %v", held, cust.hand, tt.post)
			}
		})
	}
}
