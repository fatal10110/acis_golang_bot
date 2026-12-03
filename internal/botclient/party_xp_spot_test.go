package botclient

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// expSpot is a spot of five passive toads of level at x, each kill worth exp.
func expSpot(name string, x int32, level int, exp float64) datapack.Spot {
	s := earnSpot(name, x)
	s.MinLevel, s.MaxLevel, s.AggroLevel, s.Aggressive = level, level, 0, 0
	s.Mobs = []datapack.Mob{{NPCID: toadNPC, Level: level, Count: 5, Combat: giantToad, Exp: exp}}
	s.Monsters = s.Mobs
	return s
}

// TestKillFalloff checks the falloff against the server's KillRewardExpAndSp
// (player/reward.go) as a table: none up to 5 levels over the monster, then
// 5/6 a level, with no floor.
func TestKillFalloff(t *testing.T) {
	tests := []struct {
		top, mob int
		want     float64
	}{
		{30, 30, 1},
		{30, 25, 1},
		{30, 24, 5.0 / 6},
		{30, 20, math.Pow(5.0/6, 5)},
		{30, 7, math.Pow(5.0/6, 18)},
		{5, 30, 1},
	}
	for _, tt := range tests {
		if got := DefaultKillFalloff().share(tt.top, tt.mob); math.Abs(got-tt.want) > 1e-12 {
			t.Errorf("share(%d, %d) = %v, want %v", tt.top, tt.mob, got, tt.want)
		}
	}
}

// TestPartyWideBandSpot (#1007): a leader of bot members at levels 5 and 30
// fits the spots safe for level 5 (none of them above 7), not the one that
// fits level 30 alone nor the one above 7, and ranks them by the exp an hour
// the server's falloff at level 30 leaves: the level 7 toads at 100 exp
// a kill, (5/6)^18 of it paid, over the nearer level 2 ones at 200, (5/6)^23
// of it paid, which raw exp or the walk would pick. It keeps the spot at its
// next pick: a wide band's leader outlevels none of its spots, where a solo
// bot of 30 does.
func TestPartyWideBandSpot(t *testing.T) {
	spots := []datapack.Spot{
		expSpot("lv2", 1000, 2, 200), expSpot("lv7", 3000, 7, 100), expSpot("lv9", 500, 9, 1000), expSpot("lv28", 800, 28, 5000),
	}
	b := newLeadSpotBrain(t, 30, []PartyMember{mate(abelID, 5)}, spots...)
	setSquire(b, squire6, 5)
	b.world.Self.Level = 30

	lo, hi, band := b.fitBand()
	if lo != 5 || hi != 30 || !band || !b.leadsWide() {
		t.Fatalf("fitBand %d, %d, %v (wide %v), want 5, 30, a wide band", lo, hi, band, b.leadsWide())
	}
	var fit []string
	for i := range spots {
		if b.persona.Spots.fitsBand(&spots[i], lo, hi) {
			fit = append(fit, spots[i].Maker)
		}
	}
	if !slices.Equal(fit, []string{"lv2", "lv7"}) {
		t.Fatalf("fits %q, want the spots safe for level 5", fit)
	}
	cands := []spotCand{{i: 0, d: 1000}, {i: 1, d: 3000}}
	rates := b.partyExpRates(cands, at(0))
	if rates[0] <= 0 || rates[1] <= rates[0] {
		t.Fatalf("exp an hour %v, want the level 7 toads over the level 2 ones", rates)
	}
	b.ruleSpot(at(time.Second))
	if !b.spot.held || spots[b.spot.idx].Maker != "lv7" {
		t.Fatalf("spot %+v: want lv7 claimed", b.spot)
	}
	if b.outleveled() || b.misfit() {
		t.Fatalf("outleveled %v misfit %v at lv7, want neither", b.outleveled(), b.misfit())
	}
	b.spot.retryAt = time.Time{}
	b.ruleSpot(at(time.Minute))
	if !b.spot.held || spots[b.spot.idx].Maker != "lv7" {
		t.Fatalf("spot %+v after a re-pick: want lv7 kept", b.spot)
	}

	solo := newSpotBrain(t, 30, spots...)
	spotAt(solo, 1, false, 1)
	if !solo.outleveled() {
		t.Fatal("a solo bot of 30 at lv7 not outlevelled")
	}
}

// TestPartyBandSpotUnpriced (#1007): bot members at levels 10 and 15, a band
// spots fit, take the spot fitsBand picks as before: the level 12 toads, far
// and at 10 exp a kill, not the near level 11 ones at 1,000, which their
// level 15 member outlevels by more than Above. No exp rank runs.
func TestPartyBandSpotUnpriced(t *testing.T) {
	spots := []datapack.Spot{expSpot("rich11", 1000, 11, 1000), expSpot("top12", 4000, 12, 10)}
	b := newLeadSpotBrain(t, 10, []PartyMember{mate(abelID, 15)}, spots...)
	setSquire(b, squire6, 5)
	b.world.Self.Level = 10
	if b.leadsWide() {
		t.Fatal("a band of 10 to 15 wide")
	}
	b.ruleSpot(at(time.Second))
	if !b.spot.held || spots[b.spot.idx].Maker != "top12" {
		t.Fatalf("spot %+v: want top12 claimed", b.spot)
	}
}
