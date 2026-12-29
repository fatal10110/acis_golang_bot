package spots

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestHelperGroundSpotIsNeverOffered: no claim path of the new brain takes a
// spot on a helper caller's ground (#1628), beside a like spot it takes.
func TestHelperGroundSpotIsNeverOffered(t *testing.T) {
	open, tomb := yardSpot(420, 420), yardSpot(421, 421)
	for _, sp := range []*datapack.Spot{&open, &tomb} {
		sp.MinLevel, sp.MaxLevel, sp.MaximumNPCs = 10, 10, 4
	}
	tomb.HelperCaller = 27181
	r := newRig(t, squire{level: 10, pAtk: 100, pDef: 200, accuracy: 40, evasion: 40, atkSpd: 400, maxHP: 1000}, 10, nil, open, tomb)
	s := r.spots()
	all := r.cfg.Spots.Spots()
	checks := []struct {
		name string
		of   func(*datapack.Spot) bool
	}{
		{"SpotOpen", func(sp *datapack.Spot) bool { return s.SpotOpen(sp, t0) }},
		{"Fits", func(sp *datapack.Spot) bool { return s.Fits(sp, t0) }},
		{"StarterFits", func(sp *datapack.Spot) bool { return s.StarterFits(sp, t0) }},
	}
	for _, c := range checks {
		got := []bool{c.of(&all[0]), c.of(&all[1])}
		if !slices.Equal(got, []bool{true, false}) {
			t.Errorf("%s = %v, want the open spot alone", c.name, got)
		}
	}
	r.w.Self.Level = 30
	if got := []bool{s.LowerFits(&all[0], t0), s.LowerFits(&all[1], t0)}; !slices.Equal(got, []bool{true, false}) {
		t.Errorf("LowerFits = %v, want the open spot alone", got)
	}
}

// TestEarningModeSkipsHelperGround: the earning mode, which asks no fit of a
// spot, takes none on a helper caller's ground either.
func TestEarningModeSkipsHelperGround(t *testing.T) {
	tomb, easy := farmSpot("tomb", 2000, 25, 28), farmSpot("easy", 3000, 25, 30)
	tomb.HelperCaller = 27181
	s := claimer(t, splitNav(t), botclient.NewSpotRegistry([]datapack.Spot{tomb, easy}, 1), 20)
	s.w.Self.DeathPenalty = 2
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || !f.Earning || f.Spot != 1 {
		t.Fatalf("farm %+v, want the earning mode on the farmable spot", f)
	}
}
