package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestMaySummon: the bot fights a summon itself only by its own flag or
// karma, with its owner out of sight or refused, never a party member's, a
// friend's or a fightable owner's it does not pay to kill first, and in an
// arena only with its owner inside it by arenaEdge (docs/pvp/targets.md
// "Summons and pets").
func TestMaySummon(t *testing.T) {
	flagged := botclient.PvPPolicy{FightFlagged: true}
	pays := Hooks{SummonPays: func(id, owner int32, _ time.Time) bool { return id == summonID && owner == foeID }}
	tests := []struct {
		name   string
		policy botclient.PvPPolicy
		zones  zones
		hooks  Hooks
		setup  func(r *rig)
		want   FightKind
	}{
		{"a flagged summon, its owner out of sight", flagged, zones{}, Hooks{}, func(r *rig) { r.summon(summonID, "owner", Point{X: 30}, 1, 0) }, FightNPC},
		{"a summon with karma", flagged, zones{}, Hooks{}, func(r *rig) { r.summon(summonID, "owner", Point{X: 30}, 0, 100) }, FightNPC},
		{"a clean summon", flagged, zones{}, Hooks{}, func(r *rig) { r.summon(summonID, "owner", Point{X: 30}, 0, 0) }, FightNone},
		{"a flagged summon with the policy off", botclient.PvPPolicy{}, zones{}, Hooks{}, func(r *rig) { r.summon(summonID, "owner", Point{X: 30}, 1, 0) }, FightNone},
		{
			"a party member's summon", flagged,
			zones{},
			Hooks{},
			func(r *rig) {
				r.w.Party = botclient.Party{LeaderID: thirdID, Members: map[int32]*botclient.PartyMate{thirdID: {PartyMember: botclient.PartyMember{Name: "owner"}}}}
				r.summon(summonID, "owner", Point{X: 30}, 1, 0)
			}, FightNone,
		},
		{
			"a clan mate's summon", flagged,
			zones{},
			Hooks{},
			func(r *rig) {
				r.w.Clan.ID = 7
				r.feed(botclient.CharInfo{ObjectID: foeID, Name: "owner", ClanID: 7, Pos: Point{X: 30}}, t0)
				r.summon(summonID, "owner", Point{X: 30}, 1, 0)
			}, FightNone,
		},
		{
			"a clan ally's summon", flagged,
			zones{},
			Hooks{},
			func(r *rig) {
				r.w.Self.AllyID = 5
				r.feed(botclient.CharInfo{ObjectID: foeID, Name: "owner", AllyID: 5, Pos: Point{X: 30}}, t0)
				r.summon(summonID, "owner", Point{X: 30}, 1, 0)
			}, FightNone,
		},
		{
			"a command channel mate's summon", flagged,
			zones{},
			Hooks{},
			func(r *rig) {
				r.w.Channel = botclient.Channel{Open: true, Parties: map[int32]*botclient.ChannelParty{thirdID: {Members: map[int32]bool{foeID: true}}}}
				r.feed(botclient.CharInfo{ObjectID: foeID, Name: "owner", Pos: Point{X: 30}}, t0)
				r.summon(summonID, "owner", Point{X: 30}, 1, 0)
			}, FightNone,
		},
		{
			"a flagged owner in sight is fought first", flagged,
			zones{},
			Hooks{},
			func(r *rig) {
				r.player(foeID, "owner", Point{X: 30}, 1, 0)
				r.summon(summonID, "owner", Point{X: 30}, 1, 0)
			}, FightNone,
		},
		{
			"a flagged owner in sight, the summon pays", flagged,
			zones{},
			pays,
			func(r *rig) {
				r.player(foeID, "owner", Point{X: 30}, 1, 0)
				r.summon(summonID, "owner", Point{X: 30}, 1, 0)
			}, FightNPC,
		},
		{
			"a clean owner in sight: the summon is fought by its own flag", flagged,
			zones{},
			Hooks{},
			func(r *rig) {
				r.player(foeID, "owner", Point{X: 30}, 0, 0)
				r.summon(summonID, "owner", Point{X: 30}, 1, 0)
			}, FightNPC,
		},
		{
			"a dead flagged owner is no reason to wait", flagged,
			zones{},
			Hooks{},
			func(r *rig) {
				r.player(foeID, "owner", Point{X: 30}, 1, 0)
				r.w.Object(foeID).Dead = true
				r.summon(summonID, "owner", Point{X: 30}, 1, 0)
			}, FightNPC,
		},
		{"in an arena, the owner out of sight", flagged, arena, Hooks{}, func(r *rig) { r.summon(summonID, "owner", Point{X: 30}, 1, 0) }, FightNone},
		{
			"in an arena the owner is fought first, inside it", flagged, arena,
			Hooks{},
			func(r *rig) {
				r.player(foeID, "owner", Point{X: 30}, 0, 0)
				r.summon(summonID, "owner", Point{X: 30}, 0, 0)
			}, FightNone,
		},
		{
			"in an arena, the owner well inside it and the summon pays", flagged, arena, pays,
			func(r *rig) {
				r.player(foeID, "owner", Point{X: 30}, 0, 0)
				r.summon(summonID, "owner", Point{X: 30}, 0, 0)
			}, FightNPC,
		},
		{
			"in an arena, the owner a hundred from its edge", flagged, arena, pays,
			func(r *rig) {
				r.player(foeID, "owner", Point{X: 1900}, 0, 0)
				r.summon(summonID, "owner", Point{X: 30}, 0, 0)
			}, FightNone,
		},
		{
			"in an arena, the owner outside it", flagged, arena, pays,
			func(r *rig) {
				r.player(foeID, "owner", Point{X: 3000}, 0, 0)
				r.summon(summonID, "owner", Point{X: 30}, 0, 0)
			}, FightNone,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.policy, tt.zones, tt.hooks)
			tt.setup(r)
			if got := r.kind(summonID, t0); got != tt.want {
				t.Errorf("kind = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestStandIn: a summon worth killing first stands in for its owner, an
// owner the bot may fight stands in for a summon it may not, and anyone else
// is itself.
func TestStandIn(t *testing.T) {
	flagged := botclient.PvPPolicy{FightFlagged: true}
	first := Hooks{FirstSummon: func(owner int32, _ time.Time) int32 {
		if owner == foeID {
			return summonID
		}
		return 0
	}}
	tests := []struct {
		name  string
		hooks Hooks
		setup func(r *rig)
		id    int32
		want  int32
	}{
		{"a player", Hooks{}, func(r *rig) { r.player(foeID, "owner", Point{X: 30}, 1, 0) }, foeID, foeID},
		{"the owner of a summon fought first", first, func(r *rig) {
			r.player(foeID, "owner", Point{X: 30}, 1, 0)
			r.summon(summonID, "owner", Point{X: 30}, 1, 0)
		}, foeID, summonID},
		{"a summon of a flagged owner the bot fights", Hooks{}, func(r *rig) {
			r.player(foeID, "owner", Point{X: 30}, 1, 0)
			r.summon(summonID, "owner", Point{X: 30}, 1, 0)
		}, summonID, foeID},
		{"a summon of an owner the bot may not fight", Hooks{}, func(r *rig) {
			r.player(foeID, "owner", Point{X: 30}, 0, 0)
			r.summon(summonID, "owner", Point{X: 30}, 1, 0)
		}, summonID, summonID},
		{"a summon whose owner is out of sight", Hooks{}, func(r *rig) { r.summon(summonID, "owner", Point{X: 30}, 1, 0) }, summonID, summonID},
		{"a monster", Hooks{}, func(r *rig) { r.mob(mobID, Point{X: 30}) }, mobID, mobID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, flagged, zones{}, tt.hooks)
			tt.setup(r)
			if got := r.p.StandIn(tt.id, t0); got != tt.want {
				t.Errorf("StandIn = %d, want %d", got, tt.want)
			}
		})
	}
}

// TestSummonOwner: the owner is the one in sight the bot may fight, not a
// summon's own flag.
func TestSummonOwner(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
	r.player(foeID, "owner", Point{X: 30}, 1, 0)
	r.summon(summonID, "owner", Point{X: 30}, 0, 0)
	r.mob(mobID, Point{X: 30})
	if got := r.p.SummonOwner(summonID, t0); got != foeID {
		t.Errorf("SummonOwner = %d, want %d", got, foeID)
	}
	if got := r.p.SummonOwner(mobID, t0); got != 0 {
		t.Errorf("SummonOwner of a monster = %d, want none", got)
	}
	if got := r.p.OwnerName(summonID); got != "owner" {
		t.Errorf("OwnerName = %q, want owner", got)
	}
	if got := r.p.OwnerName(mobID); got != "" {
		t.Errorf("OwnerName of a monster = %q, want none", got)
	}
	r.feed(botclient.RelationChanged{ObjectID: foeID}, t0)
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: "owner", Pos: Point{X: 30}}, t0)
	if got := r.p.SummonOwner(summonID, t0); got != 0 {
		t.Errorf("SummonOwner of an owner the bot may not fight = %d, want none", got)
	}
}

