package spots

import (
	"log/slog"
	"math"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of what a death costs a spot's worth (#1572). The bot is a level 14 squire (margin 2) at
// (1000, 2000) of the split navigation; every spot is five toads of the same drop, so what differs in
// a spot's value is the odds of the fight (how long the bot lasts against the toads' P. Atk) and
// the drop share of their level. A level 14 toad of P. Atk 30 leaves the squire lasting 2.2 kills (it passes
// the fit, which asks 2, and pays nothing), 24 lasts it 2.8 (pays a sixth of its worth), a level 6 one of 5 lasts it 15.

const payOreMob = toadNPC + 20

// paySpot is a spot of five toads of level mob and P. Atk atk at x, for the levels mob-2 to mob.
func paySpot(name string, x int32, mob int, atk float64) datapack.Spot {
	toad := giantToad
	toad.PAtk = atk
	s := tiToads27
	s.Maker, s.Center, s.MaximumNPCs = name, datapack.Point{X: x, Y: 2000}, 6
	s.MinLevel, s.MaxLevel, s.AggroLevel = mob-2, mob, mob
	s.Mobs = []datapack.Mob{{NPCID: payOreMob, Level: mob, Count: 5, Combat: toad}}
	s.Monsters = s.Mobs
	return s
}

// payBot is the squire on the navigation, picking among spots; the drop of the toads is one ore a
// kill (150 adena, 75 sold) unless barren.
func payBot(t *testing.T, barren bool, spots ...datapack.Spot) *Spots {
	t.Helper()
	dp := &datapack.Datapack{NPCs: map[int32]datapack.NPC{}, Prices: map[int32]int32{valueOre: 150}}
	if !barren {
		dp.NPCs[payOreMob] = dropsOf(datapack.DropKindDrop, 100, valueOre, 100, 1, 1)
	}
	r := newRig(t, squire14, 0, dp, spots...)
	n := splitNav(t)
	r.w.SetGround(n.Engine)
	r.w.Self.RunSpeed = 120
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 1000, Y: 2000}}, t0)
	s := r.spots()
	s.SetWalker(walk.New(r.w, fakeClock{}, slog.New(slog.DiscardHandler), botmetrics.NewRegistry().NewBot(), n, walk.Hooks{Dry: func() { s.Dry() }}))
	return s
}

// TestNetWorthOfDeaths holds the shared rule (#1572): the value of a spot, in the pick (HuntValues)
// and the earning mode (EarnRate), is its worth at no price on a death times what the bot's deaths
// leave of the hour (paidShare); the kill time of a drive's hunt (KillTime) has no share.
func TestNetWorthOfDeaths(t *testing.T) {
	spots := []datapack.Spot{paySpot("thin", 2500, 14, 30), paySpot("mid", 3000, 14, 24), paySpot("safe", 3500, 14, 5)}
	s := payBot(t, false, spots...)
	cands := []Cand{{I: 0}, {I: 1}, {I: 2}}
	now := at(0)
	free := map[string]float64{}
	earnFree := map[string]float64{}
	killFree := map[string]float64{}
	for i, sp := range spots {
		free[sp.Maker] = s.HuntValues(cands, now)[i]
		earnFree[sp.Maker], _ = s.EarnRate(&spots[i])
		killFree[sp.Maker], _ = s.KillTime(&spots[i])
		if free[sp.Maker] <= 0 || earnFree[sp.Maker] <= 0 {
			t.Fatalf("%s is worth %v, earns %v with no price on a death, want both over 0", sp.Maker, free[sp.Maker], earnFree[sp.Maker])
		}
	}
	priceDeaths(t)
	for i, sp := range spots {
		_, kill, die, ok := s.PackOdds(&spots[i], now)
		if !ok {
			t.Fatalf("%s: no odds", sp.Maker)
		}
		share := paidShare(kill, die)
		if got := s.HuntValues(cands, now)[i]; math.Abs(got-free[sp.Maker]*share) > 1e-6*free[sp.Maker] {
			t.Errorf("%s: value %v, want %v (worth) * %v (the share at die/kill %.2f)", sp.Maker, got, free[sp.Maker], share, die/kill)
		}
		// The earning mode's bound is margin 1, its die and kill those of killOdds.
		ekill, edie, _ := s.killOdds(&spots[i])
		if got, _ := s.EarnRate(&spots[i]); math.Abs(got-earnFree[sp.Maker]*paidShare(ekill, edie)) > 1e-6*earnFree[sp.Maker] {
			t.Errorf("%s: earns %v, want %v * %v", sp.Maker, got, earnFree[sp.Maker], paidShare(ekill, edie))
		}
		if got, _ := s.KillTime(&spots[i]); got != killFree[sp.Maker] {
			t.Errorf("%s: kill time %v with a price on a death, want %v: a drive's hunt has no worth to refuse by", sp.Maker, got, killFree[sp.Maker])
		}
	}
	if _, thin := s.HuntValues(cands, now)[0]; thin {
		t.Error("the thin spot (dies in 2.2 kills) has a value, want none: it pays nothing")
	}
	if got, ok := s.HuntValueStock(0, nil), true; !ok || got != 0 {
		t.Errorf("the thin spot's stock value %v, want 0 (HuntValueStock takes the rule too)", got)
	}
}

