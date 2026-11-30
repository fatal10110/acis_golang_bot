package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPartyTripFallback: a leader of bot members with no spot of the band
// in reach and no trip to one with room for its party under the cap
// travels to one at its cap that takes its party within the limit, and
// claims it past the cap on landing, else to one at its limit and farms
// beside it (#860, docs/parties/spots.md, "Gatekeeper trip"). A spot with
// room under the cap comes first however dearer its path; a band spot in
// reach, or held, keeps the leader; a solo bot takes no such trip.
func TestPartyTripFallback(t *testing.T) {
	// far: cap 3, limit 9, past the wall by testTravelMap's destination 2.
	low, far := testSpot("low", 1000, 0, 1, 5, 9), testSpot("far", travelFar, 0, 18, 21, 9)
	near, east := testSpot("near", 0, 3000, 18, 21, 9), testSpot("east", 16000, 8000, 18, 21, 9)
	trio := []PartyMember{mate(abelID, 20), mate(bethID, 20)}
	// land ends the trip at testTravelMap's destination 2 and has the spot
	// rule pick there a spotRetry later.
	land := func(b *Brain) {
		b.trip.v, b.trip.endedAt = npcVisit{}, at(time.Second)
		b.world.Self.move = stopAt(Point{X: travelDest})
		b.ruleSpot(at(time.Second + spotRetry))
	}
	tests := []struct {
		name  string
		ms    []PartyMember
		spots []datapack.Spot
		setup func(b *Brain)
		// wantGK and wantIndex are the trip's gatekeeper npc id and
		// destination, 0 for no trip.
		wantGK    int32
		wantIndex int
		check     func(t *testing.T, b *Brain)
	}{
		{
			name: "at its cap, its party within the limit: a trip, past the cap on landing", ms: trio, spots: []datapack.Spot{low, far},
			setup:  func(b *Brain) { b.cfg.Spots.held[1] = 3 },
			wantGK: travelGK, wantIndex: 2,
			check: func(t *testing.T, b *Brain) {
				land(b)
				if !b.spot.held || b.spot.idx != 1 {
					t.Fatalf("spot %+v: want far held", b.spot)
				}
				wantCounts(t, b, "landed", 1, 6, 0)
			},
		},
		{
			name: "at its limit: a trip, beside on landing", ms: trio, spots: []datapack.Spot{low, far},
			setup:  func(b *Brain) { b.cfg.Spots.held[1] = 9 },
			wantGK: travelGK, wantIndex: 2,
			check: func(t *testing.T, b *Brain) {
				land(b)
				if !b.spot.beside || b.spot.idx != 1 {
					t.Fatalf("spot %+v: want beside far", b.spot)
				}
				wantCounts(t, b, "landed", 1, 9, 3)
			},
		},
		{
			name: "overflow off, at its cap: a trip, beside on landing", ms: trio, spots: []datapack.Spot{low, far},
			setup:  func(b *Brain) { b.persona.Spots.Overflow, b.cfg.Spots.held[1] = false, 3 },
			wantGK: travelGK, wantIndex: 2,
			check: func(t *testing.T, b *Brain) {
				land(b)
				wantCounts(t, b, "landed", 1, 3, 3)
			},
		},
		{
			name: "beside off, at its limit: none", ms: trio, spots: []datapack.Spot{low, far},
			setup: func(b *Brain) { b.persona.Spots.Beside, b.cfg.Spots.held[1] = false, 9 },
		},
		{
			name: "overflow and beside off, at its cap: none", ms: trio, spots: []datapack.Spot{low, far},
			setup: func(b *Brain) {
				b.persona.Spots.Overflow, b.persona.Spots.Beside, b.cfg.Spots.held[1] = false, false, 3
			},
		},
		{
			name: "solo, at its cap: none", spots: []datapack.Spot{low, far},
			setup: func(b *Brain) { b.cfg.Spots.held[1] = 3 },
		},
		{
			name: "no adena: none", ms: trio, spots: []datapack.Spot{low, far},
			setup: func(b *Brain) { b.world.Inventory.Items, b.cfg.Spots.held[1] = nil, 3 },
		},
		{
			// Walks of at most 5000: far is reached by 30006's destination
			// alone (walks of 2000 and 300 and 1000 adena, 1230), east by
			// 30059's (walks of 500 and 0 and 3000 adena, 3050).
			name: "room under the cap first, however dearer", ms: trio, spots: []datapack.Spot{low, far, east},
			setup: func(b *Brain) {
				b.persona.Spots.MaxTravel = 5000
				b.cfg.Spots.held[1] = 3
				b.cfg.Travel.gatekeepers = append(b.cfg.Travel.gatekeepers, gatekeeper{
					npcID: 30059, at: Point{X: 500}, dests: []destination{{index: 5, at: Point{X: 16000, Y: 8000}, price: 3000}},
				})
			},
			wantGK: 30059, wantIndex: 5,
		},
		{
			name: "a band spot in reach at its cap: past the cap there, no trip", ms: trio, spots: []datapack.Spot{low, far, near},
			setup: func(b *Brain) { b.cfg.Spots.held[1], b.cfg.Spots.held[2] = 3, 3 },
			check: func(t *testing.T, b *Brain) {
				if !b.spot.held || b.spot.idx != 2 {
					t.Fatalf("spot %+v: want near held", b.spot)
				}
				wantCounts(t, b, "claimed", 2, 6, 0)
			},
		},
		{
			name: "holding a band spot past its cap, none other in reach: kept, no trip", ms: trio, spots: []datapack.Spot{low, far, near},
			setup: func(b *Brain) {
				spotAt(b, 2, false, 3)
				b.cfg.Spots.held[1], b.cfg.Spots.held[2] = 3, 4
			},
			check: func(t *testing.T, b *Brain) {
				if !b.spot.held || b.spot.idx != 2 {
					t.Fatalf("spot %+v: want near kept", b.spot)
				}
				wantCounts(t, b, "kept", 2, 4, 0)
			},
		},
		{
			name: "holding a spot off the band: a trip, its spot given back", ms: trio, spots: []datapack.Spot{low, far},
			setup: func(b *Brain) {
				spotAt(b, 0, false, 3)
				b.cfg.Spots.held[1] = 3
			},
			wantGK: travelGK, wantIndex: 2,
			check: func(t *testing.T, b *Brain) {
				if b.spot.farming() {
					t.Fatalf("spot %+v: want none", b.spot)
				}
				wantCounts(t, b, "given back", 0, 0, 0)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newLeadSpotBrain(t, 20, tt.ms, tt.spots...)
			b.persona.Newbie.MaxLevel = 0
			b.cfg.Travel = testTravelMap()
			b.world.Inventory.Items = map[int32]Item{1: {ObjectID: 1, TemplateID: adenaID, Count: 5000}}
			b.world.Objects = map[int32]*Object{}
			tt.setup(b)
			b.ruleSpot(at(time.Second))
			tr := &b.trip
			switch {
			case tt.wantGK == 0 && tr.v.active():
				t.Fatalf("trip by %d to %d: want none", b.cfg.Travel.gate(tr.gk).npcID, tr.dest.index)
			case tt.wantGK != 0 && !tr.v.active():
				t.Fatalf("no trip, spot %+v: want one by %d to %d", b.spot, tt.wantGK, tt.wantIndex)
			case tt.wantGK != 0 && (b.cfg.Travel.gate(tr.gk).npcID != tt.wantGK || tr.dest.index != tt.wantIndex):
				t.Fatalf("trip by %d to %d: want %d to %d", b.cfg.Travel.gate(tr.gk).npcID, tr.dest.index, tt.wantGK, tt.wantIndex)
			}
			if tt.check != nil {
				tt.check(t, b)
			}
		})
	}
}
