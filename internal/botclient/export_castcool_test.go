package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The cast cool time's seam: game data with one skill the bot knows at level
// 1, and a shirt to put on, which the bot does only when it is not casting.

// CoolSkill is the skill id of CastCoolTravel.
const CoolSkill = int32(9301)

// CoolShirt is the shirt template of CastCoolTravel.
const CoolShirt = squireShirt

// CastCoolTravel is game data with CoolSkill, a physical skill of the given
// template hit time and cool time, static or not.
func CastCoolTravel(hit, cool time.Duration, static bool) *TravelMap {
	items := map[int32]datapack.Item{CoolShirt: gearTemplates[CoolShirt]}
	gear, shopGear := indexGear(items, nil)
	return &TravelMap{
		gear: gear, shopGear: shopGear, weapons: indexWeapons(items),
		skills: map[datapack.SkillRef]datapack.Skill{
			{ID: CoolSkill, Level: 1}: {ID: CoolSkill, Type: "PDAM", Target: "ONE", Offensive: true, HitTime: hit, CoolTime: cool, StaticHitTime: static},
		},
	}
}
