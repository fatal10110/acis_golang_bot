package botclient

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestPlayerPartyOwnVisits checks what a bot that joined a player's party
// keeps of what rules below "follow" started (#941): its Newbie Guide visit
// and its own gatekeeper trip end, and rule "follow" takes its slot rather
// than holding the turn for them; its leader's trip goes on.
func TestPlayerPartyOwnVisits(t *testing.T) {
	now := at(time.Minute)
	tests := []struct {
		name string
		edit func(b *Brain)
		// kept: the visit or trip goes on.
		kept bool
	}{
		{name: "newbie visit: ended", edit: func(b *Brain) { b.newbie.v = npcVisit{npcID: 30598, at: Point{X: 5000}} }},
		{name: "own trip: ended", edit: func(b *Brain) { b.trip.v = npcVisit{npcID: townGK, at: town} }},
		{
			name: "the leader's trip: kept", kept: true,
			edit: func(b *Brain) { b.trip.v, b.trip.follow = npcVisit{npcID: townGK, at: town}, true },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := playerMember(t, Point{X: 4200}, Point{X: 4300}, twoTowns)
			tt.edit(b)
			b.playerTownTick(now)
			if on := b.newbie.v.active() || b.trip.v.active(); on != tt.kept {
				t.Fatalf("newbie %+v trip %+v: want kept %v", b.newbie.v, b.trip.v, tt.kept)
			}
			if tt.kept {
				return
			}
			rule, a := decideSend(t, b, now)
			if rule != "follow" || b.follow.leader != slotLeaderID || b.townErrand(now) {
				t.Fatalf("decide = rule %q kind %d, follow %+v: want rule follow keeping its slot", rule, a.kind, b.follow)
			}
		})
	}
}

// TestPlayerPartyTripRefused checks a refused trip of a member of a
// player's party (#941): its leader's gatekeeper trip refused by the
// server (no teleport within the wait) keeps it in the party, short of the
// trip (leaderWatch.broke), whispering FeeWhisper once; a trip to its
// leader's town its leader took no teleport for is only shunned.
func TestPlayerPartyTripRefused(t *testing.T) {
	tests := []struct {
		name string
		// leader: the trip is the leader's gatekeeper trip, else the trip
		// to the leader's town.
		leader bool
	}{
		{name: "the leader's trip: broke, one whisper", leader: true},
		{name: "the trip to the leader's town: shunned only"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gks := append(testTravelMap().gatekeepers, gatekeeper{npcID: 30059, at: Point{X: travelDest}})
			b := playerMember(t, Point{}, Point{X: 2100}, gks, Item{ObjectID: 1, TemplateID: adenaID, Count: 5000})
			start := jump
			if tt.leader {
				leaderJumps(t, b, leaderLanding)
			} else {
				start = at(time.Minute)
				handleAt(t, b, start, DeleteObject{ObjectID: slotLeaderID})
				reportLeader(t, b, start, Point{X: travelDest + 30})
				if rule, _ := decideSend(t, b, start); rule != "travel" {
					t.Fatalf("decide = rule %q, want travel", rule)
				}
			}
			if !b.partyTrip() {
				t.Fatalf("trip %+v: want the member's party trip", b.trip)
			}
			gk := b.trip.gk
			b.trip.step, b.trip.v.waitUntil = tripGone, start.Add(time.Second)
			refused := start.Add(2 * time.Second)
			decideSend(t, b, refused)
			if b.partyTrip() || !b.trip.shunned.held(gk, refused) {
				t.Fatalf("trip %+v: want it ended, gatekeeper %d shunned", b.trip, gk)
			}
			if b.lead.broke != tt.leader {
				t.Fatalf("watch %+v: want broke %v", b.lead, tt.leader)
			}
			whispers := 0
			for d := time.Second; d < 2*time.Minute; d += 5 * time.Second {
				rule, a := decideSend(t, b, refused.Add(d))
				if a.kind == actLeaveParty || !b.world.Party.In() {
					t.Fatalf("at +%v: rule %q left the party", d, rule)
				}
				if a.kind == actTell {
					whispers++
					if !bytes.Equal(a.payload, botwire.EncodeSay2Tell("Leader", b.persona.Recover.FeeWhisper)) {
						t.Fatalf("at +%v: whisper % x, want FeeWhisper to Leader", d, a.payload)
					}
				}
			}
			if want := map[bool]int{true: 1}[tt.leader]; whispers != want {
				t.Fatalf("whispers %d, want %d", whispers, want)
			}
		})
	}
}

// TestPlayerPartyLeaderTownRetry checks the member that found no trip to
// its leader's town (#941, tripToLeaderTown): it plans none again before
// townTripRetry, then plans one.
func TestPlayerPartyLeaderTownRetry(t *testing.T) {
	gks := append(testTravelMap().gatekeepers, gatekeeper{npcID: 30059, at: Point{X: travelDest}})
	b := playerMember(t, Point{}, Point{X: 2100}, gks, Item{ObjectID: 1, TemplateID: adenaID, Count: 5000})
	now := at(time.Minute)
	handleAt(t, b, now, DeleteObject{ObjectID: slotLeaderID})
	reportLeader(t, b, now, Point{X: travelDest + 30})
	price := b.persona.Travel.MaxPrice
	b.persona.Travel.MaxPrice = 1
	decideSend(t, b, now)
	if b.trip.v.active() || !b.trip.leaderTownAt.Equal(now.Add(townTripRetry)) {
		t.Fatalf("trip %+v: want none, the next plan at now+%v", b.trip, townTripRetry)
	}
	b.persona.Travel.MaxPrice = price
	for d := 5 * time.Second; d < townTripRetry; d += 5 * time.Second {
		reportLeader(t, b, now.Add(d), Point{X: travelDest + 30})
		if decideSend(t, b, now.Add(d)); b.trip.v.active() {
			t.Fatalf("at +%v: trip %+v planned within townTripRetry", d, b.trip)
		}
	}
	reportLeader(t, b, now.Add(townTripRetry), Point{X: travelDest + 30})
	if rule, _ := decideSend(t, b, now.Add(townTripRetry)); rule != "travel" || !b.partyTrip() {
		t.Fatalf("decide = rule %q trip %+v, want the trip planned past townTripRetry", rule, b.trip)
	}
}
