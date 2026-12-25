package market

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// earnHourAt is the EarnHour a level 6 bot farming a spot of giant toads
// reports at drop rates rates, and the spots' own earn rate there: every toad
// gives 20 adena and half of them one ore.
func earnHourAt(t *testing.T, rates botclient.DropRates) (hour, rated float64) {
	t.Helper()
	const (
		toad int32 = 20000
		ore  int32 = 1864
	)
	dp := datapackOf()
	dp.NPCs[toad] = datapack.NPC{Drops: []datapack.DropCategory{
		{Kind: datapack.DropKindDrop, Chance: 50, Drops: []datapack.Drop{{ItemID: ore, Min: 1, Max: 1, Chance: 100}}},
		{Kind: datapack.DropKindCurrency, Chance: 100, Drops: []datapack.Drop{{ItemID: adenaID, Min: 20, Max: 20, Chance: 100}}},
	}}
	dp.Prices[ore] = 150
	r := newRigDP(t, dp, nil, adena(1000))
	r.w.Self.Level = 6
	self := &r.w.Self
	self.PAtk, self.PDef, self.Evasion, self.Accuracy, self.PAtkSpd, self.HP, self.MaxHP = 6, 79, 38, 38, 416, 221, 221
	combat := datapack.Combat{HP: 80, PAtk: 10.92, PDef: 48, AtkSpd: 247.42, Crit: 8, STR: 40, CON: 43, DEX: 30}
	spot := datapack.Spot{
		Maker: "toads", Center: datapack.Point{X: 1000}, MinLevel: 5, MaxLevel: 5, MaximumNPCs: 6, RunSpeed: 99, Area: 3.15e6,
		Mobs: []datapack.Mob{{NPCID: toad, Level: 5, Count: 5, Combat: combat}},
	}
	spot.Monsters = spot.Mobs
	r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spot}, 1)
	r.cfg.Spots.SetDropRates(rates)
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, r.metrics, nil, walk.Hooks{})
	s := spots.New(spots.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Walker: wk,
		Build: func() facts.Build { return facts.Build{} },
		Hooks: spots.Hooks{Profile: func() charmodel.Profile {
			return charmodel.Profile{MaxHP: 221, PAtk: 6, PAtkSpd: 416, Accuracy: 38, Evasion: 38, PDef: 79}
		}},
	})
	r.m.d.Spots, r.m.d.Walker = s, wk
	s.TakeHunt(0, Point{X: 1000}, 1)
	rated, ok := s.EarnRate(s.Spot(0))
	if !ok {
		t.Fatal("the bot cannot judge the toads' kill time")
	}
	var st botclient.Status
	r.m.DemandStatus(&st, at(0))
	return st.EarnHour, rated
}

// TestDemandEarnHourUnit (#1549): the EarnHour a bot reports to the organizer is
// in the unit of the hunt orders it is weighed against (Ledger.Orders, rate 1),
// so a server at rates 100, 1 and 1000 leaves it as at stock rates: without it
// no bot could join a demand party at the live rates, its earnings 1000 times a
// posted want's worth. The spots' own earn rate (which ranks spots) is rated.
func TestDemandEarnHourUnit(t *testing.T) {
	stock, stockRated := earnHourAt(t, botclient.DefaultDropRates())
	live, liveRated := earnHourAt(t, botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000})
	if stock <= 0 {
		t.Fatalf("fixture: stock EarnHour %v", stock)
	}
	if live != stock {
		t.Errorf("EarnHour %v at the live rates, %v at the stock ones: want the same", live, stock)
	}
	if liveRated < 100*stockRated {
		t.Errorf("fixture: the spots' earn rate %v at the live rates, %v at stock: want it rated", liveRated, stockRated)
	}
}
