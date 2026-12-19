package botparty

import (
	"reflect"
	"testing"
)

// The Battle Axe scroll's order (#901): Taik Orc Warrior, level 42, whose
// kill drops the scroll at 0.028 % and the other items the workshops want of
// it: about 490 adena a kill at level 42 on the ledger of run 091417a's
// wants, at a spot of only its kind.
const (
	npcTaik     int32 = 20632
	scrollAxe   int32 = 2301
	axeKillWage       = 489
)

func orderAxe(units int64) HuntOrder {
	return HuntOrder{
		NPC: npcTaik, Level: 42, Drop: axeKillWage, Spoiled: axeKillWage, Items: []int32{scrollAxe}, Units: units,
		Spots: []OrderSpot{{Spot: "aden10_2420_43m1", Share: 1}},
	}
}

// axeCands are two level 40 hitters, one selling the scroll, and a level 40
// healer, each earning earn an hour where it farms, a hitter killing the Taik
// in 36 s: 100 kills an hour, 48,900 adena an hour of the order at one hitter.
func axeCands(earn float64) []Candidate {
	hit := func(c Candidate, sells bool) Candidate {
		c = demander(c, true, false)
		c.OrderKills = []OrderKill{{NPC: npcTaik, Seconds: 36, Spots: []string{"aden10_2420_43m1"}}}
		if sells {
			c.Sells = []int32{scrollAxe}
		}
		c.EarnHour = earn
		return c
	}
	heal := demander(healer("Healer", 40, 40), false, false)
	heal.EarnHour = earn
	return []Candidate{hit(farmer("Fighter40", 40, 10), true), hit(farmer("Fighter41", 40, 20), false), heal}
}

// TestPlanDemandScroll checks the party formed for a C-grade scroll's order
// (#901), a regression spec of the planner: its two hitters kill 200 an hour
// at 489 adena, 97,800 adena an hour, which beats three members earning
// 20,000 each by the 20 % margin (72,000) and not three earning 30,000
// (108,000).
func TestPlanDemandScroll(t *testing.T) {
	tests := []struct {
		name string
		earn float64
		want map[string][]string
	}{
		{name: "members earning little", earn: 20_000, want: map[string][]string{"Fighter40": {"Healer", "Fighter41"}}},
		{name: "members earning more", earn: 30_000, want: map[string][]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, _ := PlanDemand(State{}, axeCands(tt.earn), []HuntOrder{orderAxe(30)}, demandPolicy(), t0)
			if got := hunted(st); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("demand parties = %v, want %v", got, tt.want)
			}
			if len(tt.want) == 0 {
				return
			}
			h := st.Parties[0].Hunt
			if h.NPC != npcTaik || h.Spot != "aden10_2420_43m1" || !reflect.DeepEqual(h.Items, []int32{scrollAxe}) || h.Receiver != "Fighter40" {
				t.Fatalf("hunt = %+v, want the Taik at its spot for the axe scroll, received by Fighter40", h)
			}
			if got := st.Parties[0].Worth; got != 2*100*axeKillWage {
				t.Errorf("worth = %v, want %d", got, 2*100*axeKillWage)
			}
		})
	}
}
