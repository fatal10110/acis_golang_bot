package botclient

import (
	"maps"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The two-bows specs' cast (#1687): the grade D bows of the recorded night, a
// lighter fast one and a heavier slow one, and the arrows they shoot.
const (
	GearBowsFast  int32 = 278 // Gastraphetes
	GearBowsHeavy int32 = 279 // Strengthened Long Bow
	GearBowsArrow       = boneArrow
	// GearBowsStunShot is the Silver Ranger's first killing skill, the one
	// the model values its bow by.
	GearBowsStunShot int32 = 101
)

// GearBowsTravel is game data with the two bows and their arrows, a Silver
// Ranger's class template, its Stunning Shot and a level 40 reference monster:
// what the character model needs to value the bows.
func GearBowsTravel() *TravelMap {
	tmpl := maps.Clone(arrowTemplates)
	bow := func(id int32, pAtk, speed float64, reuse time.Duration) {
		tmpl[id] = datapack.Item{ID: id, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW", Grade: 1, Price: 1000000, Reuse: reuse, Stats: datapack.Stats{PAtk: pAtk, MAtk: 39, PAtkSpd: speed}}
	}
	bow(GearBowsFast, 132, 293, 1500*time.Millisecond)
	bow(GearBowsHeavy, 179, 227, 820*time.Millisecond)
	gear, shopGear := indexGear(tmpl, nil)
	ranger := modelClass(24, 22, 1, 36, 36, 35, 23, 14, 26, 4, 80, 2000)
	return &TravelMap{
		gear: gear, shopGear: shopGear, arrows: indexArrows(tmpl),
		classes: map[int32]datapack.Class{24: ranger},
		skills: map[datapack.SkillRef]datapack.Skill{
			{ID: GearBowsStunShot, Level: 1}: {Type: "PDAM", OperateType: "ACTIVE", Power: 1710, HitTime: 3 * time.Second, CoolTime: time.Second, ReuseDelay: 10 * time.Second, MPConsume: 105},
		},
		refMobs: map[int]charmodel.Profile{40: {MaxHP: 2500, PAtk: 400, MAtk: 200, PAtkSpd: 278, MAtkSpd: 333, Critical: 40, Accuracy: 100, Evasion: 75, PDef: 300, MDef: 250, RunSpeed: 120}},
	}
}
