package spots

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLowerTripHook holds the claim's lower trip to its place in the pick
// (#1425): after the lower claim, the starter claim and the starter trip, for a
// bot that holds no spot that fits it and has no lower spot in walking reach,
// with the onward count it had.
func TestLowerTripHook(t *testing.T) {
	// farLower lies past the split navigation's wall: no walk reaches it.
	farLower := farmSpot("far lower", 9000, 3, 6)
	for _, tt := range []struct {
		name   string
		spots  []datapack.Spot
		picks  int
		called int
	}{
		{"none in reach", []datapack.Spot{farLower}, 1, 1},
		{"a lower spot in reach is claimed", []datapack.Spot{farLower, farmSpot("near lower", 2000, 3, 6)}, 1, 0},
		{"a lower spot held is kept", []datapack.Spot{farLower, farmSpot("near lower", 2000, 3, 6)}, 3, 0},
		{"a spot of its level in reach is claimed", []datapack.Spot{farLower, farmSpot("own", 2000, 18, 22)}, 1, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := claimer(t, splitNav(t), botclient.NewSpotRegistry(tt.spots, 1), 20)
			var called, onward int
			s.Hooks().Onward = func() int { return 2 }
			s.Hooks().LowerTrip = func(_ walk.NavPoint, _ time.Time, o int) bool {
				called++
				onward = o
				return false
			}
			for i := range tt.picks {
				s.pickSpot(at(time.Duration(i) * time.Hour))
			}
			if called != tt.called || tt.called > 0 && onward != 2 {
				t.Fatalf("LowerTrip ran %d times with onward %d, want %d times with 2", called, onward, tt.called)
			}
		})
	}
	t.Run("every lower spot in reach full: the hook runs, with Overflow it does not", func(t *testing.T) {
		for _, over := range []bool{false, true} {
			reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("far lower", 9000, 3, 6), farmSpot("near lower", 2000, 3, 6)}, 1)
			for {
				if _, ok := reg.ClaimN([]int{1}, 1); !ok {
					break
				}
			}
			s := claimer(t, splitNav(t), reg, 20)
			s.p.Spots.Overflow = over
			called := 0
			s.Hooks().LowerTrip = func(walk.NavPoint, time.Time, int) bool { called++; return false }
			s.pickSpot(at(0))
			if want := map[bool]int{false: 1, true: 0}[over]; called != want {
				t.Fatalf("Overflow %v: LowerTrip ran %d times, want %d", over, called, want)
			}
		}
	})
	t.Run("a hook that plans a trip ends the pick", func(t *testing.T) {
		s := claimer(t, splitNav(t), botclient.NewSpotRegistry([]datapack.Spot{farmSpot("far lower", 9000, 3, 6)}, 1), 20)
		s.Hooks().LowerTrip = func(walk.NavPoint, time.Time, int) bool { return true }
		s.pickSpot(at(0))
		if s.Farm().Held || s.Why() != "" {
			t.Fatalf("farm %+v, why %q after a lower trip, want no spot and no reason", s.Farm(), s.Why())
		}
	})
	t.Run("no hook is the feature off", func(t *testing.T) {
		s := claimer(t, splitNav(t), botclient.NewSpotRegistry([]datapack.Spot{farmSpot("far lower", 9000, 3, 6)}, 1), 20)
		s.pickSpot(at(0))
		if s.Why() == "" {
			t.Fatal("no reason with no trip")
		}
	})
}

// TestLogNoSpotTerms holds the terms logNoSpot adds to its INFO line (#1425):
// the spots of the bot's level and under its window, and none at DEBUG.
func TestLogNoSpotTerms(t *testing.T) {
	s := claimer(t, splitNav(t), botclient.NewSpotRegistry([]datapack.Spot{farmSpot("own", 9000, 18, 22), farmSpot("low", 9100, 3, 6)}, 1), 20)
	var logs bytes.Buffer
	s.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	here, _ := s.walker.Locate(Point{X: 1000, Y: 2000})
	s.logNoSpot(at(0), 0, &here)
	for _, want := range []string{"level=INFO", "own_spots=1", "own_model=0", "own_covered=0", "own_bars=0", "lower_spots=1", "lower_model=0"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log %q lacks %q", logs.String(), want)
		}
	}
	logs.Reset()
	s.logNoSpot(at(time.Minute), 0, &here)
	if !strings.Contains(logs.String(), "level=DEBUG") || strings.Contains(logs.String(), "own_spots") {
		t.Errorf("a repeated reason logged %q, want DEBUG with no terms", logs.String())
	}
}

// TestClaimLowerTiered holds the order a bot that took a lower trip claims by
// (#1457): the tiers 11 to 20 levels under it first, then further, then the
// nearer ones, where a bot that took none claims the highest monsters; a tiered
// bot keeps its spot against one of a worse tier with higher monsters.
func TestClaimLowerTiered(t *testing.T) {
	// A bot of level 20: "nearer" is 5 levels under it (tier 2), "best" 14 (tier 0).
	newSpots := func(tiered bool) *Spots {
		reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("nearer", 2000, 12, 15), farmSpot("best", 3000, 3, 6)}, 1)
		s := claimer(t, splitNav(t), reg, 20)
		s.visit.tiered = tiered
		return s
	}
	if s := newSpots(false); !s.claimLower(here(t, s), at(0)) || s.Farm().Spot != 0 {
		t.Errorf("an untiered bot farms %+v, want the highest monsters, nearer", s.Farm())
	}
	s := newSpots(true)
	if !s.claimLower(here(t, s), at(0)) || s.Farm().Spot != 1 {
		t.Fatalf("a tiered bot farms %+v, want the best tier", s.Farm())
	}
	if !s.claimLower(here(t, s), at(time.Hour)) || s.Farm().Spot != 1 {
		t.Errorf("a tiered bot holding the best tier farms %+v after a re-pick, want it kept", s.Farm())
	}
}

func here(t *testing.T, s *Spots) walk.NavPoint {
	t.Helper()
	h, ok := s.walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("the bot is not on the navigation")
	}
	return h
}
