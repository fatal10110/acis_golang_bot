package loot

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
)

// kitRig is a rig whose build is kit k, with the bot knowing skills at level 1
// and a servitor built over the same world, as the kernel wires them.
func kitRig(t *testing.T, k botclient.ClassKit, skills ...int32) *rig {
	t.Helper()
	r := newRig(t, nil)
	r.build = facts.Build{Build: botclient.Build{Kit: k}}
	known := make([]botclient.KnownSkill, 0, len(skills))
	for _, id := range skills {
		known = append(known, botclient.KnownSkill{ID: id, Level: 1})
	}
	r.w.Apply(botclient.SkillList{Skills: known}, t0)
	r.servitor = servitor.New(servitor.Deps{
		World: r.w, Persona: r.p, Travel: r.cfg.Travel, Build: func() facts.Build { return r.build },
	})
	return r
}

// TestKeepsOfTheKit holds the consumables the keep without a shop answers for
// the build: the arrows of the wielded bow, the reagent of a skill of the kit
// the bot knows (a summon's whole life among them) and the build's buff potion;
// not an arrow of a bow the bot does not wield, a reagent of a skill it does
// not know or of none in its kit.
func TestKeepsOfTheKit(t *testing.T) {
	wield := func(r *rig) {
		r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
			State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x50000009, TemplateID: bowTpl, Count: 1, Equipped: true},
		}}}, t0)
	}
	for _, tt := range []struct {
		name  string
		kit   botclient.ClassKit
		known []int32
		setup func(*rig)
		id    int32
		want  bool
	}{
		{name: "the arrows of the wielded bow", setup: wield, id: arrowTpl, want: true},
		{name: "arrows with no bow wielded", id: arrowTpl},
		{name: "the buff potion of the build", kit: botclient.ClassKit{Gear: botclient.GearClass{BuffPotion: buffPotion}}, id: buffPotion, want: true},
		{name: "a potion the build does not use", id: buffPotion},
		{name: "the reagent of a rotation skill", kit: botclient.ClassKit{Rotation: []botclient.Step{{Skill: castSkill}}}, known: []int32{castSkill}, id: oreTpl, want: true},
		{name: "the reagent of a buff", kit: botclient.ClassKit{Buffs: []botclient.Buff{{Skill: castSkill}}}, known: []int32{castSkill}, id: oreTpl, want: true},
		{name: "the reagent of a skill not known", kit: botclient.ClassKit{Rotation: []botclient.Step{{Skill: castSkill}}}, id: oreTpl},
		{name: "the reagent of a skill outside the kit", known: []int32{castSkill}, id: oreTpl},
		{name: "the crystal of a summon", kit: botclient.ClassKit{Summons: []int32{summonSkill}}, known: []int32{summonSkill}, id: crystalTpl, want: true},
		{name: "the crystal of a corpse summon", kit: botclient.ClassKit{Corpse: botclient.CorpseKit{Summons: []int32{summonSkill}}}, known: []int32{summonSkill}, id: crystalTpl, want: true},
		{name: "the crystal of a summon not known", kit: botclient.ClassKit{Summons: []int32{summonSkill}}, id: crystalTpl},
		{name: "nothing", id: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := kitRig(t, tt.kit, tt.known...)
			if tt.setup != nil {
				tt.setup(r)
			}
			if got := r.loot().keeps(Item{TemplateID: tt.id}); got != tt.want {
				t.Errorf("keeps(%d) = %v, want %v", tt.id, got, tt.want)
			}
		})
	}
}

// TestKeepsOfTheKitServitorOff holds that a summon's crystals are not kept
// while servitor is off: nothing prices their life.
func TestKeepsOfTheKitServitorOff(t *testing.T) {
	r := kitRig(t, botclient.ClassKit{Summons: []int32{summonSkill}}, summonSkill)
	r.servitor = nil
	if r.loot().keeps(Item{TemplateID: crystalTpl}) {
		t.Error("the crystal of a summon is kept with servitor off")
	}
}

// TestOverweightKeepsTheArrows holds that the weight recovery of an archer
// never drops the arrows of its bow, though they are its heaviest stack: the
// server refuses every attack of a bow with none.
func TestOverweightKeepsTheArrows(t *testing.T) {
	for _, wields := range []bool{true, false} {
		r := loaded(t, 1000, Hooks{})
		r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x50000008, TemplateID: arrowTpl, Count: 1000}},
			{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x50000009, TemplateID: bowTpl, Count: 1, Equipped: wields}},
		}}, t0)
		want := int32(0x50000008)
		if wields {
			want = 0x50000002
		}
		if got := dropped(r, at(0)); got != want {
			t.Errorf("bow wielded %v: dropped %d, want %d", wields, got, want)
		}
	}
}
