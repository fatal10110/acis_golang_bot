package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// newArenaWayBackBrain is newTripBrain's level 5 PvP bot farming its spot
// (levels 3-6, the origin) carrying adena, standing at (3000, 0), 1000
// from the town gatekeeper, with MaxTravel 4000 and Wander 5000 and arenas as its
// arenas. The gatekeeper takes it to the town across the wall at
// travelDest, by deepGated, for 1000; that town has no spot of its level
// near it, and its gatekeeper takes it back for 700.
func newArenaWayBackBrain(t *testing.T, adena int32, arenas ...datapack.Zone) *Brain {
	t.Helper()
	b := newTripBrain(t, Item{ObjectID: 1, TemplateID: adenaID, Count: adena})
	b.persona.PvP.Arenas = true
	b.persona.Spots.MaxTravel, b.persona.Spots.Wander = 4000, 5000
	b.world.Self.move = stopAt(Point{X: 3000})
	b.cfg.Travel.gatekeepers = []gatekeeper{
		{npcID: townGK, at: Point{X: 2000}, dests: []destination{{index: 2, at: Point{X: travelDest}, price: 1000}}},
		{npcID: 30059, at: Point{X: travelDest}, dests: []destination{{index: 0, at: Point{X: 2050}, price: 700}}},
	}
	b.cfg.Travel.zones.Arenas = arenas
	return b
}

// TestArenaWayBack checks the arena trip keeps the way back (#947): an
// arena out of walking reach is gone to only while the adena pays the
// fare to its town and the way back from there to a spot of the bot's
// level (1000 and 700); one short, the trip is skipped until the next is
// due and the bot keeps its spot. An arena in walking reach needs no fare.
func TestArenaWayBack(t *testing.T) {
	tests := []struct {
		name   string
		adena  int32
		arenas []datapack.Zone
		trip   bool
		gate   bool
	}{
		{name: "fare and way back", adena: 1700, arenas: []datapack.Zone{deepGated}, trip: true, gate: true},
		{name: "one short of the way back", adena: 1699, arenas: []datapack.Zone{deepGated}},
		{name: "fare only", adena: 1000, arenas: []datapack.Zone{deepGated}},
		{name: "in walking reach, broke", arenas: []datapack.Zone{nearArena}, trip: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newArenaWayBackBrain(t, tt.adena, tt.arenas...)
			b.decide(at(time.Second))
			due := b.pvp.arena.due
			rule, _ := b.decide(due)
			if got := rule == "arena"; got != tt.trip {
				t.Fatalf("rule %q when due, want the arena trip %v", rule, tt.trip)
			}
			if a := &b.pvp.arena; a.gate != tt.gate || b.trip.v.active() != tt.gate {
				t.Fatalf("gatekeeper trip %v (travel errand %v), want %v", a.gate, b.trip.v.active(), tt.gate)
			}
			if !tt.trip && (b.pvp.arena.active() || !b.pvp.arena.due.After(due) || !b.spot.held) {
				t.Fatalf("arena %+v spot held %v: want the trip skipped, the next due, the spot kept", b.pvp.arena, b.spot.held)
			}
		})
	}
}

// TestArenaWayBackHome checks the bot the arena trip took with its way back
// reserved goes back to a spot of its level once the trip ends (#947): at
// the arena's town with the 700 left past the fare, its spot pick plans
// the gatekeeper back; with one less it would be stranded there.
func TestArenaWayBackHome(t *testing.T) {
	for _, tt := range []struct {
		adena int32
		trip  bool
	}{{700, true}, {699, false}} {
		b := newArenaWayBackBrain(t, tt.adena, deepGated)
		b.leaveSpot()
		b.world.Self.move = stopAt(Point{X: travelDest})
		if got := b.strandsAt(Point{X: travelDest}); got == tt.trip {
			t.Fatalf("%d adena: strandsAt the arena's town = %v, want %v", tt.adena, got, !tt.trip)
		}
		b.ruleSpot(at(time.Second))
		if got := b.trip.v.active(); got != tt.trip {
			t.Fatalf("%d adena: trip %v, want %v", tt.adena, got, tt.trip)
		}
	}
}
