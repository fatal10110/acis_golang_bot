package botclient

import (
	"reflect"
	"testing"
)

// TestReportedMatchesTheBrain holds the wrapper the new brain's combat reads
// to the present Brain.reported: the same profile, with and without a travel
// map, whatever the bot reports.
func TestReportedMatchesTheBrain(t *testing.T) {
	b, _, _ := newNavBrain(t, nil, DefaultPersona(), Point{})
	s := &b.world.Self
	s.MaxHP, s.PAtk, s.MAtk, s.CastSpd, s.Critical, s.MDef = 900, 120, 300, 333, 40, 77
	for _, m := range []*TravelMap{nil, {}} {
		b.cfg.Travel = m
		var r Reported
		if got, want := r.Of(b.world, m), b.reported(); !reflect.DeepEqual(got, want) {
			t.Errorf("travel %v: Reported = %+v, want %+v", m != nil, got, want)
		}
	}
}

// TestToggleCoveredIsTheKeptCheck holds the export to toggleCovered over the
// generated table's rows.
func TestToggleCoveredIsTheKeptCheck(t *testing.T) {
	n := 0
	for k := range toggleCoverFrom {
		for _, level := range []int32{1, k2level(k), 80} {
			if ToggleCovered(k.class, k.skill, level) != toggleCovered(k.class, k.skill, level) {
				t.Fatalf("class %d skill %d level %d differs", k.class, k.skill, level)
			}
		}
		n++
	}
	if n == 0 {
		t.Fatal("no toggle cover row")
	}
}

func k2level(k toggleKey) int32 { return toggleCoverFrom[k] }
