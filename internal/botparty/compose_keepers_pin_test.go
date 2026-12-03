package botparty

import (
	"reflect"
	"testing"
	"time"
)

// TestPlanKeepersPin checks the loot rule on the panel's pins (#1008): a live pin
// formed by turn never seats a workshop of its group, and a pin that seats one
// before its leader's first order is led with loot rule 0 (Keepers).
func TestPlanKeepersPin(t *testing.T) {
	leadOf := func(os []Order) *Order {
		for i := range os {
			if os[i].Kind == OrderLead {
				return &os[i]
			}
		}
		return nil
	}
	t.Run("live pin by turn: its workshop stays out", func(t *testing.T) {
		st, cs := pinned(farmer("Farm", 20, 0), healer("Heal", 20, 100))
		w := cand("W", PresetWorkshop, classFighter, 20, 50)
		w.Group = "Pin"
		cs = append(cs, w)
		next, os := Plan(st, cs, DefaultPolicy(), t0)
		if got, want := parties(next), map[string][]string{"Farm": {"Heal"}}; !reflect.DeepEqual(got, want) {
			t.Fatalf("parties %v, want %v", got, want)
		}
		for _, o := range os {
			if o.Account == "w" {
				t.Fatalf("order %+v to the workshop", o)
			}
		}
		if pt := partyByID(next, 1); pt == nil || pt.Keepers {
			t.Fatalf("party %+v, want the pin by turn", pt)
		}
	})
	t.Run("pin seating a workshop before its first order: Keepers", func(t *testing.T) {
		f, h, w := farmer("Farm", 20, 0), healer("Heal", 20, 100), cand("W", PresetWorkshop, classFighter, 20, 50)
		f.Group, f.Lead, h.Group, w.Group = "Pin", true, "Pin", "Pin"
		cs := []Candidate{f, h, w}
		st, os := Plan(State{}, cs, DefaultPolicy(), t0)
		var pt *Party
		for i := range st.Parties {
			if st.Parties[i].Pinned {
				pt = &st.Parties[i]
			}
		}
		if pt == nil || !reflect.DeepEqual(pt.memberNames(), []string{"Heal", "W"}) {
			t.Fatalf("pin %+v, want Farm with Heal and W", pt)
		}
		for range 3 {
			if o := leadOf(os); o != nil {
				if !o.Keepers || o.Slot() != "lead Heal W" {
					t.Fatalf("lead %+v, want lead Heal W with Keepers", o)
				}
				return
			}
			answer(cs, os, AnswerOK)
			st, os = Plan(st, cs, DefaultPolicy(), t0.Add(time.Second))
		}
		t.Fatal("the pin's leader was never ordered to lead")
	})
}
