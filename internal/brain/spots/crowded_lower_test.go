package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestClaimLowerRanksCrowdedSpotsLast holds claimLower's preference (#1659): a lower spot the
// mean passes and the reading with the neighbors added fails (crowded) ranks after every one
// the reading passes, though its monsters are higher; it is still claimed when it is the only
// one; a bot holding it leaves it for one that passes; and a bot on a lower trip keeps to the
// trip's tiers, the preference ordering within a tier only.
func TestClaimLowerRanksCrowdedSpotsLast(t *testing.T) {
	// A level 14 squire is over both spots by the window: the crowded toads of level 7 and the
	// lone ones of level 5.
	crowd := crowded(8)
	crowd.Maker, crowd.MinLevel, crowd.MaxLevel = "crowd", 7, 7
	lone := tiToads27
	lone.Maker = "lone"
	for _, sp := range []*datapack.Spot{&crowd, &lone} {
		sp.MaximumNPCs, sp.Center = 3, datapack.Point{X: 2000, Y: 2000}
	}
	claim := func(t *testing.T, s *Spots, when time.Duration) string {
		t.Helper()
		if !s.claimLower(here(t, s), at(when)) {
			t.Fatal("no lower spot claimed")
		}
		return s.spotAt(s.Farm().Spot).Maker
	}
	bot := func(t *testing.T, spots ...datapack.Spot) (*Spots, *botclient.SpotRegistry) {
		t.Helper()
		s := payBotOn(t, &datapack.Datapack{}, nil, spots...)
		reg := s.registry()
		if !s.lowerFits(&crowd, at(0)) || s.readFits(&crowd, at(0)) || !s.readFits(&lone, at(0)) {
			t.Fatal("setup: want the crowded spot to pass the mean and fail the reading, the lone one to pass both")
		}
		return s, reg
	}
	t.Run("a passing spot before a crowded one of higher monsters", func(t *testing.T) {
		s, _ := bot(t, crowd, lone)
		if got := claim(t, s, 0); got != "lone" {
			t.Errorf("claimed %s, want lone", got)
		}
	})
	t.Run("the only one is still claimed", func(t *testing.T) {
		s, _ := bot(t, crowd)
		if got := claim(t, s, 0); got != "crowd" {
			t.Errorf("claimed %s, want crowd", got)
		}
	})
	t.Run("a held crowded spot is left for a passing one", func(t *testing.T) {
		s, reg := bot(t, crowd, lone)
		// The passing spot is full at the first pick, so the bot takes the crowded one.
		if i, ok := reg.ClaimN([]int{1}, 1); !ok || i != 1 {
			t.Fatal("setup: the lone spot takes no other bot")
		}
		if got := claim(t, s, 0); got != "crowd" {
			t.Fatalf("claimed %s with the passing spot full, want crowd", got)
		}
		reg.ReleaseN(1, 1)
		if got := claim(t, s, time.Hour); got != "lone" {
			t.Errorf("holding crowd, claimed %s, want lone", got)
		}
	})
	t.Run("a held passing spot is not left for a crowded one", func(t *testing.T) {
		s, reg := bot(t, crowd, lone)
		if i, ok := reg.ClaimN([]int{0}, 1); !ok || i != 0 {
			t.Fatal("setup: the crowded spot takes no other bot")
		}
		claim(t, s, 0)
		reg.ReleaseN(0, 1)
		if got := claim(t, s, time.Hour); got != "lone" {
			t.Errorf("holding lone, claimed %s, want it kept", got)
		}
	})
	t.Run("a lower trip keeps to its tiers", func(t *testing.T) {
		// At level 30 the crowded toads are 23 under, the second tier of a lower trip, and the
		// lone spot of level 25 is 5 under, the third: the crowded one stays first.
		near := lone
		near.MinLevel, near.MaxLevel = 25, 25
		s, _ := bot(t, near, crowd)
		s.w.Self.Level = 30
		s.visit.tiered = true
		if tc, tn := botclient.LowerTier(30, crowd.MaxLevel), botclient.LowerTier(30, near.MaxLevel); tn != tc+1 {
			t.Fatalf("setup: tiers %d and %d, want the crowded spot one tier better", tc, tn)
		}
		if got := claim(t, s, 0); got != "crowd" {
			t.Errorf("claimed %s, want the crowded spot of the trip's better tier", got)
		}
	})
}

// TestClaimLowerPrefersPassingSpotsAtTheClaim holds the preference against the registry's caps
// and limits (#1659), which know no reading: of two spots of one level the passing one with room
// is shared before an empty crowded one is taken, and past the caps the passing one is shared
// though the crowded one is filled less, on a lower trip as well. The caps come first: a crowded
// spot with room goes before a passing one shared past its cap.
func TestClaimLowerPrefersPassingSpotsAtTheClaim(t *testing.T) {
	const crowdSpot, loneSpot = 0, 1
	for _, c := range []struct {
		name string
		// The bots at each spot before the pick.
		crowd, lone int
		crowdLevel  int
		tiered      bool
		want        string
	}{
		{name: "a passing spot shared before an empty crowded one", lone: 1, crowdLevel: 5, want: "lone"},
		{name: "past the caps the passing spot, though the crowded one is filled less", crowd: 3, lone: 4, crowdLevel: 7, want: "lone"},
		{name: "past the caps on a lower trip", crowd: 3, lone: 4, crowdLevel: 4, tiered: true, want: "lone"},
		{name: "a crowded spot with room before a passing one past its cap", crowd: 1, lone: 3, crowdLevel: 5, want: "crowd"},
	} {
		t.Run(c.name, func(t *testing.T) {
			crowd := crowded(8)
			crowd.Maker, crowd.MinLevel, crowd.MaxLevel = "crowd", c.crowdLevel, c.crowdLevel
			lone := tiToads27
			lone.Maker, lone.MinLevel, lone.MaxLevel = "lone", 5, 5
			for _, sp := range []*datapack.Spot{&crowd, &lone} {
				// A cap of 3 and a limit of 9.
				sp.MaximumNPCs, sp.Center = 9, datapack.Point{X: 2000, Y: 2000}
			}
			s := payBotOn(t, &datapack.Datapack{}, nil, crowd, lone)
			s.p.Spots.Overflow, s.visit.tiered = true, c.tiered
			if !s.lowerFits(&crowd, at(0)) || s.readFits(&crowd, at(0)) || !s.readFits(&lone, at(0)) {
				t.Fatal("setup: want the crowded spot to pass the mean and fail the reading, the lone one to pass both")
			}
			level := int(s.w.Self.Level)
			if c.tiered && botclient.LowerTier(level, crowd.MaxLevel) != botclient.LowerTier(level, lone.MaxLevel) {
				t.Fatalf("setup: level %d, want both spots in one tier of the trip", level)
			}
			reg := s.registry()
			if !reg.HasRoomFor(crowdSpot, 3) || reg.HasRoomFor(crowdSpot, 4) || !reg.WithinLimit(crowdSpot, 9) {
				t.Fatal("setup: want a cap of 3 and a limit of 9")
			}
			for spot, bots := range map[int]int{crowdSpot: c.crowd, loneSpot: c.lone} {
				for range bots {
					if _, ok := reg.ClaimOverN([]int{spot}, 1); !ok {
						t.Fatalf("setup: spot %d takes no other bot", spot)
					}
				}
			}
			if !s.claimLower(here(t, s), at(0)) {
				t.Fatal("no lower spot claimed")
			}
			if got := s.spotAt(s.Farm().Spot).Maker; got != c.want {
				t.Errorf("claimed %s, want %s", got, c.want)
			}
		})
	}
}
