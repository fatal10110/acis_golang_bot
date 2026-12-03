package botclient

import (
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestGearRoleHealSps checks gearRole gives a support's heal its healSps
// entry (#1022, datapack.HealSpsTable.Entry): the entry of the heal's id
// and known level, else the one of its magic level; none without one.
func TestGearRoleHealSps(t *testing.T) {
	heal := datapack.Skill{Type: "HEAL", OperateType: "ACTIVE", Power: 200, HitTime: 5 * time.Second, ReuseDelay: 2 * time.Second, MPConsume: 30, MagicLevel: 12}
	byLevel := datapack.HealSpsTable{
		{MagicLevel: 7, Correction: 27, NeededMAtk: 20},
		{MagicLevel: 14, Correction: 42, NeededMAtk: 30},
	}
	bySkill := append(datapack.HealSpsTable{{SkillID: skillHeal, SkillLevel: 5, Correction: 50, NeededMAtk: 40}}, byLevel...)
	for _, tt := range []struct {
		name  string
		table datapack.HealSpsTable
		want  charmodel.SpsCorrection
	}{
		{"by magic level", byLevel, charmodel.SpsCorrection{Correction: 27, NeededMAtk: 20}},
		{"by skill level", bySkill, charmodel.SpsCorrection{Correction: 50, NeededMAtk: 40}},
		{"no entry", nil, charmodel.SpsCorrection{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newModelBrain(t, classElvenElder, 44, RoleSupport, []KnownSkill{{ID: skillHeal, Level: 5}}, nil)
			m := b.cfg.Travel
			m.skills = maps.Clone(m.skills)
			m.skills[datapack.SkillRef{ID: skillHeal, Level: 5}] = heal
			m.healSps = tt.table
			role, tank := b.gearRole()
			if tank || role.Kind != charmodel.Support || role.HealSps != tt.want {
				t.Errorf("gearRole = %+v, tank %v; want the heal's healSps %+v", role, tank, tt.want)
			}
		})
	}
}

// TestGearRoleHealSpsShipped checks the healers' heal rows against the
// shipped datapack (#1022): gearRole gives each healer's heal the
// healSps.xml entry of its magic level (the Bishop's Greater Battle Heal
// level 6 at magicLvl 44, the Elder's and the Cleric's heals at 35 and
// between 14 and 34). It skips without BOT_DATAPACK_XML.
func TestGearRoleHealSpsShipped(t *testing.T) {
	for _, tt := range []struct {
		name  string
		class int32
		level int32
		want  charmodel.SpsCorrection
	}{
		{"Bishop 44", classBishop, 44, charmodel.SpsCorrection{Correction: 135, NeededMAtk: 230}},
		{"Elven Elder 44", classElvenElder, 44, charmodel.SpsCorrection{Correction: 103, NeededMAtk: 120}},
		{"Cleric 30", classCleric, 30, charmodel.SpsCorrection{Correction: 42, NeededMAtk: 30}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := shippedBrain(t, tt.class, tt.level, RoleSupport, false, 0)
			role, tank := b.gearRole()
			if tank || role.Kind != charmodel.Support || role.HealSps != tt.want {
				t.Errorf("gearRole = %+v, tank %v; want the heal's healSps %+v", role, tank, tt.want)
			}
		})
	}
}
