package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The seam of the specs of the MP levels of a rest (spec_rest_levels_test.go):
// a rogue's blow, the toad spot it holds and the game data to price a kill
// there.

// The rogue and the blow it kills with.
const (
	ClassRogue      int32 = 7
	SkillMortalBlow       = skillMortalBlow
)

// RestSpot is a spot of five level 5 toads where the bot enters,
// of a level 20 bot.
func RestSpot() []datapack.Spot {
	s := earnSpot("toads", 0)
	s.MinLevel, s.MaxLevel, s.AggroLevel, s.Aggressive = 20, 20, 0, 0
	return []datapack.Spot{s}
}

// RestSpotTravel is the game data that prices a kill with Mortal Blow, at
// mpCost MP a cast.
func RestSpotTravel(mpCost int32) *TravelMap {
	m := FixtureTravelMap()
	m.skills = map[datapack.SkillRef]datapack.Skill{{ID: skillMortalBlow, Level: 1}: {
		Type: "BLOW", Power: 200, HitTime: 1080 * time.Millisecond, ReuseDelay: 3 * time.Second,
		MPConsume: int(mpCost), BaseLandRate: 100,
	}}
	return m
}
