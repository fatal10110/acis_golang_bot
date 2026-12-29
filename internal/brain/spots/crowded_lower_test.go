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
