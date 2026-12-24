package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Features: gear, demand.
//
// TestSpecDemandGradeAsksTheWearableGrade (#1500) has a customer with Persona.DemandWornGrade
// publish to the ledger the pieces of the best grade it can wear and does not wear, slot by slot:
// not the S grade a level 63 bot in A Expertise is 13 levels short of, but the A set and sword; S
// from two levels below Expertise S (the grade jump's window); nothing of a grade it wears, and
// nothing below. The switch is only the new brain's: the present brain asks the grade above its
// Expertise whatever it wears (the S grade of the cases below).
func TestSpecDemandGradeAsksTheWearableGrade(t *testing.T) {
	wears := func(grade int32) []botclient.Item {
		return []botclient.Item{
			gearItem(201, botclient.DemandGradeSword(grade), gearRHand, true),
			gearItem(202, botclient.DemandGradeChest(grade), gearChest, true),
			gearItem(203, botclient.DemandGradeLegs(grade), gearLegs, true),
		}
	}
	for _, tt := range []struct {
		name  string
		level int32
		wears int32 // the grade worn, 0 for none
		want  int32 // the grade asked on the new brain, 0 for none
		off   bool  // the switch off: the grade above the Expertise's, on both brains
	}{
		{"off: level 63 in D gear asks S", 63, 1, 5, true},
		{"off: level 63 in the A set asks S", 63, 4, 5, true},
		{"level 63 in D gear asks A, not S", 63, 1, 4, false},
		{"level 74, in the window, asks S", 74, 1, 5, false},
		{"level 73 in D gear asks A, the window is closed", 73, 1, 4, false},
		{"level 74 in the A set asks S", 74, 4, 5, false},
		{"level 63 in the A set asks nothing", 63, 4, 0, false},
		{"level 63 in the S set asks nothing", 63, 5, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := gearConfig()
			cfg.Travel = botclient.DemandGradeTravel()
			cfg.Market = botclient.NewStoreRegistry([]botclient.Point{{}}, cfg.Travel, 5, 150)
			cfg.Persona.DemandWornGrade = !tt.off
			items := []botclient.Item{{ObjectID: 0x30000001, TemplateID: 57, Count: 1_000_000}}
			if tt.wears > 0 {
				items = append(items, wears(tt.wears)...)
			}
			s := newSpec(t, cfg)
			s.enter(me(gearClassFighter, tt.level, 0), botclient.ItemList{Items: items},
				botclient.SkillList{Skills: []botclient.KnownSkill{{ID: gearExpertise, Level: 4, Passive: true}}})
			s.played(5 * time.Minute)
			want := tt.want
			if !onNewBrain(t) || tt.off {
				want = 5 // Expertise A's next grade, worn or not
			}
			for grade := int32(1); grade <= 5; grade++ {
				for _, id := range []int32{botclient.DemandGradeChest(grade), botclient.DemandGradeLegs(grade), botclient.DemandGradeSword(grade)} {
					it, ok := s.gmLedger(cfg.Market, id)
					if asked := grade == want; ok != asked || ok && (it.Units != 1 || it.Source != botclient.SourceDropped) {
						t.Errorf("ledger item %d of grade %d = %+v, %v; the grade asked is %d", id, grade, it, ok, want)
					}
				}
			}
		})
	}
}
