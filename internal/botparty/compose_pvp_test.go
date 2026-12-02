package botparty

import (
	"reflect"
	"testing"
)

// pvp is a pvp-preset fighter (#957): a party bot only stranded or carried.
func pvp(name string, level, x int32) Candidate {
	return cand(name, PresetPvP, classFighter, level, x)
}

// carried is c in a party it joined stranded (#946): no longer stranded where it stands.
func carried(c Candidate) Candidate {
	c.Stranded, c.Carried = false, true
	return c
}

// TestPlanStrandedPvP checks grouping carries a stranded pvp bot (#957): a group whose farmer
// leader is above it in its town takes it first, before a nearer Support candidate; one not
// stranded, or at the leader's level, is taken by none; it leads none and is no group's healer.
func TestPlanStrandedPvP(t *testing.T) {
	tests := []struct {
		name string
		cs   []Candidate
		want map[string][]string
	}{
		{
			name: "stranded pvp 5 below the leader before a nearer support",
			cs:   []Candidate{farmer("F", 9, 0), healer("H", 8, 100), support("S", 8, 50), stranded(pvp("P", 4, 900))},
			want: map[string][]string{"F": {"H", "P"}},
		},
		{
			name: "pvp not stranded: taken by none",
			cs:   []Candidate{farmer("F", 9, 0), healer("H", 8, 100), pvp("P", 8, 50)},
			want: map[string][]string{"F": {"H"}},
		},
		{
			name: "stranded pvp at the leader's level: taken by none",
			cs:   []Candidate{farmer("F", 9, 0), healer("H", 8, 100), stranded(pvp("P", 9, 50))},
			want: map[string][]string{"F": {"H"}},
		},
		{
			name: "stranded pvp in another town: taken by none",
			cs: []Candidate{farmer("F", 9, 0), healer("H", 8, 100), func() Candidate {
				c := stranded(pvp("P", 4, 50))
				c.Town = &Point{X: 90000}
				return c
			}()},
			want: map[string][]string{"F": {"H"}},
		},
		{
			name: "stranded pvp leads none",
			cs:   []Candidate{stranded(pvp("P", 12, 0)), healer("H", 8, 100), support("S", 8, 50)},
			want: map[string][]string{},
		},
		{
			name: "stranded pvp of a healer class is no healer",
			cs:   []Candidate{farmer("F", 12, 0), stranded(cand("P", PresetPvP, classHumanMystic, 8, 50))},
			want: map[string][]string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := formed(tt.cs, DefaultPolicy())
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parties %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPlanCarriedPvP checks an auto party keeps a pvp member while it carries it (#957): the
// member is no longer stranded once in the party, but its Carried keeps it a party bot; once the
// carry ends it is ineligible on purpose like any other preset out of the party bots, and dropped.
func TestPlanCarriedPvP(t *testing.T) {
	st, cs := established(farmer("Farm", 20, 0), healer("Heal", 20, 100), carried(pvp("Pvp", 16, 200)))
	run(t, st, cs, DefaultPolicy(), []step{
		{parties: map[string][]string{"Farm": {"Heal", "Pvp"}}},
		{change: mod("pvp", func(c *Candidate) { c.Carried = false }), want: []string{"heal:join Farm", "farm:lead Heal", "pvp:unparty"}},
	})
}
