package botclient

import (
	"slices"
	"testing"
	"time"
)

// crossTownGKs are testTravelMap's gatekeeper at (2000, 0), destination 2
// (travelDest) for 1000 adena, and a gatekeeper of the town there.
func crossTownGKs() []gatekeeper {
	return append(testTravelMap().gatekeepers, gatekeeper{npcID: 30059, at: Point{X: travelDest}})
}

// botMemberAway is a join member of Leader's bot party at the origin,
// carrying adena, its leader out of sight and reported at lead.
func botMemberAway(t *testing.T, adena int32, lead Point, now time.Time) *Brain {
	t.Helper()
	b := newTripBrain(t, Item{ObjectID: 1, TemplateID: adenaID, Count: adena})
	b.leaveSpot()
	b.cfg.Travel.gatekeepers, b.towns = crossTownGKs(), nil
	joinMember(t, b, joinSlot, memberParty, Point{X: 2100})
	if !b.inBotParty() || b.playerLed() {
		t.Fatal("want a join member of its bot party")
	}
	handleAt(t, b, now, DeleteObject{ObjectID: slotLeaderID})
	reportLeader(t, b, now, lead)
	return b
}

// noWayBack leaves the town at travelDest with no way back to a spot of
// b's level (wayBack).
func noWayBack(b *Brain) {
	t := *b.nearestTown(Point{X: travelDest})
	c := b.strandFor()
	c.farms[t], c.back[t] = false, -1
}

// TestStatusPaidTowns checks Status.PaidTowns (#995): the towns the bot's
// adena pays the gatekeeper trip to and its way back from, none short of
// the fare, with no way back, past Travel.MaxPrice or with karma.
func TestStatusPaidTowns(t *testing.T) {
	tests := []struct {
		name  string
		adena int32
		edit  func(b *Brain)
		paid  bool
	}{
		{name: "the fare carried", adena: 5000, paid: true},
		{name: "short of the fare", adena: 999},
		{name: "no way back", adena: 5000, edit: noWayBack},
		{name: "past MaxPrice", adena: 5000, edit: func(b *Brain) { b.persona.Travel.MaxPrice = 500 }},
		{name: "karma", adena: 5000, edit: func(b *Brain) { b.world.Self.Karma = 100 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newTripBrain(t, Item{ObjectID: 1, TemplateID: adenaID, Count: tt.adena})
			b.cfg.Travel.gatekeepers, b.towns = crossTownGKs(), nil
			if tt.edit != nil {
				tt.edit(b)
			}
			var want []Point
			if tt.paid {
				want = []Point{*b.nearestTown(Point{X: travelDest})}
			}
			if got := b.paidTowns(b.nearestTown(Point{})); !slices.Equal(got, want) {
				t.Fatalf("paid towns %v, want %v", got, want)
			}
		})
	}
}

