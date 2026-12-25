package spots

import (
	"log/slog"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of what a death costs a spot's worth (#1572). The bot is a level 14 squire (margin 2) at
// (1000, 2000) of the split navigation; every spot is five toads of the same drop, so what differs in
// a spot's value is the odds of the fight (how long the bot lasts against the toads' P. Atk) and
// the drop share of their level. A level 14 toad of P. Atk 30 leaves the squire lasting 2.2 kills (it passes
// the fit, which asks 2, and pays nothing), 15 lasts it 4.4 (pays a fifth of its worth), a level 6 one of 5 lasts it 15.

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
	return payBotOn(t, dp, nil, spots...)
}

// payBotOn is payBot over datapack dp, with set called on the rig before its spots are built.
func payBotOn(t *testing.T, dp *datapack.Datapack, set func(*rig), spots ...datapack.Spot) *Spots {
	t.Helper()
	r := newRig(t, squire14, 0, dp, spots...)
	if set != nil {
		set(r)
	}
	n := splitNav(t)
	r.w.SetGround(n.Engine)
	r.w.Self.RunSpeed = 120
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 1000, Y: 2000}}, t0)
	s := r.spots()
	s.SetWalker(walk.New(r.w, fakeClock{}, slog.New(slog.DiscardHandler), botmetrics.NewRegistry().NewBot(), n, walk.Hooks{Dry: func() { s.Dry() }}))
	return s
}

