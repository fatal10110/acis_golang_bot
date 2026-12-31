package spots

import (
	"fmt"
	"math"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// toadsAt are the toads of tiToads27 hitting so that the squire of level 14 kills about
// kills of them in the time it lasts: that time goes by the inverse of their P.Atk.
func toadsAt(t *testing.T, kills float64) datapack.Spot {
	t.Helper()
	base := tiToads27
	_, kill, die, ok := newRig(t, squire14, 3, nil, base).spots().PackOdds(&base, at(0))
	if !ok {
		t.Fatal("no odds for the toads")
	}
	combat := giantToad
	combat.PAtk *= die / kill / kills
	sp := base
	sp.Mobs = []datapack.Mob{{Level: 5, Count: 5, Combat: combat}}
	return sp
}

// TestDemandFitsAsksDemandKills holds the floor of a solo bot's demand claim (#1572): a
// lower spot whose monsters the bot kills fewer than demandKills of before it dies is no
// demand spot, though it fits by the row's margin of 2, so the fallback (LowerFits) takes it
// and a bot that holds it for a want keeps it (DemandReadFits).
func TestDemandFitsAsksDemandKills(t *testing.T) {
	for _, tt := range []struct {
		kills float64
		claim bool
	}{
		{2.5, false},
		{4.7, false},
		{5.3, true},
		{12, true},
	} {
		t.Run(fmt.Sprintf("%g kills", tt.kills), func(t *testing.T) {
			sp := toadsAt(t, tt.kills)
			s := newRig(t, squire14, 3, nil, sp).spots()
			if margin, kill, die, ok := s.PackOdds(&sp, at(0)); !ok || margin != 2 || math.Abs(die/kill/tt.kills-1) > .05 {
				t.Fatalf("PackOdds = %v, %v, %v, %v: want margin 2 and die/kill %v", margin, kill, die, ok, tt.kills)
			}
			if got := s.DemandFits(&sp, at(0)); got != tt.claim {
				t.Errorf("DemandFits = %v, want %v", got, tt.claim)
			}
			if !s.LowerFits(&sp, at(0)) || !s.DemandReadFits(&sp, at(0)) {
				t.Errorf("LowerFits = %v, DemandReadFits = %v: the floor is the claim's alone", s.LowerFits(&sp, at(0)), s.DemandReadFits(&sp, at(0)))
			}
		})
	}
}

// TestDemandFitsWithNoMargin holds that the floor is the model's: with the pack model off
// (SpotPolicy.Margin below 0) there is nothing to judge by and a thin spot is claimed as
// before.
func TestDemandFitsWithNoMargin(t *testing.T) {
	sp := toadsAt(t, 2.5)
	r := newRig(t, squire14, 3, nil, sp)
	r.p.Spots.Margin = -1
	if !r.spots().DemandFits(&sp, at(0)) {
		t.Error("DemandFits = false with the model off")
	}
}
