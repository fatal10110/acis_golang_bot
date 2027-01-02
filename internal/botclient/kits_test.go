package botclient

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// TestBishopKitLearnsItsHeals: the Bishop's trainer learns every heal of its row
// (Kit.Skills is the learn order), the Cleric's ahead of the buffs, and they are
// tagged fixed: kept from the Cleric (#1761).
func TestBishopKitLearnsItsHeals(t *testing.T) {
	for _, h := range bishopKit.Heals {
		i := slices.Index(bishopKit.Skills, h.Skill)
		if i < 0 || i > slices.Index(bishopKit.Skills, skillMight) {
			t.Errorf("heal %d is at %d of Skills, want it listed ahead of Might", h.Skill, i)
		}
	}
	for _, id := range []int32{skillHeal, skillBattleHeal, SkillGroupHeal} {
		if !slices.Contains(bishopKit.Fixed, id) {
			t.Errorf("the Cleric's heal %d is not in Fixed", id)
		}
	}
}

// TestBishopClericHealsGearRole: a Support Bishop that knows only the Cleric's
// heals is valued for gear as a healer, not as a tank (#1761).
func TestBishopClericHealsGearRole(t *testing.T) {
	known := []KnownSkill{{ID: skillHeal, Level: 1}, {ID: skillBattleHeal, Level: 1}, {ID: SkillGroupHeal, Level: 1}}
	b := newModelBrain(t, classBishop, 66, RoleSupport, known, nil)
	if role, tank := b.gearRole(); tank || role.Kind != charmodel.Support {
		t.Errorf("gearRole = kind %v, tank %v; want a support healer", role.Kind, tank)
	}
}
