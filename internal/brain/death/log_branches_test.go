package death

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDiedRecordDebuffs holds the debuffs of the record: the bot's own poison
// and bleed effects at its death, by skill id as skill:KIND, with an expired
// effect, a buff and a skill the travel map does not know left out.
func TestDiedRecordDebuffs(t *testing.T) {
	r := newRig(t)
	r.cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: 4082, Level: 2}: {Type: "POISON"},
			{ID: 4001, Level: 1}: {Type: "DOT", Effects: []datapack.Effect{{EffectType: "BLEED"}}},
			{ID: 4084, Level: 1}: {Type: "POISON"},
			{ID: 1204, Level: 1}: {Type: "BUFF"},
		},
	}, botclient.SupplyConfig{})
	r.w.Apply(botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{
		{SkillID: 4082, Level: 2, Left: time.Minute},
		{SkillID: 4001, Level: 1, Permanent: true},
		{SkillID: 4084, Level: 1, Left: 5 * time.Second},
		{SkillID: 1204, Level: 1, Left: time.Minute},
		{SkillID: 9999, Level: 1, Left: time.Minute},
	}}, t0)
	r.die(at(10 * time.Second))
	if got := r.one("bot: died")["debuffs"]; got != "4001:BLEED,4082:POISON" {
		t.Errorf("debuffs = %q, want the bleed and the poison in skill order", got)
	}
}

// TestDiedRecordSpotMonster holds the killer's level: the level the spot the
// bot farms gives its monster (Monsters, then Mobs, then the escorts in
// Minions; npc_of_spot true), and none from a monster the spot does not spawn
// (npc_of_spot false).
func TestDiedRecordSpotMonster(t *testing.T) {
	r := newRig(t)
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{
		Maker: "wolves", MinLevel: 10, MaxLevel: 12,
		Monsters: []datapack.Mob{{NPCID: wolfNPC, Level: 14}}, Mobs: []datapack.Mob{{NPCID: boarNPC, Level: 9}},
		Minions: []datapack.Mob{{NPCID: 20004, Level: 11}, {NPCID: wolfNPC, Level: 3}},
	}}, 1)
	r.spots = spots.New(spots.Deps{World: r.w, Persona: r.persona, Cfg: r.cfg, Build: r.build})
	r.rebuild()
	r.settle()
	if _, err := r.spots.GoTo("wolves", t0); err != nil {
		t.Fatal(err)
	}
	r.killedBy(wolfID, wolfNPC, at(time.Minute))
	r.killedBy(boarID, boarNPC, at(2*time.Minute))
	r.killedBy(0x20000003, 20003, at(3*time.Minute))
	r.killedBy(0x20000004, 20004, at(4*time.Minute))
	got := r.records("bot: died")
	if len(got) != 4 {
		t.Fatalf("%d records, want 4", len(got))
	}
	for i, want := range []struct {
		npc, level float64
		ofSpot     bool
	}{{float64(wolfNPC), 14, true}, {float64(boarNPC), 9, true}, {20003, 0, false}, {20004, 11, true}} {
		rec := got[i]
		if rec["spot"] != "wolves" || rec["npc"] != want.npc || rec["npc_level"] != want.level || rec["npc_of_spot"] != want.ofSpot {
			t.Errorf("record %d = spot %v npc %v level %v of spot %v, want wolves %v %v %v",
				i, rec["spot"], rec["npc"], rec["npc_level"], rec["npc_of_spot"], want.npc, want.level, want.ofSpot)
		}
	}
}

// TestDiedRecordSummonOwner holds the killer's name when a summon hit hardest:
// its owner by the title of its NPCInfo, not the summon's own name.
func TestDiedRecordSummonOwner(t *testing.T) {
	r := newRig(t)
	r.pvp = pvp.New(pvp.Deps{World: r.w, Persona: r.persona, Cfg: r.cfg})
	r.rebuild()
	const summonID = int32(0x20000009)
	info := botclient.NPCInfo{ObjectID: summonID, NPCID: 14001, Name: "Kat", Title: "Owner", Summon: true, Attackable: true, Pos: botclient.Point{X: 30}}
	r.w.Apply(info, t0)
	r.pvp.Keep(info, t0)
	r.w.Apply(botclient.CharInfo{ObjectID: foeID, Name: "Foe", Pos: botclient.Point{X: 20}}, t0)
	r.w.Apply(botclient.Attack{AttackerID: foeID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 10}}}, at(-time.Second))
	r.w.Apply(botclient.Attack{AttackerID: summonID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 80}}}, at(-time.Second))
	r.die(t0)
	rec := r.one("bot: died")
	if rec["player"] != "Owner" || rec["npc"] != 0.0 {
		t.Errorf("record player %v npc %v, want the summon's owner and no NPC", rec["player"], rec["npc"])
	}
}
