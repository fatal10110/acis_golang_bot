package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The seams of the hunter's spec sets (spec_hunter_*_test.go).

// SetSkill adds sk to m's datapack skills as level 1 of skill id.
func SetSkill(m *TravelMap, id int32, sk datapack.Skill) {
	if m.skills == nil {
		m.skills = make(map[datapack.SkillRef]datapack.Skill)
	}
	m.skills[datapack.SkillRef{ID: id, Level: 1}] = sk
}

// SetBuffPotions indexes the buff potions of etc and skills into m.
func SetBuffPotions(m *TravelMap, etc map[int32]datapack.EtcItem, skills map[datapack.SkillRef]datapack.Skill) {
	m.buffPotions, m.stacks = indexBuffPotions(etc, skills)
}

// GoalEmote is a persona goal that plays the emote id whenever it is asked.
func GoalEmote(id int32) func(*World, time.Time) (Action, bool) {
	return func(*World, time.Time) (Action, bool) { return emoteAction(id), true }
}
