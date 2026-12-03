package botparty

import (
	"maps"
	"reflect"
	"testing"
	"time"
)

// inB moves the candidate account to town B at x.
func inB(account string, x int32) func([]Candidate) {
	return mod(account, func(c *Candidate) { c.Town, c.Position = &townB, Point{X: x} })
}

// pays gives the candidate account the paid trip to towns.
func pays(account string, towns ...Point) func([]Candidate) {
	return mod(account, func(c *Candidate) { c.PaidTowns = towns })
}

// TestPlanHealerCrossTown (#995, #977 rule 3): a healer no party of its town takes joins, in a new
// party, a healerless Damage candidate of another town whose trip there and back its adena pays;
// else it gets its reason.
func TestPlanHealerCrossTown(t *testing.T) {
	one := DefaultPolicy()
	one.FormPerPass = 1
	tests := []struct {
		name   string
		p      Policy
		free   []Candidate
		change func([]Candidate)
		st     func(*State)
		want   map[string][]string
		why    map[string]string
	}{
		{
			name:   "paid trip: a party in the Damage candidate's town",
			p:      DefaultPolicy(),
			free:   []Candidate{farmer("Fb", 20, 0), healer("Ha", 20, 100)},
			change: mods(inB("fb", 100000), pays("ha", townB)),
			want:   map[string][]string{"Fb": {"Ha"}},
		},
		{
			name:   "no paid trip: its reason",
			p:      DefaultPolicy(),
			free:   []Candidate{farmer("Fb", 20, 0), healer("Ha", 20, 100)},
			change: inB("fb", 100000),
			want:   map[string][]string{},
			why:    map[string]string{"ha": WhySeatNoTrip},
		},
		{
			name:   "stranded: no paid trip",
			p:      DefaultPolicy(),
			free:   []Candidate{farmer("Fb", 20, 0), healer("Ha", 20, 100)},
			change: mods(inB("fb", 100000), pays("ha", townB), mod("ha", func(c *Candidate) { c.Stranded = true })),
			want:   map[string][]string{},
			why:    map[string]string{"ha": WhySeatNoTrip},
		},
		{
			name:   "paid trip out of band: none",
			p:      DefaultPolicy(),
			free:   []Candidate{farmer("Fb", 20, 0), healer("Ha", 30, 100)},
			change: mods(inB("fb", 100000), pays("ha", townB)),
			want:   map[string][]string{},
			why:    map[string]string{"ha": WhySeatNone},
		},
		{
			name:   "paid trip, pair banned: none",
			p:      DefaultPolicy(),
			free:   []Candidate{farmer("Fb", 20, 0), healer("Ha", 20, 100)},
			change: mods(inB("fb", 100000), pays("ha", townB)),
			st: func(s *State) {
				s.PairBans = map[[2]string]time.Time{pairKey("fb", "ha"): t0.Add(time.Hour)}
			},
			want: map[string][]string{},
			why:  map[string]string{"ha": WhySeatNone},
		},
		{
			name:   "a healer its town seats stays there",
			p:      DefaultPolicy(),
			free:   []Candidate{farmer("Fa", 20, 0), healer("Ha", 20, 100), healer("Hb", 20, 200), farmer("Fb", 20, 0)},
			change: mods(inB("fb", 100000), pays("ha", townB), pays("hb", townB)),
			want:   map[string][]string{"Fa": {"Ha", "Hb"}},
		},
		{
			name: "FormPerPass spent in its town: waits",
			p:    one,
			free: []Candidate{farmer("Fa", 20, 0), healer("Hx", 20, 100), healer("Ha", 20, 30000), farmer("Fb", 20, 0)},
			// Ha stands in town A past MaxTravel of Fa.
			change: mods(inB("fb", 100000), pays("ha", townB)),
			want:   map[string][]string{"Fa": {"Hx"}},
			why:    map[string]string{"ha": WhySeatWaits},
		},
		{
			name:   "a Damage candidate of its own town past MaxTravel: none",
			p:      DefaultPolicy(),
			free:   []Candidate{farmer("Fa", 20, 0), healer("Ha", 20, 30000)},
			change: pays("ha", townB),
			want:   map[string][]string{},
			why:    map[string]string{"ha": WhySeatNone},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cs := append([]Candidate(nil), tc.free...)
			tc.change(cs)
			var st State
			if tc.st != nil {
				tc.st(&st)
			}
			next, _ := Plan(st, cs, tc.p, t0)
			if got := sortedParties(next); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("parties %v, want %v", got, tc.want)
			}
			why := tc.why
			if why == nil {
				why = map[string]string{}
			}
			got := next.Unseated
			if got == nil {
				got = map[string]string{}
			}
			if !maps.Equal(got, why) {
				t.Errorf("unseated %v, want %v", got, why)
			}
		})
	}
}
