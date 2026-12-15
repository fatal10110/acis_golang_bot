package botparty

import (
	"reflect"
	"testing"
)

// town is a town-preset bot (#1045): it plays in a party, and weighs 0 by default (#1008).
func town(name string, level, x int32) Candidate {
	return cand(name, PresetTown, classOrcMystic, level, x)
}

// TestPlanStrandedTown checks a stranded town bot is carried whatever its weight (#1045, owner
// 2026-12-14): the default policy weighs a town bot 0, an explicit `town=0` too, yet a leader
// above it takes it as any stranded bot; the same bot not stranded stays out, its preset calling
// it back (a town spell) holds it out, and it leads none.
func TestPlanStrandedTown(t *testing.T) {
	tests := []struct {
		name string
		p    Policy
		cs   []Candidate
		want map[string][]string
	}{
		{
			name: "stranded town bot 25 below the leader joins at the default weights",
			p:    carryPolicy(),
			cs:   []Candidate{farmer("F", 30, 0), healer("H", 30, 100), stranded(town("T", 5, 900))},
			want: map[string][]string{"F": {"H", "T"}},
		},
		{
			name: "stranded town bot joins at an explicit weight of 0",
			p:    weightedPolicy(t, carryPolicy(), "farmer=1 support=1 town=0"),
			cs:   []Candidate{farmer("F", 30, 0), healer("H", 30, 100), stranded(town("T", 5, 900))},
			want: map[string][]string{"F": {"H", "T"}},
		},
		{
			name: "stranded town bot is taken before a nearer support",
			p:    carryPolicy(),
			cs:   []Candidate{farmer("F", 30, 0), healer("H", 30, 100), support("S", 29, 50), stranded(town("T", 5, 900))},
			want: map[string][]string{"F": {"H", "T"}},
		},
		{
			name: "the same town bot not stranded stays out",
			p:    carryPolicy(),
			cs:   []Candidate{farmer("F", 30, 0), healer("H", 30, 100), town("T", 5, 900)},
			want: map[string][]string{"F": {"H"}},
		},
		{
			name: "stranded town bot past MaxSpread is taken by none",
			p:    DefaultPolicy(),
			cs:   []Candidate{farmer("F", 30, 0), healer("H", 30, 100), stranded(town("T", 5, 900))},
			want: map[string][]string{"F": {"H"}},
		},
		{
			name: "stranded town bot in its town spell is taken by none",
			p:    carryPolicy(),
			cs: []Candidate{farmer("F", 30, 0), healer("H", 30, 100), func() Candidate {
				c := stranded(town("T", 5, 900))
				c.PartyCall = "town spell"
				return c
			}()},
			want: map[string][]string{"F": {"H"}},
		},
		{
			name: "stranded town bot leads none",
			p:    carryPolicy(),
			cs:   []Candidate{healer("H", 30, 100), stranded(cand("T", PresetTown, classFighter, 30, 900))},
			want: map[string][]string{},
		},
		{
			name: "stranded hunter, which plays in no party, is carried by none",
			p:    carryPolicy(),
			cs: []Candidate{farmer("F", 30, 0), healer("H", 30, 100), func() Candidate {
				c := stranded(cand("U", PresetHunter, classFighter, 5, 900))
				c.PlaysParty = false
				return c
			}()},
			want: map[string][]string{"F": {"H"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := formed(tt.cs, tt.p)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parties %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPlanCarriedTown checks an auto party keeps a town member while it carries it whatever its
// weight (#1045); once it is no longer carried, the weight of 0 drops it, as its preset calling
// it back (a town spell) does.
func TestPlanCarriedTown(t *testing.T) {
	p := carryPolicy()
	setup := func() (State, []Candidate) {
		return established(farmer("Farm", 30, 0), healer("Heal", 30, 100), carried(town("Town", 5, 200)))
	}
	keep := map[string][]string{"Farm": {"Heal", "Town"}}
	t.Run("carried: kept", func(t *testing.T) {
		st, cs := setup()
		run(t, st, cs, p, []step{{parties: keep}, {at: 1, parties: keep}})
	})
	t.Run("no longer carried: dropped by weight", func(t *testing.T) {
		st, cs := setup()
		run(t, st, cs, p, []step{
			{change: mod("town", func(c *Candidate) { c.Carried = false }), want: []string{"heal:join Farm", "farm:lead Heal", "town:unparty"}},
		})
	})
	t.Run("carried, its town spell begins: dropped", func(t *testing.T) {
		st, cs := setup()
		run(t, st, cs, p, []step{
			{change: mod("town", func(c *Candidate) { c.PartyCall = "town spell" }), want: []string{"heal:join Farm", "farm:lead Heal", "town:unparty"}},
		})
	})
	t.Run("carried at weight 1: kept once no longer carried", func(t *testing.T) {
		st, cs := setup()
		run(t, st, cs, weightedPolicy(t, p, "farmer=1 support=1 town=1"), []step{
			{change: mod("town", func(c *Candidate) { c.Carried = false }), parties: keep},
		})
	})
}

// weightedPolicy is p with weights w (ParseWeights).
func weightedPolicy(t *testing.T, p Policy, w string) Policy {
	t.Helper()
	ws, err := ParseWeights(w)
	if err != nil {
		t.Fatal(err)
	}
	p.Weights = ws
	return p
}
