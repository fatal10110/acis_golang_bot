package botclient

import (
	"testing"
	"time"
)

// TestGearTownWayBack checks the gear goal's town keeps the way back
// (#915): with Wander shrunk to 5000, Giran (16000, 8000) has no spot of
// the farmer's level near it, so the adena pays the Titan Sword there only
// with the fare back to Oren, whose spot is; with no gatekeeper back the
// goal is not paid at all.
func TestGearTownWayBack(t *testing.T) {
	const price = 1400000
	tests := []struct {
		name     string
		adena    int32
		noBack   bool
		wantTown Point
		wantPaid bool
	}{
		{name: "fare there and back", adena: price + 2*giranFare, wantTown: giranTown, wantPaid: true},
		{name: "one short of the fare back", adena: price + 2*giranFare - 1, wantTown: giranTown},
		{name: "no gatekeeper back", adena: price + 2*giranFare, noBack: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newAnyTownBrain(t, tt.adena)
			keepNoFloor(b)
			b.persona.Spots.MaxTravel, b.persona.Spots.Wander = 2000, 5000
			if tt.noBack {
				b.cfg.Travel.gatekeepers[1].dests = nil
			}
			town, paid := b.gearTown()
			if town != tt.wantTown || paid != tt.wantPaid {
				t.Fatalf("gearTown = %v %v, want %v %v", town, paid, tt.wantTown, tt.wantPaid)
			}
		})
	}
}

// TestPartyTripWayBack checks a join member following its leader's
// gatekeeper trip keeps the way back (#915): the leader lands at a town
// with no spot of the member's level within Wander, so the member follows
// only with the fee and the fare back to the town by its spot; short of
// it, it leaves the party where it stands. A landing by a spot of its
// level needs no fare back.
func TestPartyTripWayBack(t *testing.T) {
	tests := []struct {
		name   string
		adena  int32
		wander int32
		follow bool
	}{
		{name: "fee and fare back", adena: 2000, wander: 3000, follow: true},
		{name: "one short of the fare back", adena: 1999, wander: 3000},
		{name: "a spot of its level by the landing", adena: 1000, wander: 40000, follow: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPartyTripMember(t, tt.adena, Point{X: 2100})
			b.persona.Spots.MaxTravel, b.persona.Spots.Wander = 2000, tt.wander
			m := b.cfg.Travel
			m.gatekeepers = append(m.gatekeepers, gatekeeper{npcID: 30059, at: Point{X: travelDest}, dests: []destination{{index: 0, at: Point{X: 2000}, price: 1000}}})
			leaderJumps(t, b, leaderLanding)
			if got := b.partyTrip(); got != tt.follow {
				t.Fatalf("partyTrip = %v, want %v", got, tt.follow)
			}
			if l := b.cfg.link; !tt.follow && (l.party.Kind != 0 || l.partyLeft != partyLeftLeft) {
				t.Fatalf("slot %+v left %q: want the slot cleared as left", l.party, l.partyLeft)
			}
		})
	}
}

// TestStarterTrip checks the pre-nuke orc mystic's trip (#915): a level 1
// orc mystic that fits no spot by its melee, with its starter spot past
// Wander, takes the gatekeeper toward it when its adena pays the fee; short
// of it, it stays and says why. One with the starter spot in walking reach
// claims it and takes no trip.
func TestStarterTrip(t *testing.T) {
	tests := []struct {
		name  string
		spotX int32
		adena int32
		trip  bool
		held  bool
		why   string
	}{
		{name: "fee paid", spotX: 7500, adena: 1000, trip: true},
		{name: "fee short", spotX: 7500, adena: 50, why: noSpotNone},
		{name: "starter spot in walking reach", spotX: 2500, adena: 1000, held: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newEarnBrain(t, novice1, 0, nil, wolfSpot("wolves 2", tt.spotX, 1))
			b.world.Self.ClassID = 49
			b.persona.Role = RoleDamage
			nearPolicy(b)
			b.world.Apply(ItemList{Items: []Item{adenaStack(tt.adena)}}, t0)
			b.cfg.Travel.gatekeepers = []gatekeeper{{npcID: 30006, at: Point{X: 500}, dests: []destination{{index: 0, at: Point{X: 7000}, price: 100}}}}
			b.ruleSpot(at(time.Second))
			if got := b.trip.v.active(); got != tt.trip || tt.trip && b.trip.dest.at.X != 7000 {
				t.Fatalf("trip %v to %+v, want %v to X 7000", got, b.trip.dest.at, tt.trip)
			}
			if b.spot.held != tt.held {
				t.Fatalf("held %v, want %v", b.spot.held, tt.held)
			}
			if why := b.spotWhy(); why != tt.why {
				t.Fatalf("spotWhy = %q, want %q", why, tt.why)
			}
		})
	}
}
