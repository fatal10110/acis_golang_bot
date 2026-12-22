package botclient

import "testing"

// TestWeightBandIsTheKeptBand holds the export to weightBand over loads on
// both sides of every band's edge and an unknown limit.
func TestWeightBandIsTheKeptBand(t *testing.T) {
	for _, maxLoad := range []int32{-1, 0, 1000} {
		for load := int32(0); load <= 1200; load += 7 {
			if got, want := WeightBand(load, maxLoad), weightBand(load, maxLoad); got != want {
				t.Fatalf("load %d of %d: WeightBand = %d, want %d", load, maxLoad, got, want)
			}
		}
	}
}

// TestExpertiseSkillIsTheKeptSkill holds the export to the skill the gear
// model reads.
func TestExpertiseSkillIsTheKeptSkill(t *testing.T) {
	if ExpertiseSkill != 239 || expertiseSkill != 239 {
		t.Fatalf("ExpertiseSkill = %d, want the kept skill %d (239)", ExpertiseSkill, expertiseSkill)
	}
}
