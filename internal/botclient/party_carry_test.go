package botclient

import (
	"testing"
	"time"
)

// newCarryMember is newStrandMember's level 5 bot, broke, joining the
// party of a level 20 Leader reported at lead as a bot party member (slot)
// or a player's, stranded before it joined when stranded (its latest pick
// found no spot of its level in walking reach and no trip its adena pays),
// in a process with claims.
func newCarryMember(t *testing.T, stranded, slot bool, lead Point, claims *PartyClaims) *Brain {
	t.Helper()
	b := newTripBrain(t, adenaStack(0))
	b.leaveSpot()
	b.world.Self.Name = "Carried"
	b.cfg.PartyClaims = claims
	b.persona.Spots.MaxTravel, b.persona.Spots.Wander = 2000, 5000
	b.cfg.Travel.gatekeepers = []gatekeeper{
		{npcID: townGK, at: town, dests: []destination{{index: 1, at: Point{X: strandTown + 50}, price: 900}}},
		{npcID: 30059, at: Point{X: strandTown}, dests: []destination{{index: 0, at: Point{X: town.X + 50}, price: strandFare}}},
	}
	if stranded {
		b.spot.why = noSpotNone
	}
	party := PartySmallWindowAll{LeaderID: slotLeaderID, Loot: 1, Members: []PartyMember{
		{ObjectID: slotLeaderID, Name: "Leader", Level: 20},
		{ObjectID: slotMateID, Name: "Mate", Level: 5},
	}}
	if slot {
		joinMember(t, b, joinSlot, party, Point{X: 100})
		handleAt(t, b, t0, DeleteObject{ObjectID: slotLeaderID})
	} else {
		handleAt(t, b, t0, party)
	}
	reportLeader(t, b, at(time.Second), lead)
	return b
}

// TestPartyCarried checks a bot that joined its party stranded is carried
// (#946): its leader leading it where it has no way back takes it out of
// no party (partyStrandTick), a bot party's or a player's, while one that
// joined with a spot of its level in reach leaves (#933). The carry is in
// the process's claims under its name for its bot leader (carrying), and
// ends with the party, partyEndSettle after its windows are gone.
func TestPartyCarried(t *testing.T) {
	far := Point{X: strandTown - 1000}
	tests := []struct {
		name     string
		stranded bool
		slot     bool
	}{
		{name: "stranded, a player's party", stranded: true},
		{name: "stranded, a bot party", stranded: true, slot: true},
		{name: "not stranded, a player's party"},
		{name: "not stranded, a bot party", slot: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := NewPartyClaims()
			b := newCarryMember(t, tt.stranded, tt.slot, far, claims)
			if b.partyStrand.carried != tt.stranded || claims.carries([]string{"Carried"}) != tt.stranded {
				t.Fatalf("carried %v, claims %v: want %v", b.partyStrand.carried, claims.carries([]string{"Carried"}), tt.stranded)
			}
			now := at(2 * time.Second)
			_, a := b.decide(now)
			if leaves := a.kind == actLeaveParty || b.strandLeft("Leader", now); leaves == tt.stranded {
				t.Fatalf("decide sent kind %d, strandLeft %v: want leaving %v", a.kind, b.strandLeft("Leader", now), !tt.stranded)
			}
			handleAt(t, b, at(3*time.Second), PartySmallWindowDeleteAll{})
			if b.partyStrand.carried != tt.stranded {
				t.Fatalf("carried %v within the settle: want %v", b.partyStrand.carried, tt.stranded)
			}
			b.decide(at(3 * time.Second).Add(partyEndSettle))
			if b.partyStrand.carried || claims.carries([]string{"Carried"}) {
				t.Fatal("carried after the party ended")
			}
		})
	}
}

