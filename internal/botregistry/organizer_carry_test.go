package botregistry

import (
	"fmt"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestPartyCandidateCarry checks the organizer reads the town errand and the carry trip from the
// snapshot into the candidate (#1045).
func TestPartyCandidateCarry(t *testing.T) {
	c := partyCandidate("a", "farmer", botclient.Status{Errand: "train", NoWayOut: true, CarryTrip: true}, &partyLink{})
	if c.Errand != "train" || !c.NoWayOut || !c.CarryTrip {
		t.Fatalf("candidate Errand %q NoWayOut %v CarryTrip %v, want the snapshot's", c.Errand, c.NoWayOut, c.CarryTrip)
	}
	if c := partyCandidate("a", "farmer", botclient.Status{}, &partyLink{}); c.Errand != "" || c.NoWayOut || c.CarryTrip {
		t.Fatalf("candidate Errand %q CarryTrip %v, want none", c.Errand, c.CarryTrip)
	}
}

// TestOrganizerCarryErrand checks the organizer hands no stranded bot to a leader whose snapshot
// reads a town errand (#1045): the farmer in rule train leads its healer alone, and the stranded
// bot below it stays free; off its errand, it carries it.
func TestOrganizerCarryErrand(t *testing.T) {
	tests := []struct {
		name   string
		errand string
		want   [][]string
	}{
		{name: "leader in train", errand: "train", want: [][]string{nil, {"join Bot1"}, nil}},
		{name: "leader preparing in town", errand: "preparing", want: [][]string{nil, {"join Bot1"}, nil}},
		{name: "leader off its errand", want: [][]string{nil, {"join Bot1 Bot3"}, {"join Bot1 Bot2"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, f := organizerOf(t, newClock(), botparty.PresetFarmer, botparty.PresetSupport, "pvp")
			f[0].set(func(s *botclient.Status) { s.Errand = tt.errand })
			f[2].set(func(s *botclient.Status) { s.Stranded, s.Level, s.ClassID = true, 16, 0 })
			o.pass()
			for i := range f {
				wantHanded(t, fmt.Sprintf("bot %d", i+1), f[i], tt.want[i]...)
			}
		})
	}
}
