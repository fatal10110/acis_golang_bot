package botclient

import (
	"testing"
	"time"
)

// TestRestraintFarmTarget checks farmTarget of a level 20 leader whose lead
// slot marks it a non-hitter (D59): it neither picks the nearer level 2 toad
// (2 + 5 is below 20) nor takes it as its hardest hitter, but the farther
// level 18 one; with both toads level 2 it has no target, so ruleFarm's
// idle-out runs instead of a stalled fight. Restraint off, it picks the
// nearer one.
func TestRestraintFarmTarget(t *testing.T) {
	for _, tt := range []struct {
		name     string
		other    int
		restrain bool
		want     int32
	}{
		{"the level 18 toad", 18, true, breakOther},
		{"both toads restrained: none", 2, true, 0},
		{"restraint off: the nearest", 18, false, breakKiller},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newEarnBrain(t, squire6, 1, nil, earnSpot("toads", 2000))
			b.decide(at(time.Second))
			if !b.spot.held {
				t.Fatal("no spot held")
			}
			b.spot.arrived = true
			b.world.Self.move = stopAt(b.spot.at)
			b.world.Self.Level = 20
			b.persona.Party.Restrain = tt.restrain
			b.cfg.Travel.npcLevels = map[int32]int{toadNPC: 2, breakToad: tt.other}
			linkBrain(b, standing{})
			b.setPartySlot(Command{Kind: CommandLead, NonHitter: true})
			b.world.Apply(PartySmallWindowAll{LeaderID: b.world.Self.ObjectID, Loot: 1, Members: []PartyMember{
				{ObjectID: restraintLeaderID, Name: "Mate", Level: 20, HP: 100, MaxHP: 100},
			}}, t0)
			if !b.leading() || !b.inBotParty() {
				t.Fatal("the bot does not lead its bot party")
			}
			delete(b.world.Objects, npcID) // the test world's monster: only the two toads
			b.world.Target = 0
			c := b.spot.at
			b.world.Apply(NPCInfo{ObjectID: breakKiller, NPCID: toadNPC, Attackable: true, Pos: Point{X: c.X + 300, Y: c.Y, Z: c.Z}}, at(time.Second))
			b.world.Apply(NPCInfo{ObjectID: breakOther, NPCID: breakToad, Attackable: true, Pos: Point{X: c.X + 600, Y: c.Y, Z: c.Z}}, at(time.Second))
			now := at(2 * time.Second)
			b.world.Apply(Attack{AttackerID: breakKiller, Hits: []AttackHit{{TargetID: b.world.Self.ObjectID, Damage: 10}}}, now)
			if got := b.farmTarget(now); got != tt.want {
				t.Fatalf("farmTarget = %#x, want %#x", got, tt.want)
			}
		})
	}
}

// TestRestraintServitorGuard checks the servitor guard of a level 10
// summoner whose join marks it a non-hitter (D59): a level 2 monster (2 + 5
// is below 10) hitting the bot or its servitor gets no attack order, since
// the server records the servitor as its attacker; a level 8 one does.
func TestRestraintServitorGuard(t *testing.T) {
	hitServitor := Attack{AttackerID: npcID, Hits: []AttackHit{{TargetID: ownServitor, Damage: 9}}}
	hitBot := Attack{AttackerID: npcID, Hits: []AttackHit{{TargetID: selfID, Damage: 9}}}
	for _, tt := range []struct {
		name string
		mob  int
		hit  Attack
		want bool
	}{
		{"level 2 hits the servitor", 2, hitServitor, false},
		{"level 2 hits the bot", 2, hitBot, false},
		{"level 8 hits the servitor", 8, hitServitor, true},
		{"level 8 hits the bot", 8, hitBot, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := servitorBrain(t, ClassKit{Rotation: []Step{{Skill: skillWindStrike}}})
			b.world.Target, b.world.Self.InCombat = 0, false
			b.cfg.Travel = &TravelMap{npcLevels: map[int32]int{20001: tt.mob}}
			linkBrain(b, standing{})
			b.setPartySlot(Command{Kind: CommandJoin, Arg: "Leader", NonHitter: true})
			b.world.Apply(PartySmallWindowAll{LeaderID: restraintLeaderID, Loot: 1, Members: []PartyMember{
				{ObjectID: restraintLeaderID, Name: "Leader", Level: 10, HP: 100, MaxHP: 100},
			}}, t0)
			now := at(time.Second)
			b.world.Apply(tt.hit, now)
			a, ok := b.ruleServitor(now)
			if got := ok && a.kind == actSelect && a.object == npcID; got != tt.want {
				t.Fatalf("guard %v (%v on %#x), want the monster selected %v", ok, a.kind, a.object, tt.want)
			}
		})
	}
}