// TestNetWorthOfDeaths holds the shared rule (#1572): the value of a spot, in the pick (HuntValues)
// and the earning mode (EarnRate), is its worth at no price times what the bot's deaths leave of
// the hour (payPrice.share) over the kills an hour with the time between kills (killsAnHour); the
// orders' unit (the stock variants) has no time between kills; the kill time of a drive's hunt
// (KillTime) has neither.
func TestNetWorthOfDeaths(t *testing.T) {
	spots := []datapack.Spot{paySpot("thin", 2500, 14, 30), paySpot("mid", 3000, 14, 15), paySpot("safe", 3500, 14, 5)}
	s := payBot(t, false, spots...)
	cands := []Cand{{I: 0}, {I: 1}, {I: 2}}
	now := at(0)
	type worth struct{ hunt, earn, stockHunt, stockEarn, kill float64 }
	read := func(i int) worth {
		var w worth
		w.hunt = s.HuntValues(cands, now)[i]
		w.earn, _ = s.EarnRate(&spots[i])
		w.stockHunt = s.HuntValueStock(i, nil)
		w.stockEarn, _ = s.EarnRateStock(&spots[i])
		w.kill, _ = s.KillTime(&spots[i])
		return w
	}
	near := func(got, want float64) bool { return math.Abs(got-want) <= 1e-6*math.Abs(want) }
	s.price = payPrice{}
	free := make([]worth, len(spots))
	for i, sp := range spots {
		if free[i] = read(i); free[i].hunt <= 0 || free[i].earn <= 0 || free[i].stockHunt <= 0 || free[i].stockEarn <= 0 {
			t.Fatalf("%s is worth %+v with no price, want every worth over 0", sp.Maker, free[i])
		}
	}
	s.price = payPrice{death: defaultDeathSeconds}
	for i, sp := range spots {
		_, kill, die, ok := s.PackOdds(&spots[i], now)
		if !ok {
			t.Fatalf("%s: no odds", sp.Maker)
		}
		got, share := read(i), s.price.share(kill, die)
		if !near(got.hunt, free[i].hunt*share) {
			t.Errorf("%s: value %v, want %v (worth) * %v (the share at die/kill %.2f)", sp.Maker, got.hunt, free[i].hunt, share, die/kill)
		}
		if !near(got.stockHunt, free[i].stockHunt*share) {
			t.Errorf("%s: stock value %v, want %v * %v (the stock variants take the share too)", sp.Maker, got.stockHunt, free[i].stockHunt, share)
		}
		// The earning mode's bound is margin 1, its die and kill those of killOdds.
		ekill, edie, _ := s.killOdds(&spots[i])
		eshare := s.price.share(ekill, edie)
		if !near(got.earn, free[i].earn*eshare) || !near(got.stockEarn, free[i].stockEarn*eshare) {
			t.Errorf("%s: earns %v (stock %v), want %v (%v) * %v", sp.Maker, got.earn, got.stockEarn, free[i].earn, free[i].stockEarn, eshare)
		}
		if got.kill != free[i].kill {
			t.Errorf("%s: kill time %v with a price on a death, want %v: a drive's hunt has no worth to refuse by", sp.Maker, got.kill, free[i].kill)
		}
	}
	if _, thin := s.HuntValues(cands, now)[0]; thin {
		t.Error("the thin spot (dies in 2.2 kills) has a value, want none: it pays nothing")
	}
	// The time between kills: the pick and the earning mode take it, the orders' unit does not.
	s.price = payPrice{gap: defaultKillGap}
	for i, sp := range spots {
		got, kill := read(i), free[i].kill
		ekill, _, _ := s.killOdds(&spots[i])
		if want := free[i].hunt * kill / (kill + defaultKillGap); !near(got.hunt, want) {
			t.Errorf("%s: value %v with %v s between kills, want %v", sp.Maker, got.hunt, defaultKillGap, want)
		}
		if want := free[i].earn * ekill / (ekill + defaultKillGap); !near(got.earn, want) {
			t.Errorf("%s: earns %v with %v s between kills, want %v", sp.Maker, got.earn, defaultKillGap, want)
		}
		if !near(got.stockHunt, free[i].stockHunt) || !near(got.stockEarn, free[i].stockEarn) {
			t.Errorf("%s: stock worth %v / %v, want %v / %v: the orders' unit has no time between kills", sp.Maker, got.stockHunt, got.stockEarn, free[i].stockHunt, free[i].stockEarn)
		}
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
			s := payBot(t, false, spots...)
			if !tt.price {
				s.price = payPrice{}
			}
			if !s.claimLower(here(t, s), at(0)) {
				t.Fatal("no lower spot claimed")
			}
			if got := s.spotAt(s.Farm().Spot).Maker; got != tt.want {
				t.Errorf("claimed %s, want %s", got, tt.want)
			}
		})
	}
	t.Run("nothing worth anything: the highest monsters as it was", func(t *testing.T) {
		s := payBot(t, true, spots...)
		if !s.claimLower(here(t, s), at(0)) || s.spotAt(s.Farm().Spot).Maker != "edge" {
			t.Errorf("claimed %+v, want the edge spot: with no worth to rank by the order is the monsters'", s.Farm())
		}
	})
	t.Run("a held lower spot is left for a better one only", func(t *testing.T) {
		s := payBot(t, false, spots...)
		s.claimLower(here(t, s), at(0))
		first := s.Farm().Spot
		s.claimLower(here(t, s), at(0).Add(3600e9))
		if s.Farm().Spot != first {
			t.Errorf("re-pick moved the bot from spot %d to %d, want it kept", first, s.Farm().Spot)
		}
	})
	t.Run("a demand spot whose hold ended is kept by its own worth, the want claims given back", func(t *testing.T) {
		s := payBot(t, false, spots...)
		released := 0
		s.hooks.ReleaseWants = func() { released++ }
		s.claimLower(here(t, s), at(0))
		if got := s.spotAt(s.Farm().Spot).Maker; got != "deep" {
			t.Fatalf("claimed %s, want deep", got)
		}
		s.visit.demand, released = true, 0
		for k := range 4 {
			s.pickSpot(at(0).Add(time.Duration(k+1) * 2 * time.Minute))
			if got := s.spotAt(s.Farm().Spot).Maker; got != "deep" {
				t.Fatalf("pick %d holds %s, want deep: the edge spot is worth less, only its monsters are higher", k, got)
			}
		}
		if released != 1 || s.visit.demand {
			t.Errorf("want claims released %d times, demand hold %v: the spot kept as an ordinary lower spot gives them back once", released, s.visit.demand)
		}
	})
	t.Run("a live demand hold past the spot's cap keeps its claims", func(t *testing.T) {
		s := payBot(t, false, spots...)
		released := 0
		s.hooks.ReleaseWants = func() { released++ }
		s.hooks.DemandHolds = func() bool { return true }
		s.claimLower(here(t, s), at(0))
		first := s.Farm().Spot
		s.visit.demand, released = true, 0
		for k := 0; !s.registry().OverCap(first) && k < 100; k++ {
			s.registry().ClaimOverN([]int{first}, 1)
		}
		if !s.registry().OverCap(first) {
			t.Fatal("the held spot is not past its cap")
		}
		s.pickSpot(at(0).Add(3 * time.Minute))
		if got := s.spotAt(s.Farm().Spot).Maker; got != "deep" || !s.visit.demand || released != 0 {
			t.Errorf("holds %s, demand %v, released %d: a live hold keeps the spot, its claim and its want", got, s.visit.demand, released)
		}
	})
	t.Run("a demand spot whose hold ended is left for one worth more", func(t *testing.T) {
		s := payBot(t, false, spots...)
		s.price = payPrice{}
		s.claimLower(here(t, s), at(0))
		if got := s.spotAt(s.Farm().Spot).Maker; got != "edge" {
			t.Fatalf("claimed %s, want edge", got)
		}
		s.price, s.visit.demand = defaultPrice, true
		s.claimLower(here(t, s), at(0).Add(2*time.Minute))
		if got := s.spotAt(s.Farm().Spot).Maker; got != "deep" {
			t.Errorf("re-pick holds %s, want deep, worth more", got)
		}
	})
	t.Run("the want that took it there is not the held demand spot's worth", func(t *testing.T) {
		// The edge spot's toads drop the wanted gem (no shop buys it), the deep spot's do not: with the want counted the
		// edge spot is worth the more and the bot stays on it; a demand spot whose hold ended is
		// judged without it, a plain lower spot with it.
		const edgeMob = payOreMob + 1
		edge, deep := paySpot("edge", 2000, 10, 24), paySpot("deep", 3000, 6, 5)
		edge.Mobs[0].NPCID = edgeMob
		edge.Monsters = edge.Mobs
		for _, tt := range []struct {
			name   string
			demand bool
			want   string
		}{{"a demand spot whose hold ended", true, "deep"}, {"a plain lower spot", false, "edge"}} {
			t.Run(tt.name, func(t *testing.T) {
				ore := dropsOf(datapack.DropKindDrop, 100, valueOre, 100, 1, 1)
				gem := ore
				gem.Drops = append(slices.Clone(ore.Drops), dropsOf(datapack.DropKindDrop, 100, valueGem, 100, 1, 1).Drops...)
				dp := &datapack.Datapack{
					NPCs:   map[int32]datapack.NPC{payOreMob: ore, edgeMob: gem},
					Prices: map[int32]int32{valueOre: 150},
				}
				s := payBotOn(t, dp, func(r *rig) {
					reg := botclient.NewStoreRegistry(nil, r.cfg.Travel, 1, 0)
					var piece botclient.WantPiece
					piece.SetItem(valueGem)
					piece.SetUnits(1)
					piece.SetPrice(40000)
					reg.SetWants(70, []botclient.WantPiece{piece})
					runLedgerOnce(t, reg)
					r.cfg.Market = reg
					r.hooks.DemandWants = func(time.Time) map[int32]int64 { return map[int32]int64{valueGem: 1} }
					demand := view.DemandSettings(r.cfg)
					demand.Weight = 2
					r.cfg.Spots.SetDemand(demand)
				}, edge, deep)
				s.price = payPrice{}
				s.claimLower(here(t, s), at(0))
				if got := s.spotAt(s.Farm().Spot).Maker; got != "edge" {
					t.Fatalf("claimed %s, want edge", got)
				}
				s.price, s.visit.demand = defaultPrice, tt.demand
				s.claimLower(here(t, s), at(0).Add(2*time.Minute))
				if got := s.spotAt(s.Farm().Spot).Maker; got != tt.want {
					t.Errorf("re-pick holds %s, want %s", got, tt.want)
				}
			})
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
		{"a spot of its level that pays something is taken", true, false, []datapack.Spot{paySpot("mid", 2500, 14, 15), paySpot("deep", 3000, 6, 5)}, "mid"},
		{"one of two that pays nothing and one that pays", true, false, []datapack.Spot{paySpot("thin", 2500, 14, 30), paySpot("mid", 2700, 14, 15), paySpot("deep", 3000, 6, 5)}, "mid"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := payBot(t, tt.barren, tt.spots...)
			if !tt.price {
				s.price = payPrice{}
			}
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

// TestThinSpotYieldsAndStaysLower holds that a bot that took the lower spot in place of a thin one of
// its level keeps it at the picks after (#1572): the pick looks again every spotRetry for a lower
// spot (bandRepicks), the held one is not among the candidates, and with no other that pays it is
// the spot the bot holds, not the thin one it left.
func TestThinSpotYieldsAndStaysLower(t *testing.T) {
	s := payBot(t, false, paySpot("thin", 2500, 14, 30), paySpot("deep", 3000, 6, 5))
	for k := range 6 {
		s.pickSpot(at(0).Add(time.Duration(k) * 2 * time.Minute))
		if got := s.spotAt(s.Farm().Spot).Maker; !s.Farm().Held || got != "deep" {
			t.Fatalf("pick %d: holds %q (held %v), want deep", k, got, s.Farm().Held)
		}
	}
}

// TestEarnOrderKeepsTheSpotsThatPayNothing holds that the earning mode's step 1 (rich) loses no
// spot to the price (#1572): the spots that pay come first by what they pay, then those whose deaths
// take it all, by their worth before them, at the shipped price.
func TestEarnOrderKeepsTheSpotsThatPayNothing(t *testing.T) {
	spots := []datapack.Spot{paySpot("thin", 2500, 14, 30), paySpot("mid", 3000, 14, 15), paySpot("safe", 3500, 14, 5), paySpot("thinner", 2000, 8, 40)}
	s := payBot(t, false, spots...)
	rich, _ := s.EarnOrder([]Cand{{I: 3}, {I: 0}, {I: 1}, {I: 2}}, at(0))
	for i, sp := range spots {
		if rate, _ := s.EarnRate(&sp); (i == 0 || i == 3) != (rate == 0) {
			t.Fatalf("%s earns %v at the shipped price, want 0 for the thin spots alone", sp.Maker, rate)
		}
	}
	if want := []int{2, 1, 0, 3}; !slices.Equal(rich, want) {
		t.Errorf("rich = %v, want %v: the spots that pay nothing last, the worth before the deaths ordering them, not left out", rich, want)
	}
}

// TestClaimLowerWorthTakesTheTable holds that claimLower's worth is the pick's with the spot table's
// factor (tableScale), as claimOrder's is: of two lower spots of one worth the one the fleet died at is
// not taken.
func TestClaimLowerWorthTakesTheTable(t *testing.T) {
	for _, tt := range []struct {
		name  string
		table bool
		want  string
	}{{"no table: the nearer", false, "near"}, {"the nearer one deadly: the other", true, "far"}} {
		t.Run(tt.name, func(t *testing.T) {
			s := payBot(t, false, paySpot("near", 2000, 6, 5), paySpot("far", 3000, 6, 5))
			if tt.table {
				s.cfg.SpotTable = botclient.NewSpotTable(1)
				s.cfg.SpotTable.Feed(0, s.w.Self.Level, s.p.Role, 10, 10, at(0))
				s.cfg.SpotTable.Feed(1, s.w.Self.Level, s.p.Role, 10, 0, at(0))
			}
			if !s.claimLower(here(t, s), at(0)) {
				t.Fatal("no lower spot claimed")
			}
			if got := s.spotAt(s.Farm().Spot).Maker; got != tt.want {
				t.Errorf("claimed %s, want %s", got, tt.want)
			}
		})
	}
}
