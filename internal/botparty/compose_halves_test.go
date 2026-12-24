package botparty

import (
	"maps"
	"reflect"
	"slices"
	"testing"
)

// halved puts the candidates of accounts on the new brain, the other half of a split run.
func halved(accounts ...string) func([]Candidate) {
	return func(cs []Candidate) {
		for _, a := range accounts {
			find(cs, a).NewBrain = true
		}
	}
}

// halvesCase is a pass whose candidates split in two halves.
type halvesCase struct {
	name string
	// party, when set, is an established party of its first candidates, its first leading.
	party []Candidate
	free  []Candidate
	// pre changes every candidate before the split: the towns and trips of a cross-town case.
	pre func([]Candidate)
	// newBrain are the accounts of the new brain half.
	newBrain []string
	// split are the live parties with the halves apart; same what they are with one half.
	split, same map[string][]string
	// why are the reasons of the free healers left in no party, when the split sets some.
	why map[string]string
}

func (tc halvesCase) plan(newBrain []string) State {
	var st State
	var cs []Candidate
	if tc.party != nil {
		st, cs = established(tc.party...)
	}
	cs = append(cs, tc.free...)
	if tc.pre != nil {
		tc.pre(cs)
	}
	halved(newBrain...)(cs)
	next, _ := Plan(st, cs, DefaultPolicy(), t0)
	return next
}

// TestPlanHalves checks the planner keeps the bots of the two halves of a split run
// (Candidate.NewBrain) out of each other's parties, in every path that takes a member: a new
// party's healer, its fill, a carried bot, the surplus healer, a healer from another town and a
// live party's fill; with the halves set the bots of one half form as they do without any.
func TestPlanHalves(t *testing.T) {
	farm := farmer("F", 20, 0)
	tests := []halvesCase{
		{
			name:     "leader and healer of one half form",
			free:     []Candidate{farm, healer("H", 20, 100)},
			newBrain: []string{"f", "h"},
			split:    map[string][]string{"F": {"H"}},
			same:     map[string][]string{"F": {"H"}},
		},
		{
			name:     "a healer of the other half is no leader's healer",
			free:     []Candidate{farm, healer("H", 20, 100)},
			newBrain: []string{"h"},
			split:    map[string][]string{},
			same:     map[string][]string{"F": {"H"}},
			why:      map[string]string{"h": WhySeatNone},
		},
		{
			name:     "the healer of its own half, not the nearer one of the other",
			free:     []Candidate{farm, healer("Near", 20, 50), healer("Far", 20, 900)},
			newBrain: []string{"near"},
			split:    map[string][]string{"F": {"Far"}},
			same:     map[string][]string{"F": {"Far", "Near"}},
			why:      map[string]string{"near": WhySeatNone},
		},
		{
			name:     "a filler of the other half stays out",
			free:     []Candidate{farm, healer("H", 20, 100), support("S", 20, 150)},
			newBrain: []string{"s"},
			split:    map[string][]string{"F": {"H"}},
			same:     map[string][]string{"F": {"H", "S"}},
		},
		{
			name:     "a carried bot of the other half is not carried",
			free:     []Candidate{farmer("F", 9, 0), healer("H", 8, 100), stranded(support("Str", 4, 900))},
			newBrain: []string{"str"},
			split:    map[string][]string{"F": {"H"}},
			same:     map[string][]string{"F": {"H", "Str"}},
		},
		{
			name:     "a surplus healer of the other half stays out",
			free:     []Candidate{farm, healer("Ha", 20, 100), healer("Hb", 20, 200), healer("Hc", 20, 300)},
			newBrain: []string{"hc"},
			split:    map[string][]string{"F": {"Ha", "Hb"}},
			same:     map[string][]string{"F": {"Ha", "Hb", "Hc"}},
			why:      map[string]string{"hc": WhySeatNone},
		},
		{
			name:     "a live party takes no fill of the other half",
			party:    []Candidate{farm, healer("Ha", 20, 100)},
			free:     []Candidate{support("S", 20, 150)},
			newBrain: []string{"s"},
			split:    map[string][]string{"F": {"Ha"}},
			same:     map[string][]string{"F": {"Ha", "S"}},
		},
		{
			name:     "a live party takes a fill of its half",
			party:    []Candidate{farm, healer("Ha", 20, 100)},
			free:     []Candidate{support("S", 20, 150)},
			newBrain: []string{"f", "ha", "s"},
			split:    map[string][]string{"F": {"Ha", "S"}},
			same:     map[string][]string{"F": {"Ha", "S"}},
		},
		{
			name:     "a healer of another town, paid, of the other half stays out",
			free:     []Candidate{farm, healer("Ha", 20, 100)},
			pre:      mods(inB("f", 100000), pays("ha", townB)),
			newBrain: []string{"ha"},
			split:    map[string][]string{},
			same:     map[string][]string{"F": {"Ha"}},
			why:      map[string]string{"ha": WhySeatNone},
		},
		{
			name:     "a healer of another town, paid, of its half goes",
			free:     []Candidate{farm, healer("Ha", 20, 100)},
			pre:      mods(inB("f", 100000), pays("ha", townB)),
			newBrain: []string{"f", "ha"},
			split:    map[string][]string{"F": {"Ha"}},
			same:     map[string][]string{"F": {"Ha"}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			next := tc.plan(tc.newBrain)
			if got := sortedParties(next); !reflect.DeepEqual(got, tc.split) {
				t.Errorf("split parties %v, want %v", got, tc.split)
			}
			if got, want := orEmpty(next.Unseated), orEmpty(tc.why); !maps.Equal(got, want) {
				t.Errorf("split unseated %v, want %v", got, want)
			}
			// The same plan with every bot of one half is the plan with no split.
			one := tc.plan(nil)
			all := make([]string, 0, len(tc.free)+len(tc.party))
			for _, c := range slices.Concat(tc.party, tc.free) {
				all = append(all, c.Account)
			}
			if got := sortedParties(one); !reflect.DeepEqual(got, tc.same) {
				t.Errorf("one half: parties %v, want %v", got, tc.same)
			}
			if !reflect.DeepEqual(tc.plan(all), one) {
				t.Errorf("every bot on the new brain plans otherwise than every bot on the other")
			}
		})
	}
}