// TestSupportAllowed: a duel never supports its opponent or a flagged
// player, a party duel no member frozen at 1 HP, an arena everyone, and else
// the persona's policy.
func TestSupportAllowed(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)
	r.player(thirdID, "third", Point{X: 30}, 1, 0)
	flaggedMate, cleanMate := r.w.Object(thirdID), r.w.Object(foeID)
	if r.p.SupportAllowed(thirdID, flaggedMate, t0) != r.persona.PvP.MaySupport(flaggedMate) {
		t.Error("outside a duel and an arena the policy decides")
	}
	r.duelFighting()
	now := at(7 * time.Second)
	if r.p.SupportAllowed(foeID, cleanMate, now) {
		t.Error("the duel opponent is supported")
	}
	if r.p.SupportAllowed(thirdID, flaggedMate, now) {
		t.Error("a flagged player is supported in a duel")
	}
	r.player(thirdID+1, "clean", Point{X: 30}, 0, 0)
	if !r.p.SupportAllowed(thirdID+1, r.w.Object(thirdID+1), now) {
		t.Error("a clean player is not supported in a duel")
	}

	party := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	party.player(thirdID, "mate", Point{X: 30}, 0, 0)
	party.w.Party = botclient.Party{LeaderID: thirdID, Members: map[int32]*botclient.PartyMate{thirdID: {PartyMember: botclient.PartyMember{HP: 1, MaxHP: 100}}}}
	party.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1PartyDuel, Text: [2]string{foeName}}, t0)
	party.feed(botclient.ExDuelStart{}, at(5*time.Second))
	party.feed(botclient.ExDuelUpdateUserInfo{ObjectID: foeID, HP: 100, MaxHP: 100}, at(6*time.Second))
	if party.p.Duel(at(7*time.Second)).Phase != DuelFighting {
		t.Fatalf("the party duel is in phase %v", party.p.Duel(at(7*time.Second)).Phase)
	}
	if party.p.SupportAllowed(thirdID, party.w.Object(thirdID), at(7*time.Second)) {
		t.Error("a member frozen at 1 HP is supported")
	}
	party.w.Party.Members[thirdID].HP = 50
	if !party.p.SupportAllowed(thirdID, party.w.Object(thirdID), at(7*time.Second)) {
		t.Error("a member on its feet is not supported")
	}

	in := newRig(t, botclient.PvPPolicy{}, arena, Hooks{})
	in.player(foeID, foeName, Point{X: 30}, 1, 0)
	if !in.p.SupportAllowed(foeID, in.w.Object(foeID), t0) {
		t.Error("a flagged player is not supported in an arena")
	}
}
