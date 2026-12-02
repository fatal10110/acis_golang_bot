package botparty

import (
	"reflect"
	"testing"
	"time"
)

// weighted is the default policy with weights w (ParseWeights).
func weighted(t *testing.T, w string) Policy {
	t.Helper()
	p := DefaultPolicy()
	ws, err := ParseWeights(w)
	if err != nil {
		t.Fatal(err)
	}
	p.Weights = ws
	return p
}

// TestPlanWeights checks grouping by weights (#1008): a candidate that weighs 0 is never grouped;
// the heavier Damage candidate leads first and the heavier candidate is taken first; a role
// factor weighs a role; the carry rule (#946) still comes first; a candidate its preset calls
// back is not free.
func TestPlanWeights(t *testing.T) {
	tests := []struct {
		name    string
		weights string
		cs      []Candidate
		want    map[string][]string
	}{
		{
			name: "default weights: town and crafter never grouped",
			cs: []Candidate{
				farmer("F", 20, 0), healer("H", 20, 100),
				cand("T", PresetTown, classFighter, 20, 50), cand("C", PresetCrafter, classFighter, 20, 60),
			},
			want: map[string][]string{"F": {"H"}},
		},
		{
			name:    "farmer weighs 0: never grouped",
			weights: "farmer=0 support=1",
			cs:      []Candidate{farmer("F", 20, 0), healer("H", 20, 100), support("S", 20, 50)},
			want:    map[string][]string{},
		},
		{
			name:    "healer factor 0: no healer, no party",
			weights: "farmer=1 support=1 role:healer=0",
			cs:      []Candidate{farmer("F", 20, 0), healer("H", 20, 100), support("S", 20, 50)},
			want:    map[string][]string{},
		},
		{
			name: "default weights: a workshop is a Damage member",
			cs: []Candidate{
				farmer("F", 21, 0), healer("H", 20, 100),
				cand("W", PresetWorkshop, classFighter, 19, 50),
			},
			want: map[string][]string{"F": {"H", "W"}},
		},
		{
			name:    "the heavier leads first, though lower",
			weights: "farmer=1 workshop=2 support=1",
			cs: []Candidate{
				farmer("F", 22, 0), healer("H", 20, 100),
				cand("W", PresetWorkshop, classFighter, 19, 50),
			},
			want: map[string][]string{"W": {"H", "F"}},
		},
		{
			name:    "the heavier taken first, though farther",
			weights: "farmer=1 merchant=3 workshop=2 support=1",
			cs: []Candidate{
				cand("M", PresetMerchant, classFighter, 20, 0), healer("H", 20, 100),
				farmer("F", 20, 50), cand("W", PresetWorkshop, classFighter, 20, 900),
			},
			want: map[string][]string{"M": {"H", "W"}},
		},
		{
			name: "equal weights: a support before a nearer Damage candidate",
			cs: []Candidate{
				farmer("F", 21, 0), healer("H", 20, 100),
				farmer("G", 20, 50), support("S", 20, 900),
			},
			want: map[string][]string{"F": {"H", "S"}},
		},
		{
			name:    "a Damage factor: the Damage candidate before a nearer support",
			weights: "farmer=1 support=1 role:damage=2",
			cs: []Candidate{
				farmer("F", 21, 0), healer("H", 20, 100),
				farmer("G", 20, 900), support("S", 20, 50),
			},
			want: map[string][]string{"F": {"H", "G"}},
		},
		{
			name:    "the carry rule before a heavier candidate",
			weights: "farmer=1 workshop=5 support=1",
			cs: []Candidate{
				farmer("F", 22, 0), healer("H", 22, 100),
				cand("W", PresetWorkshop, classFighter, 21, 50), stranded(support("Str", 18, 900)),
			},
			want: map[string][]string{"W": {"H", "Str"}},
		},
		{
			name: "called back: not free",
			cs: []Candidate{farmer("F", 21, 0), healer("H", 20, 100), func() Candidate {
				c := cand("W", PresetWorkshop, classFighter, 20, 50)
				c.PartyCall = "town spell"
				return c
			}()},
			want: map[string][]string{"F": {"H"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := DefaultPolicy()
			if tt.weights != "" {
				p = weighted(t, tt.weights)
			}
			got, _ := formed(tt.cs, p)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parties %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPlanCalledBack checks a bot its preset calls back (PartyCall, #1008): an auto party drops
// a member, and breaks for its leader; a pin keeps it.
func TestPlanCalledBack(t *testing.T) {
	t.Run("member dropped", func(t *testing.T) {
		st, cs := established(farmer("Farm", 20, 0), healer("Heal", 20, 100), cand("Ws", PresetWorkshop, classFighter, 20, 200))
		run(t, st, cs, DefaultPolicy(), []step{
			{parties: map[string][]string{"Farm": {"Heal", "Ws"}}},
			{change: mod("ws", func(c *Candidate) { c.PartyCall = "town spell" }), want: []string{"heal:join Farm", "farm:lead Heal", "ws:unparty"}},
		})
	})
	t.Run("leader breaks", func(t *testing.T) {
		st, cs := established(cand("Ws", PresetWorkshop, classFighter, 20, 0), healer("Heal", 20, 100))
		run(t, st, cs, DefaultPolicy(), []step{
			{parties: map[string][]string{"Ws": {"Heal"}}},
			{change: mod("ws", func(c *Candidate) { c.PartyCall = "store" }), why: WhyLeaderCalled, want: []string{"ws:unparty", "heal:unparty"}},
		})
	})
	t.Run("pin keeps it", func(t *testing.T) {
		st, cs := established(farmer("Farm", 20, 0), healer("Heal", 20, 100), cand("Ws", PresetWorkshop, classFighter, 20, 200))
		st.Parties[0].Pinned, st.Parties[0].Group = true, "Farm"
		for i := range cs {
			cs[i].Group, cs[i].Lead = "Farm", i == 0
		}
		run(t, st, cs, DefaultPolicy(), []step{
			{change: mod("ws", func(c *Candidate) { c.PartyCall = "town spell" }), parties: map[string][]string{"Farm": {"Heal", "Ws"}}},
		})
	})
}

// TestPlanKeepers checks a party that seats a workshop is formed with loot rule 0 (#1008): its
// record is Keepers and its lead says so; a party without one is not; a short party formed by turn
// never takes a workshop, a Keepers one does.
func TestPlanKeepers(t *testing.T) {
	leadOf := func(os []Order) *Order {
		for i := range os {
			if os[i].Kind == OrderLead {
				return &os[i]
			}
		}
		return nil
	}
	t.Run("new party with a workshop", func(t *testing.T) {
		cs := []Candidate{farmer("F", 21, 0), healer("H", 20, 100), cand("W", PresetWorkshop, classFighter, 20, 50)}
		st, os := Plan(State{}, cs, DefaultPolicy(), t0)
		if pt := partyByID(st, 0); pt == nil || !pt.Keepers {
			t.Fatalf("party %+v, want Keepers", pt)
		}
		answer(cs, os, AnswerOK)
		_, os = Plan(st, cs, DefaultPolicy(), t0.Add(time.Second))
		if o := leadOf(os); o == nil || !o.Keepers || o.Slot() != "lead H W" {
			t.Fatalf("lead %+v, want lead H W with Keepers", o)
		}
	})
	t.Run("workshop leader", func(t *testing.T) {
		cs := []Candidate{cand("W", PresetWorkshop, classFighter, 21, 0), healer("H", 20, 100)}
		st, _ := Plan(State{}, cs, DefaultPolicy(), t0)
		if pt := partyByID(st, 0); pt == nil || !pt.Keepers {
			t.Fatalf("party %+v, want Keepers", pt)
		}
	})
	t.Run("no workshop: by turn", func(t *testing.T) {
		cs := []Candidate{farmer("F", 21, 0), healer("H", 20, 100), support("S", 20, 50)}
		st, os := Plan(State{}, cs, DefaultPolicy(), t0)
		if pt := partyByID(st, 0); pt == nil || pt.Keepers {
			t.Fatalf("party %+v, want not Keepers", pt)
		}
		answer(cs, os, AnswerOK)
		if _, os = Plan(st, cs, DefaultPolicy(), t0.Add(time.Second)); leadOf(os) == nil || leadOf(os).Keepers {
			t.Fatalf("lead %+v, want one by turn", leadOf(os))
		}
	})
	for _, keepers := range []bool{false, true} {
		name := "short party by turn: no workshop fills it"
		want := map[string][]string{"Farm": {"Heal"}}
		if keepers {
			name, want = "short Keepers party: a workshop fills it", map[string][]string{"Farm": {"Heal", "W"}}
		}
		t.Run(name, func(t *testing.T) {
			st, cs := established(farmer("Farm", 20, 0), healer("Heal", 20, 100))
			st.Parties[0].Keepers = keepers
			cs = append(cs, cand("W", PresetWorkshop, classFighter, 20, 50))
			next, _ := Plan(st, cs, DefaultPolicy(), t0)
			if got := parties(next); !reflect.DeepEqual(got, want) {
				t.Fatalf("parties %v, want %v", got, want)
			}
		})
	}
}

// TestParseWeights checks the weights' text form: it reads back, and a name unknown or twice, or a
// value out of 0 to WeightLimit, is refused.
func TestParseWeights(t *testing.T) {
	tests := []struct {
		in, want string
		bad      bool
	}{
		{in: DefaultWeights().String(), want: "farmer=1 merchant=1 pvp=1 support=1 workshop=1"},
		{in: "Workshop=2, farmer=1.5 town=0 role:Healer=3", want: "farmer=1.5 town=0 workshop=2 role:healer=3"},
		{in: "farmer=100", want: "farmer=100"},
		{in: "", bad: true},
		{in: "farmer", bad: true},
		{in: "farmer=-1", bad: true},
		{in: "farmer=101", bad: true},
		{in: "farmer=NaN", bad: true},
		{in: "farmer=1 farmer=2", bad: true},
		{in: "wizard=1", bad: true},
		{in: "role:tank=1", bad: true},
		{in: "role:damage=1 role:damage=2", bad: true},
	}
	for _, tt := range tests {
		w, err := ParseWeights(tt.in)
		switch {
		case tt.bad && err == nil:
			t.Errorf("ParseWeights(%q) = %v, want an error", tt.in, w)
		case !tt.bad && err != nil:
			t.Errorf("ParseWeights(%q): %v", tt.in, err)
		case !tt.bad && w.String() != tt.want:
			t.Errorf("ParseWeights(%q) = %q, want %q", tt.in, w.String(), tt.want)
		}
	}
}
