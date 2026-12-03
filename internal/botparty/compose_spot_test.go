package botparty

import (
	"reflect"
	"testing"
)

// TestPlanSpotDrops checks a workshop is taken first by the short party whose leader's spot drops
// its hunt target (#1019), else spoils one for a workshop that spoils, though that party's leader
// comes after the other's; with no such party, or one it does not fit (formed by turn, rule 0, or
// out of its band), the plain weight order applies and the first leader takes it.
func TestPlanSpotDrops(t *testing.T) {
	const target, other int32 = 1001, 2002
	plain := map[string][]string{"Alpha": {"Ha", "W"}, "Beta": {"Hb"}}
	spot := map[string][]string{"Alpha": {"Ha"}, "Beta": {"Hb", "W"}}
	tests := []struct {
		name string
		// targets are the workshop's hunt targets, spoils whether it spoils.
		targets []int32
		spoils  bool
		// drops and spoiled are Beta's spot items.
		drops, spoiled []int32
		// byTurn forms Beta by turn; level is the workshop's level, 20 when 0.
		byTurn bool
		level  int32
		// stranded strands the workshop: Alpha carries it, Beta does not.
		stranded bool
		want     map[string][]string
	}{
		{name: "Beta's spot drops its target", targets: []int32{target}, drops: []int32{other, target}, want: spot},
		{name: "no spot drops its target", targets: []int32{target}, drops: []int32{other}, want: plain},
		{name: "no hunt targets", drops: []int32{target}, want: plain},
		{name: "Beta's spot spoils it, the workshop spoils", targets: []int32{target}, spoiled: []int32{target}, spoils: true, want: spot},
		{name: "Beta's spot spoils it, the workshop does not", targets: []int32{target}, spoiled: []int32{target}, want: plain},
		{name: "Beta formed by turn: rule 0", targets: []int32{target}, drops: []int32{target}, byTurn: true, want: plain},
		{name: "out of Beta's band", targets: []int32{target}, drops: []int32{target}, level: 24, want: plain},
		{name: "stranded: Alpha carries it, Beta does not want it", targets: []int32{target}, drops: []int32{target}, stranded: true, want: plain},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Alpha, the higher leader, fills first.
			st, cs := established(farmer("Alpha", 23, 0), healer("Ha", 23, 100))
			st2, cs2 := established(farmer("Beta", 20, 300), healer("Hb", 20, 400))
			pt := st2.Parties[0]
			pt.ID, pt.Keepers = 2, !tt.byTurn
			st.Parties[0].Keepers = true
			st.Parties, st.NextID = append(st.Parties, pt), 3
			cs = append(cs, cs2...)
			beta := find(cs, "beta")
			beta.Spot, beta.SpotDrops, beta.SpotSpoils = "Toads", tt.drops, tt.spoiled
			w := cand("W", PresetWorkshop, classFighter, 20, 200)
			if tt.level != 0 {
				w.Level = tt.level
			}
			w.HuntTargets, w.HuntSpoils, w.Stranded = tt.targets, tt.spoils, tt.stranded
			cs = append(cs, w)
			next, _ := Plan(st, cs, DefaultPolicy(), t0)
			if got := parties(next); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parties %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPlanSpotDropsRank checks the spot term ranks before the weight in a party's pick (#1019):
// Beta, whose spot drops the workshop's target, takes the workshop over a heavier, nearer Support
// candidate only it fits; the support then waits.
func TestPlanSpotDropsRank(t *testing.T) {
	st, cs := established(farmer("Alpha", 23, 0), healer("Ha", 23, 100))
	st2, cs2 := established(farmer("Beta", 20, 300), healer("Hb", 20, 400))
	pt := st2.Parties[0]
	pt.ID, pt.Keepers = 2, true
	st.Parties[0].Keepers = true
	st.Parties, st.NextID = append(st.Parties, pt), 3
	cs = append(cs, cs2...)
	beta := find(cs, "beta")
	beta.Spot, beta.SpotDrops = "Toads", []int32{1001}
	w := cand("W", PresetWorkshop, classFighter, 20, 200)
	w.HuntTargets = []int32{1001}
	// S is out of Alpha's band and nearer Beta than W.
	cs = append(cs, w, support("S", 17, 320))
	p := DefaultPolicy()
	p.Weights.Preset[PresetSupport] = 2
	next, _ := Plan(st, cs, p, t0)
	want := map[string][]string{"Alpha": {"Ha"}, "Beta": {"Hb", "W"}}
	if got := parties(next); !reflect.DeepEqual(got, want) {
		t.Fatalf("parties %v, want %v", got, want)
	}
}
