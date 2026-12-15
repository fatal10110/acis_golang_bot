package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestReportedRates checks the reported profile carries the reuse and blow
// rates of the bot's passive skills, the effects on it and the armor set it
// completes (#1268): UserInfo reports none.
func TestReportedRates(t *testing.T) {
	const quickRecovery, song, plainBuff, setSkill = 164, 364, 1204, 3509
	const shirt, legs, helmet = 354, 381, 2413
	mul := func(stat string, v float64) []datapack.StatFunc {
		return []datapack.StatFunc{{Op: "mul", Stat: stat, Value: v}}
	}
	b := newGearBrain(t, 0)
	m := b.cfg.Travel
	m.classes = map[int32]datapack.Class{b.world.Self.ClassID: {ID: b.world.Self.ClassID}}
	m.skills = map[datapack.SkillRef]datapack.Skill{
		{ID: quickRecovery, Level: 3}: {Funcs: mul("mReuse", 0.8)},
		{ID: song, Level: 1}:          {Effects: []datapack.Effect{{Name: "Buff", Funcs: mul("pReuse", 0.7)}}},
		{ID: plainBuff, Level: 1}:     {Effects: []datapack.Effect{{Name: "Buff", Funcs: mul("runSpd", 1.3)}}},
		{ID: setSkill, Level: 1}:      {Funcs: mul("mReuse", 0.5)},
	}
	m.sets = map[int32]armorSet{shirt: {pieces: [slotCount]int32{slotBody: shirt, slotLegs: legs, slotHead: helmet}, skill: setSkill}}
	wear := func(items ...Item) {
		b.world.Inventory.Items = map[int32]Item{}
		for _, it := range items {
			b.world.Inventory.Items[it.ObjectID] = it
		}
	}
	piece := func(obj, id, part int32) Item {
		return Item{ObjectID: obj, TemplateID: id, Count: 1, Equipped: true, BodySlot: part}
	}
	check := func(when string, reuse, magic float64) {
		t.Helper()
		if p := b.reported(); p.ReuseRate != reuse || p.MagicReuseRate != magic || p.BlowRate != 0 {
			t.Errorf("%s: rates = %v %v %v, want %v %v 0", when, p.ReuseRate, p.MagicReuseRate, p.BlowRate, reuse, magic)
		}
	}
	check("no skills", 0, 0)
	b.world.Apply(SkillList{Skills: []KnownSkill{{ID: quickRecovery, Level: 3, Passive: true}}}, t0)
	check("Quick Recovery", 0, 0.8)
	b.world.Buffs, b.world.BuffLevels = Buffs{song: t0, plainBuff: t0}, map[int32]int32{song: 1, plainBuff: 1}
	check("under the song", 0.7, 0.8)
	if got := b.buffRates(); len(got) != 1 || got[0].Stat != "pReuse" {
		t.Errorf("buffRates = %+v, want the song's pReuse only", got)
	}
	b.world.Buffs, b.world.BuffLevels = nil, nil
	check("the song over", 0, 0.8)
	wear(piece(1, shirt, partChest), piece(2, legs, partLegs))
	check("the set short of its helmet", 0, 0.8)
	wear(piece(1, shirt, partChest), piece(2, legs, partLegs), piece(3, helmet, partHead))
	check("the set completed under the same shirt", 0, 0.4)
	wear(piece(1, shirt, partChest), piece(3, helmet, partHead))
	check("the legs taken off", 0, 0.8)
}
