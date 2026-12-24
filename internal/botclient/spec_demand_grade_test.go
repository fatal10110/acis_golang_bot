package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Features: gear, demand.
//
// TestSpecDemandGradeAsksTheWearableGrade (#1500) has a customer with Persona.DemandWornGrade
// publish to the ledger, slot by slot, the best grade it can wear that has a source and is above
// what it wears: not the S grade a level 63 bot in A Expertise is 13 levels short of, but the A
// sword and, the A set having no source (as in the datapack), the B set; S from two levels below
// Expertise S (the grade jump's window); nothing of a grade it wears, and nothing below. The
// switch is only the new brain's: the present brain asks the grade above its Expertise whatever
// it wears (the S set and sword of the cases below).
func TestSpecDemandGradeAsksTheWearableGrade(t *testing.T) {
	set := func(grade int32) []int32 {
		return []int32{botclient.DemandGradeChest(grade), botclient.DemandGradeLegs(grade)}
	}
	sword := botclient.DemandGradeSword
	wear := func(armor, weapon int32) []botclient.Item {
		var items []botclient.Item
		if weapon > 0 {
			items = append(items, gearItem(201, sword(weapon), gearRHand, true))
		}
		if armor > 0 {
			items = append(items, gearItem(202, botclient.DemandGradeChest(armor), gearChest, true),
				gearItem(203, botclient.DemandGradeLegs(armor), gearLegs, true))
		}
		return items
	}
	for _, tt := range []struct {
		name          string
		level         int32
		armor, weapon int32   // the grade worn, 0 for none
		want          []int32 // the items asked on the new brain
		off           bool    // the switch off: the grade above the Expertise's, on both brains
	}{
		{"off: level 63 in D gear asks S", 63, 1, 1, append(set(5), sword(5)), true},
		{"off: level 63 in the A set asks S", 63, 4, 4, append(set(5), sword(5)), true},
		{"level 63 in D gear asks the A sword and the B set, not S", 63, 1, 1, append(set(3), sword(4)), false},
		{"level 63 in B armor and a D sword asks the A sword only", 63, 3, 1, []int32{sword(4)}, false},
		{"level 63 in B armor and the A sword asks nothing", 63, 3, 4, nil, false},
		{"level 74, in the window, asks S", 74, 1, 1, append(set(5), sword(5)), false},
		{"level 73 in D gear asks the A sword and the B set, the window is closed", 73, 1, 1, append(set(3), sword(4)), false},
		{"level 74 in the A set asks S", 74, 4, 4, append(set(5), sword(5)), false},
		{"level 63 in the A set asks nothing", 63, 4, 4, nil, false},
		{"level 63 in the S set asks nothing", 63, 5, 5, nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := gearConfig()
			cfg.Travel = botclient.DemandGradeTravel()
			cfg.Market = botclient.NewStoreRegistry([]botclient.Point{{}}, cfg.Travel, 5, 150)
			cfg.Persona.DemandWornGrade = !tt.off
			items := append([]botclient.Item{{ObjectID: 0x30000001, TemplateID: 57, Count: 1_000_000}}, wear(tt.armor, tt.weapon)...)
			s := newSpec(t, cfg)
			s.enter(me(gearClassFighter, tt.level, 0), botclient.ItemList{Items: items},
				botclient.SkillList{Skills: []botclient.KnownSkill{{ID: gearExpertise, Level: 4, Passive: true}}})
			s.played(5 * time.Minute)
			want := tt.want
			if !onNewBrain(t) {
				// Expertise A's next grade, S, worn or not.
				want = append(set(5), sword(5))
			}
			for grade := int32(1); grade <= 5; grade++ {
				for _, id := range append(set(grade), sword(grade)) {
					it, ok := s.gmLedger(cfg.Market, id)
					if asked := slices.Contains(want, id); ok != asked || ok && (it.Units != 1 || it.Source != botclient.SourceDropped) {
						t.Errorf("ledger item %d of grade %d = %+v, %v; asked: %v", id, grade, it, ok, asked)
					}
				}
			}
		})
	}
}
