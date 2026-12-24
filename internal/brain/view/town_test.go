package view

import (
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// townMap is a travel map with a gatekeeper at x 2000 and another at x 95500, and zones as the
// town zones.
func townMap(zones ...datapack.Zone) *botclient.TravelMap {
	const gatekeeper = int32(30006)
	return botclient.NewTravelMap(&datapack.Datapack{
		NPCs: map[int32]datapack.NPC{gatekeeper: {ID: gatekeeper, Type: "Gatekeeper"}},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{
			{NPCID: gatekeeper, Positions: []datapack.Position{{X: 2000}}},
			{NPCID: gatekeeper, Positions: []datapack.Position{{X: 95500}}},
		}}}},
		Teleports: travel.TeleportTable{int(gatekeeper): {{Kind: travel.KindStandard, PriceID: 57, PriceCount: 10, Location: location.Location{X: 5000}}}},
		Zones:     datapack.Zones{Towns: zones},
	}, botclient.DefaultSupplyConfig())
}

// TestTownOf holds the test of being in town: the town zone of a town of the map holding the
// point, then the circle of botclient.StoreTownRadius around the nearest town. The cases are
// those of the town tests the features had of their own (townhops, enchant, supplytrip, shop).
func TestTownOf(t *testing.T) {
	const home, other = 2000, 95500
	// The zone covers the home town's gatekeeper and reaches 6000 east of it, past the circle
	// (#974); a town zone with no gatekeeper in it holds no town.
	zone := cuboidZone(0, 8000, -500, 500, -1000, 1000)
	empty := cuboidZone(-30000, -10000, -500, 500, -1000, 1000)
	r := int32(botclient.StoreTownRadius)
	tests := []struct {
		name  string
		zones []datapack.Zone
		at    botclient.Point
		want  int32
		ok    bool
	}{
		{name: "at the gatekeeper", at: botclient.Point{X: home}, want: home, ok: true},
		{name: "inside the circle", at: botclient.Point{X: home + r}, want: home, ok: true},
		{name: "past the circle", at: botclient.Point{X: home + r + 1}},
		{name: "past the circle in the zone", zones: []datapack.Zone{zone}, at: botclient.Point{X: 7500}, want: home, ok: true},
		{name: "past the circle outside the zone", zones: []datapack.Zone{zone}, at: botclient.Point{X: 7500, Y: 5000}},
		{name: "in a zone that holds no town", zones: []datapack.Zone{zone, empty}, at: botclient.Point{X: -20000}},
		{name: "in a zone that holds no town, in the circle", zones: []datapack.Zone{cuboidZone(4500, 7000, -5000, 5000, -1000, 1000)}, at: botclient.Point{X: home + r}, want: home, ok: true},
		{name: "by another town", at: botclient.Point{X: other - 100}, want: other, ok: true},
		// A zone over both towns answers the one nearest the point, as a circle does.
		{name: "the nearest town of a zone", zones: []datapack.Zone{cuboidZone(0, 100000, -500, 500, -1000, 1000)}, at: botclient.Point{X: 60000}, want: other, ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := townMap(tt.zones...)
			got, ok := TownOf(m, m.Towns(), tt.at)
			if ok != tt.ok || ok && got.X != tt.want {
				t.Fatalf("TownOf at %+v = %v %v, want x %d %v", tt.at, got, ok, tt.want, tt.ok)
			}
		})
	}
	if _, ok := TownOf(nil, nil, botclient.Point{X: home}); ok {
		t.Error("TownOf with no travel map")
	}
	if _, ok := TownOf(townMap(), nil, botclient.Point{X: home}); ok {
		t.Error("TownOf with no town")
	}
}