// TestPartyBotLeaderTown checks a join member of its bot party whose leader
// stands by another town out of its walking reach (#995, members.md,
// "Joining from another town"): it takes the gatekeeper trip there under
// rule "travel" as its leader's trip, and keeps its slot on landing; with
// no trip its adena pays, no way back from there, past MaxPrice or with
// karma it leaves the party at once (slot cleared "left"); a leader in its
// own town, in sight or in its walking reach takes no trip, nor does a
// member whose leader is lost or that is carried.
func TestPartyBotLeaderTown(t *testing.T) {
	now := at(time.Minute)
	tests := []struct {
		name  string
		adena int32
		lead  Point
		edit  func(b *Brain)
		// seen: the leader is in sight; trip: the member plans the trip;
		// left: it leaves the party.
		seen, trip, left bool
	}{
		{name: "paid trip", adena: 5000, lead: Point{X: travelDest + 30}, trip: true},
		{name: "short of the fare", adena: 999, lead: Point{X: travelDest + 30}, left: true},
		{name: "no way back", adena: 5000, lead: Point{X: travelDest + 30}, edit: noWayBack, left: true},
		{name: "past MaxPrice", adena: 5000, lead: Point{X: travelDest + 30}, edit: func(b *Brain) { b.persona.Travel.MaxPrice = 500 }, left: true},
		{name: "karma", adena: 5000, lead: Point{X: travelDest + 30}, edit: func(b *Brain) { b.world.Self.Karma = 100 }, left: true},
		{name: "leader by its own town", adena: 5000, lead: Point{X: 300}},
		// Leader past the line between the towns' cells, nearer the town
		// across the wall, but in the member's walking reach.
		{name: "leader in walking reach by another town", adena: 5000, lead: Point{X: 6000}, edit: func(b *Brain) { b.persona.Spots.MaxTravel = 7000 }},
		{name: "leader in sight by another town", adena: 5000, lead: Point{X: 6000}, seen: true, edit: func(b *Brain) { b.persona.Spots.MaxTravel = 3000 }},
		{name: "leader lost", adena: 5000, lead: Point{X: travelDest + 30}, edit: func(b *Brain) { b.lead.lost = now }},
		{name: "carried", adena: 5000, lead: Point{X: travelDest + 30}, edit: func(b *Brain) { b.partyStrand.carried = true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := botMemberAway(t, tt.adena, tt.lead, now)
			if tt.seen {
				handleAt(t, b, now, CharInfo{ObjectID: slotLeaderID, Name: "Leader", Pos: tt.lead, RunSpeed: 100, WalkSpeed: 50, Running: true})
			}
			if tt.edit != nil {
				tt.edit(b)
			}
			rule, _ := decideSend(t, b, now)
			if tt.trip != b.partyTrip() || tt.trip && (rule != "travel" || b.trip.dest.index != 2) {
				t.Fatalf("decide = rule %q trip %+v: want trip %v to destination 2", rule, b.trip, tt.trip)
			}
			if l := b.cfg.link; tt.left != (l.party.Kind == 0 && l.partyLeft == partyLeftLeft) {
				t.Fatalf("slot %+v left %q: want left %v", l.party, l.partyLeft, tt.left)
			}
			if !tt.trip {
				return
			}
			landed := now.Add(20 * time.Second)
			b.trip.step = tripGone
			handleAt(t, b, landed, TeleportToLocation{ObjectID: selfID, Pos: Point{X: travelDest}})
			reportLeader(t, b, landed, tt.lead)
			if rule, _ := decideSend(t, b, landed.Add(time.Second)); b.trip.v.active() || rule == "travel" {
				t.Fatalf("after landing: rule %q trip %+v, want no trip", rule, b.trip)
			}
			if l := b.cfg.link; l.party != joinSlot {
				t.Fatalf("slot %+v left %q: want it kept", l.party, l.partyLeft)
			}
		})
	}
}

// TestPartyBotLeaderTownRefused checks the server refusing a join member's
// trip to its leader's town (#995): no teleport within the wait clears its
// slot ("left") and it withdraws, with no whisper or /unstuck.
func TestPartyBotLeaderTownRefused(t *testing.T) {
	now := at(time.Minute)
	b := botMemberAway(t, 5000, Point{X: travelDest + 30}, now)
	if rule, _ := decideSend(t, b, now); rule != "travel" || !b.partyTrip() {
		t.Fatalf("decide = rule %q trip %+v: want the trip", rule, b.trip)
	}
	b.trip.step, b.trip.v.waitUntil = tripGone, now.Add(time.Second)
	refused := now.Add(2 * time.Second)
	b.ruleTravel(refused)
	if l := b.cfg.link; l.party.Kind != 0 || l.partyLeft != partyLeftLeft || b.trip.v.active() {
		t.Fatalf("slot %+v left %q trip %v: want the slot cleared as left, no trip", l.party, l.partyLeft, b.trip.v.active())
	}
	if rule, a := decideSend(t, b, refused.Add(time.Second)); a.kind != actLeaveParty {
		t.Fatalf("decide = rule %q kind %d, want the withdrawal", rule, a.kind)
	}
	handleAt(t, b, refused.Add(2*time.Second), PartySmallWindowDeleteAll{})
	for d := 3 * time.Second; d < 5*time.Minute; d += 10 * time.Second {
		rule, a := decideSend(t, b, refused.Add(d))
		noLostLeaderAction(t, rule, a, refused.Add(d))
	}
}

// TestPartyBotLeaderTownOwnTrip checks a join member whose own gatekeeper
// trip, planned before it joined, is still on when its leader stands by
// another town (#995): that trip ends, and Travel.Gap later the member
// takes the trip to its leader's town.
func TestPartyBotLeaderTownOwnTrip(t *testing.T) {
	now := at(time.Minute)
	b := botMemberAway(t, 5000, Point{X: travelDest + 30}, now)
	b.trip.v = npcVisit{npcID: townGK, at: town}
	decideSend(t, b, now)
	if b.trip.v.active() {
		t.Fatalf("trip %+v: want its own trip ended", b.trip)
	}
	next := now.Add(b.persona.Travel.Gap)
	reportLeader(t, b, next, Point{X: travelDest + 30})
	if rule, _ := decideSend(t, b, next); rule != "travel" || !b.partyTrip() {
		t.Fatalf("decide = rule %q trip %+v: want the trip to its leader's town", rule, b.trip)
	}
	if l := b.cfg.link; l.party != joinSlot {
		t.Fatalf("slot %+v left %q: want it kept", l.party, l.partyLeft)
	}
}
