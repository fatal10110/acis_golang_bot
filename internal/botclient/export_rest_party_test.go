package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// The seam of the specs of the party's rest rules (spec_rest_party_test.go): a
// healer's class for a leader's crew, a summoner's summon, and the rest rule
// craft starts.

// The summoner and the summon its kit casts; and a Dark Avenger with its
// sustain step and combat toggle.
const (
	ClassWarlock         int32 = 14
	SkillSummonKatTheCat       = skillSummonKatTheCat
	ClassDarkAvenger     int32 = 6
	SkillDrainHealth           = skillDrainHealth
	SkillShieldFortress        = skillShieldFortress
)

// SummonerTravel is the game data that lets a warlock summon its cat, for
// MP alone.
func SummonerTravel() *TravelMap {
	m := FixtureTravelMap()
	m.skills = map[datapack.SkillRef]datapack.Skill{{ID: skillSummonKatTheCat, Level: 1}: {Type: "SUMMON", Target: "SELF", MPConsume: 5}}
	return m
}

// RestPartyTravel is RestSpotTravel with the class templates of a leader's
// members: a human fighter, and a human mystic who heals with Heal at 17 MP a
// cast (humanMysticTmpl).
func RestPartyTravel() *TravelMap {
	m := RestSpotTravel(16)
	m.classes = map[int32]datapack.Class{0: humanFighterTmpl, ClassHumanMystic: humanMysticTmpl}
	m.skills[datapack.SkillRef{ID: skillHeal, Level: 4}] = healLevel4
	return m
}

// CraftRest starts the rest rule craft starts short of a recipe's MP.
func CraftRest(b *Brain) { b.resting = true }
