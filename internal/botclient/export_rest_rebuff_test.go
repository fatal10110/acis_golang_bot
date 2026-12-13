package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The seam of the specs of a buffer's rest (spec_rest_rebuff_test.go): the
// buffers, their buffs and the game data to price a rebuff.

// An orc shaman and two of its chants, and a sword singer and two of its
// songs.
const (
	ClassOrcShaman      = classOrcShaman
	ClassSwordSinger    = classSwordSinger
	SkillChantBattle    = skillChantBattle
	SkillChantShielding = skillChantShielding
	SkillSongOfWarding  = skillSongOfWarding
	SkillSongOfWind     = skillSongOfWind
)

// RebuffTravel is FixtureTravelMap with skills, each at level 1, as its whole
// skill table.
func RebuffTravel(skills map[int32]datapack.Skill) *TravelMap {
	m := FixtureTravelMap()
	m.skills = make(map[datapack.SkillRef]datapack.Skill, len(skills))
	for id, sk := range skills {
		m.skills[datapack.SkillRef{ID: id, Level: 1}] = sk
	}
	return m
}
