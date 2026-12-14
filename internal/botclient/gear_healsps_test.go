package botclient

import (
	"maps"
	"testing"
	"time"

	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// healSps is one healSps.xml entry, as a test expects a heal to be corrected
// by; the zero value for none.
type healSps struct {
	correction, neededMAtk float64
}

// healSpsOf is the entry c corrects with, read off the server's table: the
// whole correction with M. Atk to spare, and half the needed M. Atk less of
// it with none.
func healSpsOf(c charmodel.SpsCorrection) healSps {
	full := c.Table.Calculate(c.Skill, c.Level, c.MagicLevel, 1<<20)
	return healSps{full, 2 * (full - c.Table.Calculate(c.Skill, c.Level, c.MagicLevel, 0))}
}

// TestGearRoleHealSps checks gearRole gives a support's heal its healSps
// correction (#1022, skill.HealSpsTable.Calculate): the entry of the heal's
// id and known level, else the one of its magic level; none without one.
func TestGearRoleHealSps(t *testing.T) {
	heal := datapack.Skill{Type: "HEAL", OperateType: "ACTIVE", Power: 200, HitTime: 5 * time.Second, ReuseDelay: 2 * time.Second, MPConsume: 30, MagicLevel: 12}
	table := func(entries ...modelskill.HealSps) *modelskill.HealSpsTable {
		out, err := modelskill.NewHealSpsTable(entries)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	at7 := modelskill.HealSps{MagicLevel: 7, Correction: 27, NeededMAtk: 20}
	at14 := modelskill.HealSps{MagicLevel: 14, Correction: 42, NeededMAtk: 30}
	byLevel := table(at7, at14)
	bySkill := table(modelskill.HealSps{SkillID: modelskill.ID(skillHeal), SkillLevel: 5, Correction: 50, NeededMAtk: 40}, at7, at14)
	for _, tt := range []struct {
		name  string
		table *modelskill.HealSpsTable
		want  healSps
	}{
		{"by magic level", byLevel, healSps{27, 20}},
		{"by skill level", bySkill, healSps{50, 40}},
		{"no entry", nil, healSps{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newModelBrain(t, classElvenElder, 44, RoleSupport, []KnownSkill{{ID: skillHeal, Level: 5}}, nil)
			m := b.cfg.Travel
			m.skills = maps.Clone(m.skills)
			m.skills[datapack.SkillRef{ID: skillHeal, Level: 5}] = heal
			m.healSps = tt.table
			role, tank := b.gearRole()
			if tank || role.Kind != charmodel.Support || healSpsOf(role.HealSps) != tt.want {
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
		want  healSps
	}{
		{"Bishop 44", classBishop, 44, healSps{135, 230}},
		{"Elven Elder 44", classElvenElder, 44, healSps{103, 120}},
		{"Cleric 30", classCleric, 30, healSps{42, 30}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := shippedBrain(t, tt.class, tt.level, RoleSupport, false, 0)
			role, tank := b.gearRole()
			if tank || role.Kind != charmodel.Support || healSpsOf(role.HealSps) != tt.want {
				t.Errorf("gearRole = %+v, tank %v; want the heal's healSps %+v", role, tank, tt.want)
			}
		})
	}
}