// TestPartyCarriedLeaderChange checks a leader change keeps the carry
// (#946): the server resets the party windows on it
// (PartySmallWindowDeleteAll, then PartySmallWindowAll, party/party.go
// changeLeader), and the bot, by then following its leader's jump or
// holding a spot, is not stranded where it stands; a party back within
// partyEndSettle is the same party. One back past it is a new party, which
// carries the bot only stranded.
func TestPartyCarriedLeaderChange(t *testing.T) {
	far := Point{X: strandTown - 1000}
	tests := []struct {
		name    string
		slot    bool
		back    time.Duration
		carried bool
	}{
		{name: "a player's party, back at once", back: 0, carried: true},
		{name: "a bot party, back at once", slot: true, back: 0, carried: true},
		{name: "a player's party, back within the settle", back: partyEndSettle - time.Millisecond, carried: true},
		{name: "a player's party, back past the settle", back: partyEndSettle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := NewPartyClaims()
			b := newCarryMember(t, true, tt.slot, far, claims)
			// Not stranded where it stands any more: it follows its
			// leader, and holds a spot through the windows' reset.
			b.spot.why, b.spot.held = noSpotMember, true
			end := at(3 * time.Second)
			handleAt(t, b, end, PartySmallWindowDeleteAll{})
			if tt.back > 0 {
				b.carryTick(end.Add(tt.back))
			}
			handleAt(t, b, end.Add(tt.back), PartySmallWindowAll{LeaderID: slotMateID, Loot: 1, Members: []PartyMember{
				{ObjectID: slotLeaderID, Name: "Leader", Level: 20},
				{ObjectID: slotMateID, Name: "Mate", Level: 21},
			}})
			if b.partyStrand.carried != tt.carried || claims.carries([]string{"Carried"}) != tt.carried {
				t.Fatalf("carried %v, claims %v: want %v", b.partyStrand.carried, claims.carries([]string{"Carried"}), tt.carried)
			}
		})
	}
}

// TestPartyCarriedTrip checks a carried member follows its leader's
// gatekeeper trip with the fee alone (#946): the landing has no spot of
// its level and the fare back is past its adena, which an uncarried
// member leaves the party for (#915); short of the fee it still leaves:
// the gatekeeper takes each member's own.
func TestPartyCarriedTrip(t *testing.T) {
	tests := []struct {
		name    string
		adena   int32
		carried bool
		follow  bool
	}{
		{name: "carried, the fee only", adena: 1000, carried: true, follow: true},
		{name: "not carried, the fee only", adena: 1000},
		{name: "carried, short of the fee", adena: 999, carried: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPartyTripMember(t, tt.adena, Point{X: 2100})
			b.persona.Spots.MaxTravel, b.persona.Spots.Wander = 2000, 3000
			m := b.cfg.Travel
			m.gatekeepers = append(m.gatekeepers, gatekeeper{npcID: 30059, at: Point{X: travelDest}, dests: []destination{{index: 0, at: Point{X: 2000}, price: 1000}}})
			b.partyStrand.carried = tt.carried
			leaderJumps(t, b, leaderLanding)
			if got := b.partyTrip(); got != tt.follow {
				t.Fatalf("partyTrip = %v, want %v", got, tt.follow)
			}
		})
	}
}

// TestPartyCarryingLeader checks a bot leader carrying a stranded member
// (#946) plans its gatekeeper trip with no spot of its party in walking
// reach, its fare handed over before the jump (#970), but none within
// fareRetry of a fare call that failed: the party walks; a member of
// another party carried changes nothing.
func TestPartyCarryingLeader(t *testing.T) {
	tests := []struct {
		name    string
		carried string
		unpaid  bool
		trip    bool
	}{
		{name: "nobody carried", trip: true},
		{name: "its member carried", carried: "Abel", trip: true},
		{name: "its member carried, a fare call failed", carried: "Abel", unpaid: true},
		{name: "another party's member carried", carried: "Zed", trip: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPartyTripLeader(t, mate(abelID, 20))
			b.cfg.PartyClaims = NewPartyClaims()
			if tt.carried != "" {
				b.cfg.PartyClaims.carry(tt.carried, true, 0)
			}
			if tt.unpaid {
				b.trip.unpaidUntil = at(time.Second + fareRetry)
			}
			b.ruleSpot(at(time.Second))
			if got := b.trip.v.active(); got != tt.trip {
				t.Fatalf("trip %v, want %v", got, tt.trip)
			}
		})
	}
}

// TestRoomsStranded checks a stranded bot volunteers for the rooms
// whatever its role and lists at once (#946); a Damage bot that is not
// stranded does not volunteer.
func TestRoomsStranded(t *testing.T) {
	tests := []struct {
		name     string
		role     Role
		stranded bool
		lists    bool
	}{
		{name: "stranded damage bot", role: RoleDamage, stranded: true, lists: true},
		{name: "stranded support bot", role: RoleSupport, stranded: true, lists: true},
		{name: "damage bot with a spot in reach", role: RoleDamage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := roomBrain(t, selfID, NewPartyClaims())
			b.persona.Role = tt.role
			b.cfg.Spots = NewSpotRegistry(nil, 1)
			if tt.stranded {
				b.spot.why = noSpotRoute
			}
			a, ok := b.ruleRooms(t0)
			if got := ok && a.kind == actRoomList; got != tt.lists {
				t.Fatalf("ruleRooms at once = %v kind %d, want a list %v", ok, a.kind, tt.lists)
			}
		})
	}
}
