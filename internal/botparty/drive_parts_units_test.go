package botparty

import (
	"slices"
	"testing"
	"time"
)

// unitsCands are partCands and three more bots, so that two parties form; every one sells the part.
func unitsCands() []Candidate {
	cs := append(partCands(), driver(farmer("Other40", 40, 50)), driver(farmer("Other41", 41, 60)), supporter(healer("Aid", 40, 70)))
	for i := range cs {
		if !slices.Contains(cs[i].Sells, partBoots) {
			cs[i].Sells = append(cs[i].Sells, partBoots)
		}
	}
	find(cs, "other41").Spoils = true
	return cs
}

// partUnits is bootsPart wanting units parts of which covered are covered.
func partUnits(units, covered int) DriveRecipe {
	r := bootsPart()
	r.Units, r.Covered = units, covered
	return r
}

// TestSpecPlanDrivePartUnits: a part is wanted in units (#1587): the parts still short (the units
// less the covered ones) are the need, a party forms at a source of its own for each of them, as the
// sources allow, and none forms once the stock and the finds cover the units.
func TestSpecPlanDrivePartUnits(t *testing.T) {
	tests := []struct {
		name   string
		recipe DriveRecipe
		need   int
		// parties are the sources hunted after the passes, none for no party.
		parties int
	}{
		{"one unit", partUnits(1, 0), 1, 1},
		{"eight units, none covered: a party per source", partUnits(8, 0), 8, 2},
		{"eight units, five covered: the three left", partUnits(8, 5), 3, 2},
		{"eight units, seven covered: the one left", partUnits(8, 7), 1, 1},
		{"eight units, all covered", partUnits(8, 8), 0, 0},
		{"covered past the units", partUnits(8, 11), -3, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.recipe.Need(); got != tt.need {
				t.Fatalf("Need() = %d, want %d", got, tt.need)
			}
			cs := unitsCands()
			st, os := PlanDrive(State{}, cs, nil, []DriveRecipe{tt.recipe}, drivePolicy(6), t0)
			answer(cs, os, AnswerOK)
			st, _ = PlanDrive(st, cs, nil, []DriveRecipe{tt.recipe}, drivePolicy(6), t0.Add(time.Second))
			var npcs []int32
			for _, pt := range st.Parties {
				if pt.Drive && pt.State != Broken {
					npcs = append(npcs, pt.Hunt.NPC)
					if pt.Units != int64(tt.need) {
						t.Fatalf("party units = %d, want the need %d", pt.Units, tt.need)
					}
				}
			}
			slices.Sort(npcs)
			if len(npcs) != tt.parties || len(slices.Compact(slices.Clone(npcs))) != len(npcs) {
				t.Fatalf("parties at %v, want %d, each at a source of its own", npcs, tt.parties)
			}
		})
	}
}

// TestSpecPlanDrivePartUnitsCovered: a party that hunts a part ends once the parts held and found
// cover the units, and its units follow what is still short.
func TestSpecPlanDrivePartUnitsCovered(t *testing.T) {
	st, _ := PlanDrive(State{}, unitsCands(), nil, []DriveRecipe{partUnits(8, 0)}, drivePolicy(6), t0)
	if len(driven(st)) != 1 {
		t.Fatalf("parties = %v, want the part's first", driven(st))
	}
	st, _ = PlanDrive(st, unitsCands(), nil, []DriveRecipe{partUnits(8, 6)}, drivePolicy(6), t0.Add(time.Second))
	if pt := st.Parties[0]; pt.State == Broken || pt.Units != 2 {
		t.Fatalf("party = %+v, want it kept with the two units short", pt)
	}
	st, _ = PlanDrive(st, unitsCands(), nil, []DriveRecipe{partUnits(8, 8)}, drivePolicy(6), t0.Add(2*time.Second))
	for _, pt := range st.Parties {
		if pt.State != Broken {
			t.Fatalf("party %+v, want none live once the parts are covered", pt)
		}
	}
}
