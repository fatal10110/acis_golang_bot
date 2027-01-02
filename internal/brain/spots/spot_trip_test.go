package spots

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDemandClaimTakesATrip holds what a demand claim does with the trip hook (#1769): the claim held
// for a want is handed to it, and with a trip planned the bot starts no walk to the spot. Only the
// trip's landing, not a correction in place, drops the spots the walk the route question read passed: a
// trip that never teleports leaves them, as the bot walks that walk. A level claim, and a want already
// taken, ask for no trip.
func TestDemandClaimTakesATrip(t *testing.T) {
	for _, tt := range []struct {
		name string
		// wanted is a demand candidate beside the level spot, took whether its want claim succeeds.
		wanted, took, trip bool
		asked              int
	}{
		{name: "a trip planned", wanted: true, took: true, trip: true, asked: 1},
		{name: "no trip: walked", wanted: true, took: true, asked: 1},
		{name: "the want taken by others", wanted: true, trip: true},
		{name: "a level claim", trip: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			list := []datapack.Spot{farmSpot("fit", 5000, 18, 22), farmSpot("source", 2000, 3, 10)}
			if !tt.wanted {
				list = list[:1]
			}
			s := claimer(t, splitNav(t), botclient.NewSpotRegistry(list, 1), 20)
			if tt.wanted {
				here, _ := s.walker.Locate(Point{X: 1000, Y: 2000})
				source, _ := s.spotPoint(1, here)
				s.Hooks().DemandCands = func(walk.NavPoint, time.Time) []Cand {
					return []Cand{{I: 1, D: 1, Line: 1000, At: source.At}}
				}
				s.Hooks().ClaimWantsAt = func(int, bool, time.Time) bool { return tt.took }
				// The source first: the level spot holds no want.
				s.p.Spots.Margin = -1
			}
			var asked []int
			var active bool
			s.Hooks().SpotTrip = func(_ walk.NavPoint, _ time.Time, i int) bool {
				asked, active = append(asked, i), tt.trip
				// The spots the route question read the walk to pass.
				s.visit.way = []int{0}
				return tt.trip
			}
			s.Hooks().TripActive = func() bool { return active }
			a, ok := s.Rule(at(time.Second))
			if len(asked) != tt.asked || tt.asked == 1 && asked[0] != 1 {
				t.Fatalf("SpotTrip asked of %v, want %d ask of the source (farm %+v)", asked, tt.asked, s.Farm())
			}
			if tt.asked == 0 {
				return
			}
			if f := s.Farm(); !f.Held || f.Spot != 1 || !f.Demand {
				t.Fatalf("farm %+v, want the source held for its want", f)
			}
			if walks := a.Kind() == botclient.ActMove; !ok || walks == tt.trip {
				t.Errorf("rule spot = kind %v %v, want a walk only with no trip", a.Kind(), ok)
			}
			// A correction in place, and a trip that ended with no teleport, keep the way.
			s.Warped(facts.OwnWarp{Fast: true})
			active = false
			if !slices.Equal(s.visit.way, []int{0}) {
				t.Errorf("way %v with no landing, want it kept", s.visit.way)
			}
			s.Warped(facts.OwnWarp{})
			if cleared := len(s.visit.way) == 0; cleared != tt.trip {
				t.Errorf("way %v after a landing, want it cleared only for a claim that took a gatekeeper", s.visit.way)
			}
		})
	}
	t.Run("the next claim's way is not dropped for a trip never made", func(t *testing.T) {
		s := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 20)
		s.visit.byGate = true
		s.setWay(&farRoute{passed: []routeHit{{i: 0}}}, true)
		s.Warped(facts.OwnWarp{})
		if !slices.Equal(s.visit.way, []int{0}) {
			t.Errorf("way %v, want the new claim's kept", s.visit.way)
		}
	})
	t.Run("a trip with no spot held stops no other rule", func(t *testing.T) {
		s := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 20)
		s.Hooks().TripActive = func() bool { return true }
		if a, ok := s.Rule(at(time.Second)); ok {
			t.Errorf("rule spot = kind %v, want no match", a.Kind())
		}
	})
}
