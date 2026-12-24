package botclient

import "maps"

// The worn-grade demand specs' game data (#1500): a light set of a chest and legs and a sword of
// each grade D to S, priced by grade, on the gear specs' templates, all dropped by one monster but
// the A set, which has no source, as every A set of the datapack has none.

// demandGradeNPC is the monster the fixture's pieces drop from.
const demandGradeNPC int32 = 20990

// DemandGradeChest, DemandGradeLegs and DemandGradeSword are the pieces of grade (1 for D to 5
// for S).
func DemandGradeChest(grade int32) int32 { return 9700 + grade*10 + 1 }
func DemandGradeLegs(grade int32) int32  { return 9700 + grade*10 + 2 }
func DemandGradeSword(grade int32) int32 { return 9700 + grade*10 + 3 }

// DemandGradeUnsourced is the grade whose set has no source (A).
const DemandGradeUnsourced int32 = 4

// DemandGradeTravel is GearSpecTravel with the fixture's gear, sets, prices (1000 a grade for a
// piece) and drops, and no merchant.
func DemandGradeTravel() *TravelMap {
	m := GearSpecTravel()
	m.prices = map[int32]int32{}
	m.sets = map[int32]armorSet{}
	var drops []ItemDrop
	for grade := int32(1); grade <= 5; grade++ {
		maps.Copy(m.gear, map[int32]GearItem{
			DemandGradeChest(grade): {part: partChest, kind: "LIGHT", grade: grade},
			DemandGradeLegs(grade):  {part: partLegs, kind: "LIGHT", grade: grade},
			DemandGradeSword(grade): {part: partRHand, kind: "SWORD", grade: grade},
		})
		var s armorSet
		s.pieces[slotBody], s.pieces[slotLegs] = DemandGradeChest(grade), DemandGradeLegs(grade)
		m.sets[DemandGradeChest(grade)] = s
		for _, id := range []int32{DemandGradeChest(grade), DemandGradeLegs(grade), DemandGradeSword(grade)} {
			m.prices[id] = 1000 * grade
			if grade == DemandGradeUnsourced && id != DemandGradeSword(grade) {
				continue
			}
			drops = append(drops, ItemDrop{item: id, each: 0.01})
		}
	}
	m.drops = map[int32][]ItemDrop{demandGradeNPC: drops}
	return m
}
