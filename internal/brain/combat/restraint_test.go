package combat

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestRestraint: under restraint (D59) a bot in its bot party that is its
// healer or buffer, or that its party order marks a non-hitter, leaves the
// monsters well below its level to the party's hitters; a spoiler, the party's
// leader, a bot with restraint off and a bot in no bot party are never under it.
func TestRestraint(t *testing.T) {
	join := botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead"}
	tests := []struct {
		name      string
		restrain  bool
		slot      botclient.Command
		party     bool
		leads     bool
		kit       botclient.ClassKit
		healer    bool
		buffer    bool
		under     bool
		mobLevel  int
		restrains bool
	}{
		{name: "a member healer", restrain: true, slot: join, party: true, healer: true, under: true, mobLevel: 20, restrains: true},
		{name: "a member buffer", restrain: true, slot: join, party: true, buffer: true, under: true, mobLevel: 20, restrains: true},
		{name: "a non-hitter by order", restrain: true, slot: botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead", NonHitter: true}, party: true, under: true, mobLevel: 20, restrains: true},
		{name: "a monster near its level is hit", restrain: true, slot: join, party: true, healer: true, under: true, mobLevel: 36},
		{name: "restraint off", slot: join, party: true, healer: true, mobLevel: 20},
		{name: "no bot party", restrain: true, party: false, healer: true, mobLevel: 20},
		{name: "the leader", restrain: true, slot: join, party: true, leads: true, healer: true, mobLevel: 20},
		{name: "a spoiler", restrain: true, slot: join, party: true, healer: true, kit: botclient.ClassKit{Rotation: []botclient.Step{{Skill: 1, Spoil: true}}}, mobLevel: 20},
		{name: "a hitter", restrain: true, slot: join, party: true, mobLevel: 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &botclient.Persona{BlacklistFor: 1}
			p.Party.Restrain = tt.restrain
			tm := botclient.NewTravelMap(&datapack.Datapack{
				Restarts: testDatapack().Restarts, Spawnlist: &datapack.Spawnlist{},
				NPCs: map[int32]datapack.NPC{20001: {Type: "Monster", Level: tt.mobLevel}},
			}, botclient.SupplyConfig{})
			h := Hooks{
				Slot:         func() botclient.Command { return tt.slot },
				SelfHealer:   func() bool { return tt.healer },
				BuffsMembers: func() bool { return tt.buffer },
			}
			r := newRig(t, nil, Point{}, p, tm, h)
			r.build = kitWith(tt.kit)
			r.mob(mobID, Point{X: 100})
			if tt.party {
				leader := int32(0x30000001)
				if tt.leads {
					leader = selfID
				}
				r.w.Apply(botclient.PartySmallWindowAll{LeaderID: leader, Members: []botclient.PartyMember{{ObjectID: 0x30000001, Name: "Lead"}}}, t0)
			}
			if got := r.c.UnderRestraint(); got != (tt.under && !tt.leads && tt.kit.Rotation == nil) {
				t.Errorf("UnderRestraint = %v", got)
			}
			if got := r.c.Restrained(mobID); got != tt.restrains {
				t.Errorf("Restrained = %v, want %v", got, tt.restrains)
			}
		})
	}
}

// TestRestrainedIsMonstersOnly: a player is never restrained, nor a template the
// travel map lacks.
func TestRestrainedIsMonstersOnly(t *testing.T) {
	r := newRig(t, nil, Point{}, nil, travelMap(), Hooks{})
	r.w.Apply(botclient.CharInfo{ObjectID: 0x30000001, Name: "Alden", Pos: Point{X: 100}}, t0)
	if r.c.Restrained(0x30000001) || r.c.Restrained(777) {
		t.Error("a player or nobody is restrained")
	}
}
