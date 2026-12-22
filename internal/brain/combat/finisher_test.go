package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const blaze = int32(1220)

// finisherMap is a travel map whose template 20001 has 1000 HP and 100 M.Def,
// Blaze (power 20, 20 MP) and Wind Strike (power 10, 10 MP) magic nukes: at the
// bot's 100 M.Atk Blaze deals about twice what Wind Strike does.
func finisherMap() *botclient.TravelMap {
	return botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
		NPCs: map[int32]datapack.NPC{20001: {Type: "Monster", Level: 10, Combat: datapack.Combat{HP: 1000, MDef: 100}}},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: blaze, Level: 1}:      {ID: blaze, Type: "MDAM", Power: 20, Magic: true, MPConsume: 20, CastRange: 600},
			{ID: windStrike, Level: 1}: {ID: windStrike, Type: "MDAM", Power: 10, Magic: true, MPConsume: 10, CastRange: 600},
		},
	}, botclient.SupplyConfig{})
}

// TestFinisher checks the attack pass casts the cheapest ready magic attack that
// kills the monster by the model with the persona's margin, and keeps the
// rotation order (Blaze before Wind Strike) otherwise and on a player (#979).
func TestFinisher(t *testing.T) {
	// The model's damage of the two nukes sets the HP left that each kills with
	// the margin: Wind Strike kills up to ws, Blaze up to bl.
	probe := newRig(t, nil, Point{}, &botclient.Persona{BlacklistFor: time.Minute}, finisherMap(), Hooks{})
	probe.know(blaze, windStrike)
	probe.w.Self.MAtk = 100
	bot := charmodel.Fighter{Profile: (&botclient.Reported{}).Of(probe.w, probe.c.travel)}
	mob, _ := probe.c.travel.MonsterOf(20001)
	dmg := func(skill int32) float64 {
		sk, _ := view.SkillData(probe.w, probe.c.travel, skill)
		return charmodel.SkillDamage(bot, sk, charmodel.Fighter{Profile: mob})
	}
	// HP left is a share of the template's HP, which the object reports as 1000.
	share := 1000 / mob.MaxHP
	ws, bl := int32(dmg(windStrike)/1.1*share), int32(dmg(blaze)/1.1*share)
	if ws <= 10 || bl < 2*ws-5 || bl > 2*ws+5 {
		t.Fatalf("the model's kills are Wind Strike %d and Blaze %d, want about 1:2", ws, bl)
	}
	for _, tt := range []struct {
		name  string
		hp    int32 // of 1000; 0 unseen
		setup func(r *rig)
		want  int32
	}{
		{"Wind Strike kills", ws / 2, nil, windStrike},
		{"80% left, rotation order", 800, nil, blaze},
		{"margin boundary, kills", ws, nil, windStrike},
		{"margin boundary, short", ws + 1, nil, blaze},
		{"only Blaze kills", bl, nil, blaze},
		{"Wind Strike cooling", ws / 2, func(r *rig) { r.w.HoldSkill(windStrike, at(time.Minute)) }, blaze},
		{"hp unseen counts as full", 0, nil, blaze},
		{"no travel map", ws / 2, func(r *rig) { r.c.travel = nil }, blaze},
		{"no template", ws / 2, func(r *rig) { r.w.Objects[mobID].NPCID = 777 }, blaze},
		{"no M.Atk reported", ws / 2, func(r *rig) { r.w.Self.MAtk = 0 }, blaze},
		{"margin off", ws / 2, func(r *rig) { r.p.FinisherMargin = 0 }, blaze},
		{"wider margin", ws, func(r *rig) { r.p.FinisherMargin = 1.2 }, blaze},
		{"a charged spiritshot doubles the bot's M.Atk", ws + ws/4, func(r *rig) {
			r.w.Inventory.Items = map[int32]botclient.Item{1: {ObjectID: 1, TemplateID: 5790, Count: 10}}
			r.w.Inventory.AutoShots = map[int32]bool{5790: true}
		}, windStrike},
		{"a spiritshot off", ws + ws/4, func(r *rig) {
			r.w.Inventory.Items = map[int32]botclient.Item{1: {ObjectID: 1, TemplateID: 5790, Count: 10}}
			r.w.Inventory.AutoShots = map[int32]bool{5790: false}
		}, blaze},
		{"a player", ws / 2, func(r *rig) { r.w.Objects[mobID].Kind = botclient.KindPlayer }, blaze},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := &botclient.Persona{BlacklistFor: time.Minute, FinisherMargin: 1.1}
			r := newRig(t, nil, Point{}, p, finisherMap(), Hooks{})
			r.mob(mobID, Point{X: 100})
			r.w.Target = mobID
			r.know(blaze, windStrike)
			r.w.Self.MAtk = 100
			if tt.hp > 0 {
				r.w.Objects[mobID].HP, r.w.Objects[mobID].MaxHP = tt.hp, 1000
			} else {
				r.w.Objects[mobID].HP, r.w.Objects[mobID].MaxHP = 0, 0
			}
			if tt.setup != nil {
				tt.setup(r)
			}
			rot := []botclient.Step{{Skill: blaze, Target: botclient.TargetEnemy}, {Skill: windStrike, Target: botclient.TargetEnemy}}
			a, ok := r.c.RotationCast(mobID, rot, false, at(time.Second))
			if !ok || a.Kind() != botclient.ActCast || a.Skill() != tt.want || a.Object() != mobID {
				t.Errorf("RotationCast = kind %v skill %d object %d ok %v, want a cast of %d on the target", a.Kind(), a.Skill(), a.Object(), ok, tt.want)
			}
		})
	}
}

// TestFinisherUnderReserve: under the MP reserve the finisher casts nothing,
// and neither does an attack pass.
func TestFinisherUnderReserve(t *testing.T) {
	p := &botclient.Persona{BlacklistFor: time.Minute, FinisherMargin: 1.1}
	r := newRig(t, nil, Point{}, p, finisherMap(), Hooks{})
	r.mob(mobID, Point{X: 100})
	r.know(blaze, windStrike)
	r.w.Self.MAtk = 100
	r.w.Objects[mobID].HP = 10
	rot := []botclient.Step{{Skill: blaze, Target: botclient.TargetEnemy}, {Skill: windStrike, Target: botclient.TargetEnemy}}
	if _, ok := r.c.RotationCast(mobID, rot, true, at(time.Second)); ok {
		t.Error("an attack goes under the MP reserve")
	}
}
