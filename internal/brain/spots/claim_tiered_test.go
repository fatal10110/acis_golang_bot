package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestClaimOwnClearsTiered holds the mark of a lower trip (visit.tiered, cleared when the
// bot claims a spot of its level) on the leader's fallback: claimOwn clears it where it
// claims a spot of the bot's own level, and leaves it where it only keeps the spot held.
func TestClaimOwnClearsTiered(t *testing.T) {
	// Leader 20 with Mate 22: the band is 20 to 22; the band spot is out of reach, so the
	// leader falls back to its own level's.
	band := farmSpot("band", 9000, 19, 22)
	own := farmSpot("own", 2500, 17, 18)
	own.MaximumNPCs = 9
	for _, tt := range []struct {
		name    string
		held    bool
		tiered  bool
		claimed bool
	}{
		{name: "a claim of its own level", claimed: true},
		{name: "a held spot of its own level is kept", held: true, tiered: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewSpotRegistry([]datapack.Spot{band, own}, 1)
			s := leader(t, splitNav(t), reg, 20, 22)
			if tt.held {
				reg.ClaimN([]int{1}, 2)
				s.visit.idx, s.visit.held, s.visit.weight = 1, true, 2
			}
			s.visit.tiered = true // a lower trip's mark
			here, ok := s.walker.Locate(Point{X: 1000, Y: 2000})
			if !ok {
				t.Fatal("off the navigation")
			}
			if !s.claimOwn(here, at(time.Second)) {
				t.Fatal("no spot of its own level held")
			}
			if f := s.Farm(); !f.Held || f.Spot != 1 {
				t.Fatalf("farm %+v, want the own level's spot", f)
			}
			if s.visit.tiered != tt.tiered {
				t.Errorf("tiered = %v, want %v", s.visit.tiered, tt.tiered)
			}
		})
	}
}

// TestTakeStarterClearsTiered holds that a starter claim clears the mark of a lower trip.
func TestTakeStarterClearsTiered(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("low", 3000, 3, 3)}, 1)
	s := claimer(t, splitNav(t), reg, 3)
	s.visit.tiered = true // a lower trip's mark
	if !s.takeStarter([]Cand{{I: 0, At: Point{X: 3000, Y: 2000}}}) {
		t.Fatal("no starter spot claimed")
	}
	if f := s.Farm(); !f.Held || f.Spot != 0 {
		t.Fatalf("farm %+v, want the starter spot", f)
	}
	if s.visit.tiered {
		t.Error("tiered still set after a starter claim")
	}
}