// TestClaimLowerTakesTheWorthNotTheEdge holds claimLower's order (#1572): with no price on a death the
// highest monsters (the spot the model passes at its edge), with one the spot worth more net of the
// deaths, here the deeper one, safe, though its drops are cut.
func TestClaimLowerTakesTheWorthNotTheEdge(t *testing.T) {
	spots := []datapack.Spot{paySpot("edge", 2000, 10, 24), paySpot("deep", 3000, 6, 5)}
	for _, tt := range []struct {
		name  string
		price bool
		want  string
	}{{"no price: the highest monsters", false, "edge"}, {"priced: the worth", true, "deep"}} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.price {
				priceDeaths(t)
			}
			s := payBot(t, false, spots...)
			if !s.claimLower(here(t, s), at(0)) {
				t.Fatal("no lower spot claimed")
			}
			if got := s.spotAt(s.Farm().Spot).Maker; got != tt.want {
				t.Errorf("claimed %s, want %s", got, tt.want)
			}
		})
	}
	t.Run("nothing worth anything: the highest monsters as it was", func(t *testing.T) {
		priceDeaths(t)
		s := payBot(t, true, spots...)
		if !s.claimLower(here(t, s), at(0)) || s.spotAt(s.Farm().Spot).Maker != "edge" {
			t.Errorf("claimed %+v, want the edge spot: with no worth to rank by the order is the monsters'", s.Farm())
		}
	})
	t.Run("a held lower spot is left for a better one only", func(t *testing.T) {
		priceDeaths(t)
		s := payBot(t, false, spots...)
		s.claimLower(here(t, s), at(0))
		first := s.Farm().Spot
		s.claimLower(here(t, s), at(0).Add(3600e9))
		if s.Farm().Spot != first {
			t.Errorf("re-pick moved the bot from spot %d to %d, want it kept", first, s.Farm().Spot)
		}
	})
}

// TestThinSpotsOfItsLevelYieldToALowerThatPays holds claimSpot's bound (#1572): a bot whose every spot
// of its level pays nothing takes a lower spot that pays, else keeps the thin one it has today; a
// spot that pays something is taken as before.
func TestThinSpotsOfItsLevelYieldToALowerThatPays(t *testing.T) {
	for _, tt := range []struct {
		name   string
		price  bool
		barren bool
		spots  []datapack.Spot
		want   string
	}{
		{"no price: the spot of its level, as it was", false, false, []datapack.Spot{paySpot("thin", 2500, 14, 30), paySpot("deep", 3000, 6, 5)}, "thin"},
		{"thin spot of its level, a lower that pays", true, false, []datapack.Spot{paySpot("thin", 2500, 14, 30), paySpot("deep", 3000, 6, 5)}, "deep"},
		{"thin spot of its level, no lower in reach", true, false, []datapack.Spot{paySpot("thin", 2500, 14, 30)}, "thin"},
		{"thin spot of its level, a lower worth nothing", true, true, []datapack.Spot{paySpot("thin", 2500, 14, 30), paySpot("deep", 3000, 6, 5)}, "thin"},
		{"a spot of its level that pays something is taken", true, false, []datapack.Spot{paySpot("mid", 2500, 14, 24), paySpot("deep", 3000, 6, 5)}, "mid"},
		{"one of two that pays nothing and one that pays", true, false, []datapack.Spot{paySpot("thin", 2500, 14, 30), paySpot("mid", 2700, 14, 24), paySpot("deep", 3000, 6, 5)}, "mid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.price {
				priceDeaths(t)
			}
			s := payBot(t, tt.barren, tt.spots...)
			s.pickSpot(at(0))
			if !s.Farm().Held {
				t.Fatal("the bot holds no spot")
			}
			if got := s.spotAt(s.Farm().Spot).Maker; got != tt.want {
				t.Errorf("claimed %s, want %s", got, tt.want)
			}
		})
	}
}
