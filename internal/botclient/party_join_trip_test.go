package botclient

import (
	"testing"
	"time"
)

// TestPartyJoinOwnTrip checks what a join member of its bot party keeps of
// a gatekeeper trip on when it is in the party (#1024): a trip of its own
// ends, in its leader's town too; its leader's trip, a supply trip and an
// arena trip go on, as does the trip of a bot in no party.
func TestPartyJoinOwnTrip(t *testing.T) {
	now := at(30 * time.Second)
	tests := []struct {
		name string
		edit func(b *Brain)
		// solo: the bot is in no party.
		solo bool
		// kept: the trip goes on.
		kept bool
	}{
		{name: "own trip: ended"},
		{name: "the leader's trip: kept", kept: true, edit: func(b *Brain) { b.trip.follow = true }},
		{name: "supply trip: kept", kept: true, edit: func(b *Brain) { b.supplyTrip.since = now }},
		{name: "arena trip: kept", kept: true, edit: func(b *Brain) { b.pvp.arena.since = now }},
		{name: "in no party: kept", kept: true, solo: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b *Brain
			if tt.solo {
				b = newTripBrain(t, Item{ObjectID: 1, TemplateID: adenaID, Count: 5000}, soeStack(2))
				b.leaveSpot()
			} else {
				b = newPartyTripMember(t, 5000, Point{X: 2100})
			}
			b.trip.v = npcVisit{npcID: townGK, at: town}
			if tt.edit != nil {
				tt.edit(b)
			}
			b.endJoinTrip(now)
			if b.trip.v.active() != tt.kept {
				t.Fatalf("trip %+v: want kept %v", b.trip, tt.kept)
			}
		})
	}
}

// TestPartyJoinOwnTripLeaderJump checks a join member whose own gatekeeper
// trip, planned before it joined, is on in its leader's town (#1024): the
// trip ends, on the member's next turn or on its leader's jump if that
// comes first, and the member takes its leader's gatekeeper trip (the same
// destination of the same gatekeeper, docs/parties/members.md, "Events").
func TestPartyJoinOwnTripLeaderJump(t *testing.T) {
	tests := []struct {
		name string
		// turn: a decide turn runs between the join and the jump.
		turn bool
	}{
		{name: "ended on the turn", turn: true},
		{name: "ended on the jump"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPartyTripMember(t, 5000, Point{X: 2100})
			b.trip.v = npcVisit{npcID: townGK, at: town}
			if tt.turn {
				decideSend(t, b, at(30*time.Second))
				if b.trip.v.active() {
					t.Fatalf("trip %+v: want its own trip ended", b.trip)
				}
			}
			leaderJumps(t, b, leaderLanding)
			gk := testTravelMap().gatekeepers[0]
			if tr := &b.trip; !b.partyTrip() || tr.gk != 0 || tr.v.npcID != gk.npcID || tr.dest.index != 2 {
				t.Fatalf("trip %+v: want the leader's, destination 2", b.trip)
			}
			if l := b.cfg.link; l.party != joinSlot {
				t.Fatalf("slot %+v left %q: want it kept", l.party, l.partyLeft)
			}
		})
	}
}
