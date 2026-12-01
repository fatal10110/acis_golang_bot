package botclient

import (
	"os"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestGearLoopShipped checks #944's recorded wardrobes against the shipped
// datapack for every class, at levels 5 to 35 in the Damage and Support
// roles, scored by the model and by StatWeights: never does each chest
// beat the other (upgrade), the set plan's path (wearSet) included. It
// skips without BOT_DATAPACK_XML.
func TestGearLoopShipped(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	shipped, err := shippedTravel()
	if err != nil {
		t.Fatal(err)
	}
	wardrobes := []struct {
		name string
		a, b int32
		rest []Item
	}{
		{"hz19", mithrilPlate, brigandineTunic, []Item{wornAt(2, mithrilGaiters, partLegs), wornAt(3, bronzeHelmet, partHead), wornAt(4, kiteShield, partLHand)}},
		{"hz23", devotionTunic, knowledgeTunic, []Item{wornAt(2, devotionStockings, partLegs), wornAt(3, leatherHelmet, partHead)}},
	}
	classes := slices.Sorted(func(yield func(int32) bool) {
		for id := range shipped.classes {
			if !yield(id) {
				return
			}
		}
	})
	// beats reports whether carried cand beats worn chest for a bot of
	// class at level in role.
	beats := func(rest []Item, worn, cand, class, level int32, role Role, model bool) bool {
		m := *shipped
		if !model {
			m.refMobs = nil
		}
		b := newGearBrain(t, 0, append(slices.Clone(rest), wornAt(1, worn, partChest), carried(11, cand, partChest))...)
		b.persona.Gear.Classes = nil
		b.persona.Role = role
		b.world.Self.ClassID, b.world.Self.Level = class, level
		tree := make(map[int32]int)
		for _, g := range m.classes[class].Skills {
			if g.MinLevel <= int(level) && g.Level > tree[g.ID] {
				tree[g.ID] = g.Level
			}
		}
		var known []KnownSkill
		for id, lvl := range tree {
			sk := m.skills[datapack.SkillRef{ID: id, Level: int32(lvl)}]
			known = append(known, KnownSkill{ID: id, Level: int32(lvl), Passive: sk.OperateType == "PASSIVE"})
		}
		b.world.Apply(SkillList{Skills: known}, t0)
		b.cfg.Travel = &m
		w := b.worn()
		return b.upgrade(b.world.Inventory.Items[11], &w)
	}
	for _, wd := range wardrobes {
		loops := 0
		for _, class := range classes {
			for level := int32(5); level <= 35; level += 5 {
				for _, role := range []Role{RoleDamage, RoleSupport} {
					for _, model := range []bool{true, false} {
						if beats(wd.rest, wd.a, wd.b, class, level, role, model) && beats(wd.rest, wd.b, wd.a, class, level, role, model) {
							if loops++; loops <= 3 {
								t.Errorf("%s: class %d level %d %v (model %v): %d and %d each beat the other", wd.name, class, level, role, model, wd.a, wd.b)
							}
						}
					}
				}
			}
		}
		if loops > 3 {
			t.Errorf("%s: %d loops in all", wd.name, loops)
		}
	}
}
