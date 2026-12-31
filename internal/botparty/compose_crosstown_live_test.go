package botparty

import (
	"reflect"
	"testing"
	"time"
)

// TestPlanHealerCrossTownLive (#1720): a free healer no party of its town takes joins a
// live party without a healer in another town its adena pays the trip to and back, ahead of
// a new party there and whatever FormPerPass; else it gets its reason.
func TestPlanHealerCrossTownLive(t *testing.T) {
	// The live party F and S stands in town B; the healers free in town A.
	none := DefaultPolicy()
	none.FormPerPass = 0
	short := []Candidate{farmer("F", 20, 0), support("S", 20, 100)}
	inTownB := func() []func([]Candidate) {
		return []func([]Candidate){inB("f", 100000), inB("s", 100100)}
	}
	tests := []struct {
		name   string
		p      Policy
		party  []Candidate
		free   []Candidate
		change []func([]Candidate)
		st     func(*State)
		want   map[string][]string
		why    map[string]string
	}{
		{
			name: "paid trip: it joins, past FormPerPass", p: none,
			free: []Candidate{healer("H", 20, 200)}, change: []func([]Candidate){pays("h", townB)},
			want: map[string][]string{"F": {"H", "S"}},
		},
		{
			name: "no paid trip: its reason", p: DefaultPolicy(),
			free: []Candidate{healer("H", 20, 200)},
			want: map[string][]string{"F": {"S"}},
			why:  map[string]string{"h": WhySeatNoTrip},
		},
		{
			name: "ahead of a new party in that town", p: DefaultPolicy(),
			free:   []Candidate{healer("H", 20, 200), farmer("G", 20, 100200)},
			change: []func([]Candidate){pays("h", townB), inB("g", 100200)},
			st:     func(st *State) { st.PairBans[pairKey("f", "g")] = t0.Add(time.Hour) },
			want:   map[string][]string{"F": {"H", "S"}},
		},
		{
			name: "a party that took a member this pass: the next one", p: DefaultPolicy(),
			free:   []Candidate{healer("H", 20, 200), farmer("G", 20, 100200)},
			change: []func([]Candidate){pays("h", townB), inB("g", 100200)},
			want:   map[string][]string{"F": {"G", "S"}},
			why:    map[string]string{"h": WhySeatNextPass},
		},
		{
			name: "one healer a party", p: DefaultPolicy(),
			free:   []Candidate{healer("H", 20, 200), healer("I", 20, 300)},
			change: []func([]Candidate){pays("h", townB), pays("i", townB)},
			want:   map[string][]string{"F": {"H", "S"}},
			why:    map[string]string{"i": WhySeatNone},
		},
		{
			name: "a healer its town seats stays there", p: DefaultPolicy(),
			free:   []Candidate{healer("H", 20, 200), farmer("G", 20, 300)},
			change: []func([]Candidate){pays("h", townB)},
			want:   map[string][]string{"F": {"S"}, "G": {"H"}},
		},
		{
			name: "a party with a healer sends for none", p: none,
			party: []Candidate{farmer("F", 20, 0), healer("Own", 20, 100)},
			free:  []Candidate{healer("H", 20, 200)}, change: []func([]Candidate){pays("h", townB), inB("own", 100100)},
			want: map[string][]string{"F": {"Own"}},
			why:  map[string]string{"h": WhySeatNone},
		},
		{
			name: "out of band: none", p: none,
			free: []Candidate{healer("H", 30, 200)}, change: []func([]Candidate){pays("h", townB)},
			want: map[string][]string{"F": {"S"}},
			why:  map[string]string{"h": WhySeatNone},
		},
		{
			name: "pair banned: none", p: none,
			free: []Candidate{healer("H", 20, 200)}, change: []func([]Candidate){pays("h", townB)},
			st:   func(st *State) { st.PairBans[pairKey("f", "h")] = t0.Add(time.Hour) },
			want: map[string][]string{"F": {"S"}},
			why:  map[string]string{"h": WhySeatNone},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			members := tt.party
			if members == nil {
				members = short
			}
			st, cs := established(append([]Candidate(nil), members...)...)
			cs = append(cs, tt.free...)
			change := tt.change
			if tt.party == nil {
				change = append(inTownB(), change...)
			} else {
				change = append([]func([]Candidate){inB("f", 100000)}, change...)
			}
			mods(change...)(cs)
			if tt.st != nil {
				tt.st(&st)
			}
			st, _ = Plan(st, cs, tt.p, t0)
			if got := sortedParties(st); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parties %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(st.Unseated, tt.why) {
				t.Errorf("unseated %v, want %v", st.Unseated, tt.why)
			}
		})
	}
}

// TestPlanHealerCrossTownOwnTownFirst (#1720): a healer a party of its own town takes next
// pass is not sent to a live party of another town.
func TestPlanHealerCrossTownOwnTownFirst(t *testing.T) {
	far, farCs := established(farmer("F", 20, 100000), support("S", 20, 100100))
	near, nearCs := established(farmer("G", 20, 0), healer("Own", 20, 100))
	near.Parties[0].ID = 2
	far.Parties, far.NextID = append(far.Parties, near.Parties...), 3
	cs := append(append(farCs, nearCs...), healer("H", 20, 2000), support("T", 20, 300))
	mods(inB("f", 100000), inB("s", 100100), pays("h", townB))(cs)
	st, _ := Plan(far, cs, DefaultPolicy(), t0)
	want := map[string][]string{"F": {"S"}, "G": {"Own", "T"}}
	if got := sortedParties(st); !reflect.DeepEqual(got, want) {
		t.Errorf("parties %v, want %v", got, want)
	}
	if why := map[string]string{"h": WhySeatNextPass}; !reflect.DeepEqual(st.Unseated, why) {
		t.Errorf("unseated %v, want %v", st.Unseated, why)
	}
}
