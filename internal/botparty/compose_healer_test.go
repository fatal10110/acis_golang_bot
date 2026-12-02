package botparty

import (
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"
)

// sortedParties are parties(st) with each member list sorted.
func sortedParties(st State) map[string][]string {
	out := parties(st)
	for _, ms := range out {
		slices.Sort(ms)
	}
	return out
}

// TestPlanHealerSeat (#977): 3 farmers and 5 healers of one town and band end with every healer
// in a party; each pass, every free healer left out has its reason; no party passes MaxSize.
func TestPlanHealerSeat(t *testing.T) {
	cs := []Candidate{
		farmer("Fa", 20, 0), farmer("Fb", 20, 3000), farmer("Fc", 19, 6000),
		healer("Ha", 20, 100), healer("Hb", 20, 3100), healer("Hc", 19, 6100), healer("Hd", 19, 200), healer("He", 18, 3200),
	}
	var st State
	for pass := range 4 {
		var os []Order
		st, os = Plan(st, cs, DefaultPolicy(), t0.Add(time.Duration(pass)*30*time.Second))
		in := make(map[string]bool)
		for _, pt := range st.Parties {
			if pt.State == Broken {
				continue
			}
			if n := 1 + len(pt.Members); n > MaxSize {
				t.Fatalf("pass %d: party of %s holds %d, past MaxSize", pass, pt.Leader.Account, n)
			}
			for _, a := range pt.accounts() {
				in[a] = true
			}
		}
		for _, c := range cs {
			if c.healer() && !in[c.Account] && st.Unseated[c.Account] == "" {
				t.Errorf("pass %d: %s in no party and no reason (%v)", pass, c.Account, st.Unseated)
			}
		}
		answer(cs, os, AnswerOK)
	}
	want := map[string][]string{"Fa": {"Ha", "Hd"}, "Fb": {"Hb", "He"}, "Fc": {"Hc"}}
	if got := sortedParties(st); !reflect.DeepEqual(got, want) {
		t.Errorf("parties %v, want %v", got, want)
	}
	if len(st.Unseated) != 0 {
		t.Errorf("unseated %v, want none", st.Unseated)
	}
}

// TestPlanHealerSeatOne is one pass's seats and reasons (#977).
func TestPlanHealerSeatOne(t *testing.T) {
	one := DefaultPolicy()
	one.FormPerPass = 1
	tests := []struct {
		name string
		p    Policy
		// party, when set, is an established party of its first candidates, its first leading.
		party  []Candidate
		free   []Candidate
		change func([]Candidate)
		st     func(*State)
		want   map[string][]string
		why    map[string]string
	}{
		{
			name: "fourth member and second healer of a new party",
			p:    DefaultPolicy(),
			free: []Candidate{farmer("F", 20, 0), healer("Ha", 20, 100), healer("Hb", 20, 200), healer("Hc", 20, 300), healer("Hd", 20, 400)},
			want: map[string][]string{"F": {"Ha", "Hb", "Hc"}},
			why:  map[string]string{"hd": WhySeatFull},
		},
		{
			name: "a support third keeps its seat, the healer is fourth",
			p:    DefaultPolicy(),
			free: []Candidate{farmer("F", 20, 0), healer("Ha", 20, 100), support("S", 20, 150), healer("Hb", 20, 200)},
			want: map[string][]string{"F": {"Ha", "Hb", "S"}},
		},
		{
			name:  "an established party at Size takes a fourth",
			p:     DefaultPolicy(),
			party: []Candidate{farmer("F", 20, 0), healer("Ha", 20, 100), support("S", 20, 150)},
			free:  []Candidate{healer("Hb", 20, 200), healer("Hc", 20, 300)},
			want:  map[string][]string{"F": {"Ha", "Hb", "S"}},
			why:   map[string]string{"hc": WhySeatFull},
		},
		{
			name:  "an established party at MaxSize takes none",
			p:     DefaultPolicy(),
			party: []Candidate{farmer("F", 20, 0), healer("Ha", 20, 100), support("S", 20, 150), healer("Hb", 20, 200)},
			free:  []Candidate{healer("Hc", 20, 300)},
			want:  map[string][]string{"F": {"Ha", "Hb", "S"}},
			why:   map[string]string{"hc": WhySeatFull},
		},
		{
			name:  "a short party's fill this pass leaves the healer for the next",
			p:     DefaultPolicy(),
			party: []Candidate{farmer("F", 20, 0), healer("Ha", 20, 100)},
			free:  []Candidate{support("S", 20, 150), healer("Hb", 20, 200)},
			want:  map[string][]string{"F": {"Ha", "S"}},
			why:   map[string]string{"hb": WhySeatNextPass},
		},
		{
			name: "a waiting group's healer waits",
			p:    one,
			free: []Candidate{farmer("Fa", 20, 0), healer("Ha", 20, 100), farmer("Fb", 20, 50000), healer("Hb", 20, 50100)},
			want: map[string][]string{"Fa": {"Ha"}},
			why:  map[string]string{"hb": WhySeatWaits},
		},
		{
			name: "out of band, another town or banned: none",
			p:    DefaultPolicy(),
			free: []Candidate{
				farmer("F", 20, 0), healer("Ha", 20, 100), healer("Hlow", 16, 200), healer("Hfar", 20, 300), healer("Hban", 20, 400),
			},
			change: mod("hfar", func(c *Candidate) { c.Town = &townB }),
			st: func(s *State) {
				s.PairBans = map[[2]string]time.Time{pairKey("f", "hban"): t0.Add(time.Hour)}
			},
			want: map[string][]string{"F": {"Ha"}},
			why:  map[string]string{"hlow": WhySeatNone, "hfar": WhySeatNone, "hban": WhySeatNone},
		},
		{
			name: "a stranded healer below is seated before a nearer one",
			p:    DefaultPolicy(),
			free: []Candidate{farmer("F", 20, 0), healer("Ha", 20, 100), healer("Hb", 20, 200), healer("Hc", 20, 300), healer("Hs", 17, 5000)},
			change: mod("hs", func(c *Candidate) {
				c.Stranded = true
			}),
			want: map[string][]string{"F": {"Ha", "Hb", "Hs"}},
			why:  map[string]string{"hc": WhySeatFull},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var st State
			var cs []Candidate
			if tc.party != nil {
				st, cs = established(tc.party...)
			}
			cs = append(cs, tc.free...)
			if tc.change != nil {
				tc.change(cs)
			}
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
