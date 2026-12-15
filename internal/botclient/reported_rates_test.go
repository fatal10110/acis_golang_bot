package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestReportedRates checks the reported profile carries the reuse and blow
// rates of the bot's passive skills and the effects on it (#1268): UserInfo
// reports none.
func TestReportedRates(t *testing.T) {
	const quickRecovery, song, plainBuff = 164, 364, 1204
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
}
