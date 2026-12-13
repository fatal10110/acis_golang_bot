package botparty

import (
	"slices"
	"testing"
)

// TestPlanSkipsBotWithoutParty checks a candidate that does not play in a party
// (Candidate.PlaysParty) is not picked, free or pinned, whatever its preset weighs (#1126).
func TestPlanSkipsBotWithoutParty(t *testing.T) {
	pin := func(cs []Candidate) {
		for i := range cs {
			cs[i].Group = "duo"
		}
		cs[0].Lead = true
	}
	for _, tc := range []struct {
		name   string
		change func([]Candidate)
		want   []string
	}{
		{name: "free", change: func([]Candidate) {}, want: []string{"heal:join Farm"}},
		{name: "free without the party", change: mod("heal", func(c *Candidate) { c.PlaysParty = false })},
		{name: "pinned", change: pin, want: []string{"heal:join Farm"}},
		{name: "pinned without the party", change: func(cs []Candidate) {
			pin(cs)
			cs[1].PlaysParty = false
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cs := []Candidate{farmer("Farm", 20, 0), healer("Heal", 20, 100)}
			tc.change(cs)
			_, orders := formed(cs, DefaultPolicy())
			if got := strs(orders); !slices.Equal(got, tc.want) {
				t.Errorf("orders %q, want %q", got, tc.want)
			}
		})
	}
}
