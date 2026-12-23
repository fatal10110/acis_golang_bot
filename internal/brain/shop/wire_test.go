package shop

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// TestWire checks the hooks of the packages below that the shop owns: loot's
// Keeps is KeepsItem, the death penalty's Floor is the supplies tier's floor and
// shots' NextWeapon is the shop's, read at call time.
func TestWire(t *testing.T) {
	r := newRig(t, nil)
	r.bag(adena(100000))
	l := loot.New(loot.Deps{World: r.w, Persona: r.p, Cfg: &botclient.BrainConfig{Persona: *r.p, Travel: r.tm}, Meter: r.meter, Shots: r.shots})
	r.s.Wire(l, r.dp, r.shots)

	if l.Hooks().Keeps == nil || !l.Hooks().Keeps(stack(soe, 1)) || l.Hooks().Keeps(stack(6099, 1)) {
		t.Error("loot's Keeps is not the shop's KeepsItem")
	}
	if r.dp.Hooks().Floor == nil || r.dp.Hooks().Floor() != r.s.Floor(needs.TierSupplies) || r.dp.Hooks().Floor() != 1000 {
		t.Errorf("the death penalty's Floor is not the supplies tier's floor")
	}
	if r.shots.Hooks().NextWeapon == nil || r.shots.Hooks().NextWeapon().ObjectID != 0 {
		t.Error("shots' NextWeapon is not the shop's, or a gear-less shop names a weapon")
	}
	next := botclient.Item{ObjectID: 7, TemplateID: bowD, Count: 1}
	r.s.Hooks().NextWeapon = func() botclient.Item { return next }
	if got := r.shots.Hooks().NextWeapon(); got != next {
		t.Errorf("NextWeapon = %v, want the hook set after Wire: it is read at call time", got)
	}
	r.s.Hooks().MemberFees = func() int64 { return 500 }
	if got := r.dp.Hooks().Floor(); got != 1500 {
		t.Errorf("Floor = %d, want the reserve with the fees set after Wire", got)
	}

	// A feature that is off has no hook to set: each package may be nil.
	r.s.Wire(nil, nil, nil)
	r.s.Wire(l, nil, nil)
}

// TestKeepsItemSupersetOfLoot checks that every item loot keeps without the shop
// (Hooks.Keeps unset: loot's keepsForKit and its own list) the shop keeps too.
func TestKeepsItemSupersetOfLoot(t *testing.T) {
	const holds = int32(6200)
	r := newRig(t, func(p *botclient.Persona) {
		p.Shop.Keep = []int32{6201}
		p.Potions = []int32{6202}
		p.Shots = []int32{6203}
		p.Shop.Restock = []botclient.Restock{{Item: lesser, Min: 5, Max: 20}}
		p.Recover.LiftDeathPenalty = true
		p.PvP.CureStock = 5
		p.Supply.Extra = func(*botclient.World) map[int32]int32 { return map[int32]int32{6204: 10} }
	})
	r.kit = botclient.ClassKit{Heals: []botclient.Heal{{Skill: skillHeal}}, Summons: []int32{skillSummon}}
	r.kit.Gear.BuffPotion = 6205
	r.know(skillHeal, skillSummon)
	r.tm.Shadows()[6206] = true
	r.p.Holds = func(_ *botclient.World, it botclient.Item) botclient.Hold {
		return botclient.Hold{Keep: it.TemplateID == holds}
	}
	r.bag(adena(1), wielding(bow, 0x4000))
	for _, id := range []int32{
		adenaID, soe, 6201, 6202, 6203, lesser, 6206, view.RecoveryScroll(1), 6204, 6205, arrow, spiritOre, crystalD, holds,
		1831, // an antidote: the PvP cure stock keeps it
	} {
		it := botclient.Item{ObjectID: 900 + id, TemplateID: id, Count: 1}
		if !r.s.KeepsItem(it) {
			t.Errorf("template %d is kept by loot without the shop, not by the shop", id)
		}
	}
}