func orEmpty(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// TestPlanHalvesDemand checks a demand party takes no member of the other half, and forms from
// the half that can seat it.
func TestPlanHalvesDemand(t *testing.T) {
	tests := []struct {
		name     string
		newBrain []string
		want     map[string][]string
	}{
		{"one half", nil, map[string][]string{"Fighter28": {"Healer", "Scav"}}},
		{"the healer in the other half: no party", []string{"healer"}, map[string][]string{}},
		{"the spoiler in the other half: no spoiler", []string{"scav"}, map[string][]string{"Fighter28": {"Healer"}}},
		{"fighters split: no party crosses", []string{"fighter37", "scav"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cs := demandCands()
			halved(tt.newBrain...)(cs)
			st, _ := PlanDemand(State{}, cs, []HuntOrder{order1804(1, "")}, demandPolicy(), t0)
			got := hunted(st)
			if tt.want == nil {
				for _, pt := range st.Parties {
					for _, a := range pt.accounts() {
						if find(cs, a).NewBrain != find(cs, pt.Leader.Account).NewBrain {
							t.Errorf("party of %s holds %s of the other half", pt.Leader.Account, a)
						}
					}
				}
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("demand parties %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPlanHalvesIdentical checks a run that is not split plans as it does today: every candidate
// on one half, whichever, gives the same state and orders (Candidate.NewBrain is the zero value
// for a share of 0 or 1).
func TestPlanHalvesIdentical(t *testing.T) {
	sets := map[string][]Candidate{
		"leader and healers": {farmer("Fa", 18, 50), healer("Heal", 19, 100), support("Sup", 19, 200), farmer("Fb", 20, 0)},
		"surplus healers":    {farmer("F", 20, 0), healer("Ha", 20, 100), healer("Hb", 20, 200), healer("Hc", 20, 300), healer("Hd", 20, 400)},
		"carried":            {farmer("F", 9, 0), healer("H", 8, 100), stranded(support("Str", 4, 900))},
		"another town":       {farmer("F", 20, 0), healer("Ha", 20, 100)},
	}
	mods(inB("f", 100000), pays("ha", townB))(sets["another town"])
	for name, cs := range sets {
		t.Run(name, func(t *testing.T) {
			zero := slices.Clone(cs)
			on := slices.Clone(cs)
			for i := range on {
				on[i].NewBrain = true
			}
			s0, o0 := Plan(State{}, zero, DefaultPolicy(), t0)
			s1, o1 := Plan(State{}, on, DefaultPolicy(), t0)
			if len(s0.Parties) == 0 {
				t.Fatalf("no party formed: the fixture proves nothing")
			}
			if !reflect.DeepEqual(s0, s1) || !reflect.DeepEqual(o0, o1) {
				t.Errorf("one half on the new brain plans %v %v, want %v %v", s1, o1, s0, o0)
			}
		})
	}
	t.Run("demand", func(t *testing.T) {
		zero, on := demandCands(), demandCands()
		for i := range on {
			on[i].NewBrain = true
		}
		hunts := []HuntOrder{order1804(1, "")}
		s0, o0 := PlanDemand(State{}, zero, hunts, demandPolicy(), t0)
		s1, o1 := PlanDemand(State{}, on, hunts, demandPolicy(), t0)
		if len(hunted(s0)) == 0 {
			t.Fatalf("no demand party formed: the fixture proves nothing")
		}
		if !reflect.DeepEqual(s0, s1) || !reflect.DeepEqual(o0, o1) {
			t.Errorf("one half on the new brain plans %v %v, want %v %v", s1, o1, s0, o0)
		}
	})
}
