package botclient

import (
	"math"
	"testing"
)

// TestPartyDropShare checks the drop share a party leader's spot values
// take (D59, #1057): the highest level among the leader and its members
// not under restraint. A level 27 leader with a level 37 hitter on level 24
// monsters gets 0.1 (dropShare(37, 24)); with a level 37 healer or buffer
// instead, restrained, it gets 1 (dropShare(27, 24)), and its spot's worth
// a kill follows. Restraint off, a player member, or a solo bot of 37 take
// the 37; a leader its own order marks a non-hitter leaves the share to
// its level 27 hitter, and with only a restrained member left (no
// hitter) falls back to its own level 37. A member of 37 its demand
// party's hunt marks a non-hitter (PartyHunt.NonHitters, DH5) is under
// restraint whatever its class, so a level 27 leader's share is 1.
func TestPartyDropShare(t *testing.T) {
	const mateID = int32(0x10000088)
	tests := []struct {
		name     string
		self     int32
		party    bool
		nonHit   bool
		hunt     bool
		restrain bool
		mate     PartyMember
		share    float64
	}{
		{name: "solo 27", self: 27, restrain: true, share: 1},
		{name: "solo 37", self: 37, restrain: true, share: 0.1},
		{name: "hitters 27 and 37", self: 27, party: true, restrain: true, mate: PartyMember{Name: "Mate", ClassID: classWarrior, Level: 37}, share: 0.1},
		{name: "hitter 27, restrained healer 37", self: 27, party: true, restrain: true, mate: PartyMember{Name: "Mate", ClassID: classCleric, Level: 37}, share: 1},
		{name: "hitter 27, restrained buffer 37", self: 27, party: true, restrain: true, mate: PartyMember{Name: "Mate", ClassID: classProphet, Level: 37}, share: 1},
		{name: "restraint off", self: 27, party: true, mate: PartyMember{Name: "Mate", ClassID: classCleric, Level: 37}, share: 0.1},
		{name: "a player healer of 37", self: 27, party: true, restrain: true, mate: PartyMember{Name: "Stranger", ClassID: classCleric, Level: 37}, share: 0.1},
		{name: "hitter 27, non-hitter fighter 37 of the hunt", self: 27, party: true, hunt: true, restrain: true, mate: PartyMember{Name: "Mate", ClassID: classWarrior, Level: 37}, share: 1},
		{name: "hunt non-hitter, restraint off", self: 27, party: true, hunt: true, mate: PartyMember{Name: "Mate", ClassID: classWarrior, Level: 37}, share: 0.1},
		{name: "non-hitter leader 37, hitter 27", self: 37, party: true, nonHit: true, restrain: true, mate: PartyMember{Name: "Mate", ClassID: classWarrior, Level: 27}, share: 1},
		{name: "non-hitter leader 37, restrained healer 27", self: 37, party: true, nonHit: true, restrain: true, mate: PartyMember{Name: "Mate", ClassID: classCleric, Level: 27}, share: 0.1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newEarnBrain(t, squire6, 1, map[int32]float64{toadNPC: 100}, dhSpot("hounds", 2000, toadNPC, 24))
			b.world.Self.Level = tt.self
			b.persona.Party.Restrain = tt.restrain
			if tt.party {
				linkBrain(b, standing{})
				c := Command{Kind: CommandLead, Arg: "Mate", NonHitter: tt.nonHit}
				if tt.hunt {
					c.Hunt = &PartyHunt{NPC: toadNPC, Level: 24, Spot: "hounds", NonHitters: []string{"Mate"}}
				}
				b.setPartySlot(c)
				m := tt.mate
				m.ObjectID, m.HP, m.MaxHP = mateID, 100, 100
				b.world.Apply(PartySmallWindowAll{LeaderID: b.world.Self.ObjectID, Loot: 1, Members: []PartyMember{m}}, t0)
				if !b.leadsBotParty() {
					t.Fatal("the bot does not lead its bot party")
				}
			}
			if got := dropShare(b.shareLevel(), 24); math.Abs(got-tt.share) > 1e-9 {
				t.Fatalf("drop share %v (level %d), want %v", got, b.shareLevel(), tt.share)
			}
			if got := b.spotWorth(0).drop; math.Abs(got-100*tt.share) > 1e-9 {
				t.Fatalf("spot worth a kill %v, want %v", got, 100*tt.share)
			}
		})
	}
}
