package botclient

import (
	"testing"
	"time"
)

// strandTown is the X of the far town of the party stranding tests: its
// gatekeeper takes a member back to town for strandFare, and no spot of
// the member's level lies near it.
const (
	strandTown = 40000
	strandFare = 1500
)

// newStrandMember is newTripBrain's level 5 farmer at its spot (levels
// 3-6, the origin) holding none, carrying adena, with MaxTravel 2000 and
// Wander 5000: town (4000, 0) farms, the far town does not. Its gatekeeper
// takes it there for 900, the far town's back for strandFare. It is a
// member of the party Leader of leaderLevel leads, a bot party under the
// join slot when slot is set, a player's otherwise; Leader is out of sight
// and reported at lead.
func newStrandMember(t *testing.T, adena int32, slot bool, leaderLevel int32, lead Point) *Brain {
	t.Helper()
	b := newTripBrain(t, adenaStack(adena))
	b.leaveSpot()
	b.persona.Spots.MaxTravel, b.persona.Spots.Wander = 2000, 5000
	b.cfg.Travel.gatekeepers = []gatekeeper{
		{npcID: townGK, at: town, dests: []destination{{index: 1, at: Point{X: strandTown + 50}, price: 900}}},
		{npcID: 30059, at: Point{X: strandTown}, dests: []destination{{index: 0, at: Point{X: town.X + 50}, price: strandFare}}},
	}
	party := PartySmallWindowAll{LeaderID: slotLeaderID, Loot: 1, Members: []PartyMember{
		{ObjectID: slotLeaderID, Name: "Leader", Level: leaderLevel},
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

// TestPartyStrandLeave checks a member below its leader's level leaves the
// party once its leader stands where it would be stranded (#933): the
// town nearest the leader has no spot of its level and its adena does not
// pay the fare back from there. A bot party member clears its slot as
// left; either withdraws as its next packet and holds the leader.
func TestPartyStrandLeave(t *testing.T) {
	far := Point{X: strandTown - 1000}
	tests := []struct {
		name   string
		adena  int32
		slot   bool
		level  int32
		lead   *Point
		edit   func(b *Brain)
		leaves bool
	}{
		{name: "leader by a town of its level", level: 20, lead: &Point{X: 3000}},
		{name: "fare back carried", adena: strandFare, level: 20, lead: &far},
		{name: "one short of the fare back", adena: strandFare - 1, level: 20, lead: &far, leaves: true},
		{
			name: "no gatekeeper back", adena: 100000, level: 20, lead: &far, leaves: true,
			edit: func(b *Brain) { b.cfg.Travel.gatekeepers[1].dests = nil },
		},
		{name: "leader not above its level", level: 5, lead: &far},
		{name: "leader not reported", level: 20},
		{name: "dead", level: 20, lead: &far, edit: func(b *Brain) { b.world.Self.Dead = true }},
		{name: "bot party member", slot: true, level: 20, lead: &far, leaves: true},
		{name: "bot party member with the fare", adena: strandFare, slot: true, level: 20, lead: &far},
		{
			name: "member by the leader's town", level: 20, lead: &far,
			edit: func(b *Brain) { b.world.Self.move = stopAt(Point{X: strandTown - 500}) },
		},
		{
			name: "known GM leader", level: 20, lead: &far,
			edit: func(b *Brain) {
				b.cfg.Authority = NewAuthority(AuthorityConfig{Commanders: []int32{slotLeaderID}, Clock: b.clock})
				b.cfg.Authority.known[slotLeaderID] = knownGM{name: "Leader", at: t0}
			},
		},
		{name: "on a trip", level: 20, lead: &far, edit: func(b *Brain) { b.trip.v.npcID = townGK }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lead := Point{X: 100}
			if tt.lead != nil {
				lead = *tt.lead
			}
			b := newStrandMember(t, tt.adena, tt.slot, tt.level, lead)
			if tt.lead == nil {
				b.world.Party.Members[slotLeaderID].PosAt = time.Time{}
			}
			if tt.edit != nil {
				tt.edit(b)
			}
			now := at(2 * time.Second)
			_, a := b.decide(now)
			if got := a.kind == actLeaveParty; got != tt.leaves {
				t.Fatalf("decide sent kind %d: leaves %v, want %v", a.kind, got, tt.leaves)
			}
			if got := b.strandLeft("Leader", now); got != tt.leaves {
				t.Fatalf("strandLeft = %v, want %v", got, tt.leaves)
			}
			if tt.leaves && b.strandLeft("Leader", now.Add(partyStrandHold)) {
				t.Fatal("leader still held past partyStrandHold")
			}
			if l := b.cfg.link; tt.slot && tt.leaves && (l.party.Kind != 0 || l.partyLeft != partyLeftLeft) {
				t.Fatalf("slot %+v left %q: want the slot cleared as left", l.party, l.partyLeft)
			}
		})
	}
}

// TestPartyStrandRejoin checks a leader whose party the bot left as
// stranding it is not joined again within partyStrandHold (#933): its room
// is not picked, its room and party invitations are declined.
func TestPartyStrandRejoin(t *testing.T) {
	held := func(b *Brain, _ *PartyClaims) { b.partyStrand.left = holds[string]{"Lea": at(time.Hour)} }
	t.Run("room", func(t *testing.T) {
		b, out := roomBrain(t, selfID, NewPartyClaims())
		held(b, nil)
		roomList(t, b, matchRoom)
		wantFrames(t, out, roomListFrame, roomExitFrame)
	})
	t.Run("room invitation", func(t *testing.T) {
		b, _ := roomBrain(t, selfID, NewPartyClaims())
		if !b.mayAnswerRoom("Lea", t0) {
			t.Fatal("room invitation declined before the hold")
		}
		held(b, nil)
		if b.mayAnswerRoom("Lea", t0) {
			t.Fatal("room invitation accepted from a held leader")
		}
	})
	t.Run("party invitation", func(t *testing.T) {
		b, _ := roomBrain(t, selfID, NewPartyClaims())
		held(b, nil)
		handleAt(t, b, t0, AskJoinParty{Requester: "Lea", Loot: 1})
		a, ok := b.rulePrompt(t0)
		if !ok || a.kind != actAnswerParty || a.yes {
			t.Fatalf("rulePrompt = %+v %v: want the invitation declined", a, ok)
		}
	})
}

// TestHeadBack checks a member whose party ended far from a spot of its
// level plans its way back at once, while it carries the fare (#933):
// newTravelBrain's level 20 bot with Wander 3000 has no spot of its level
// near the origin, and the gatekeeper takes it toward one for 1000.
func TestHeadBack(t *testing.T) {
	tests := []struct {
		name   string
		adena  int32
		leader int32
		edit   func(b *Brain)
		// hold, when set, holds the bot back at its first tick; release
		// clears it for the second.
		hold, release func(b *Brain)
		trip          bool
		tickAfter     time.Duration
	}{
		{name: "fare carried", adena: 1000, leader: pcID, trip: true},
		{name: "fare short", adena: 999, leader: pcID},
		{name: "it led the party", adena: 1000, leader: selfID},
		{name: "a spot of its level near", adena: 1000, leader: pcID, edit: func(b *Brain) { b.persona.Spots.Wander = 40000 }},
		{name: "within the settle", adena: 1000, leader: pcID, tickAfter: partyEndSettle - time.Millisecond},
		{
			name: "join hold, then cleared", adena: 1000, leader: pcID, trip: true,
			hold:    func(b *Brain) { linkBrain(b, standing{}).party = joinSlot },
			release: func(b *Brain) { b.cfg.link.party = Command{} },
		},
		{
			name: "dead, then up", adena: 1000, leader: pcID, trip: true,
			hold:    func(b *Brain) { b.world.Self.Dead = true },
			release: func(b *Brain) { b.world.Self.Dead = false },
		},
		{
			name: "in combat, then out", adena: 1000, leader: pcID, trip: true,
			hold:    func(b *Brain) { b.world.Self.InCombat = true },
			release: func(b *Brain) { b.world.Self.InCombat = false },
		},
		{
			name: "within the trip gap, then past it", adena: 1000, leader: pcID, trip: true,
			hold: func(b *Brain) {
				b.persona.Travel.Gap = time.Minute
				b.trip.endedAt = at(time.Second)
			},
			release: func(b *Brain) { b.trip.endedAt = at(time.Second - time.Minute) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newTravelBrain(t, tt.adena)
			b.persona.Spots.MaxTravel, b.persona.Spots.Wander = 2000, 3000
			if tt.edit != nil {
				tt.edit(b)
			}
			handleAt(t, b, t0, PartySmallWindowAll{LeaderID: tt.leader, Loot: 1, Members: []PartyMember{{ObjectID: pcID, Name: "other", Level: 30}}})
			ended := at(time.Second)
			handleAt(t, b, ended, PartySmallWindowDeleteAll{})
			after := tt.tickAfter
			if after == 0 {
				after = partyEndSettle
			}
			if tt.hold != nil {
				tt.hold(b)
				b.headBackTick(ended.Add(after))
				if b.trip.v.active() || !b.partyStrand.home {
					t.Fatal("headed back while held")
				}
				tt.release(b)
			}
			b.headBackTick(ended.Add(after))
			if got := b.trip.v.active(); got != tt.trip || tt.trip && b.trip.dest.at.X != travelDest {
				t.Fatalf("trip %v to %+v, want %v to X %d", got, b.trip.dest.at, tt.trip, travelDest)
			}
		})
	}
}

// TestHeadBackLeaderChange checks the party windows' reset on a leader
// change (PartySmallWindowDeleteAll, then PartySmallWindowAll) sends no
// member home (#933).
func TestHeadBackLeaderChange(t *testing.T) {
	b := newTravelBrain(t, 1000)
	b.persona.Spots.MaxTravel, b.persona.Spots.Wander = 2000, 3000
	window := PartySmallWindowAll{LeaderID: pcID, Loot: 1, Members: []PartyMember{{ObjectID: pcID, Name: "other", Level: 30}}}
	handleAt(t, b, t0, window)
	handleAt(t, b, at(time.Second), PartySmallWindowDeleteAll{})
	handleAt(t, b, at(time.Second+100*time.Millisecond), window)
	b.headBackTick(at(time.Minute))
	if b.trip.v.active() || b.partyStrand.home {
		t.Fatal("a leader change sent the member home")
	}
}
