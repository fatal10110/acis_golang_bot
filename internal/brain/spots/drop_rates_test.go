package spots

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// currencyRig is the value fixture with a CURRENCY category on the ore toads:
// every kill gives 20 adena, and half of them one ore (37.5 a kill sold), so a
// kill is worth 57.5 at rate 1.
func currencyRig(t *testing.T) *rig {
	t.Helper()
	ore := dropsOf(datapack.DropKindDrop, 50, valueOre, 100, 1, 1)
	ore.Drops = append(ore.Drops, datapack.DropCategory{Kind: datapack.DropKindCurrency, Chance: 100, Drops: []datapack.Drop{{ItemID: adenaID, Min: 20, Max: 20, Chance: 100}}})
	dp := &datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			valueOreMob:   ore,
			valueGemMob:   dropsOf(datapack.DropKindDrop, 50, valueGem, 100, 1, 1),
			valueSpoilMob: dropsOf(datapack.DropKindSpoil, 100, valueGem, 100, 3, 3),
		},
		Prices: map[int32]int32{valueOre: 150, valueGem: 4000},
	}
	return newRig(t, squire6, 0, dp, valueSpots()...)
}

// TestDropRatesSpotValue (#1549): the new brain prices a spot by the server's
// drop rates: a kill's adena by the currency rate rounded up, its DROP items
// by the item rate and a spoiled kill's items by the spoil rate, in the spot
// worth, the earn rate and the hunt value alike, the level penalty (the bot at
// level 40 takes a tenth of level 5 toads' share) cutting every one of them.
func TestDropRatesSpotValue(t *testing.T) {
	for _, tt := range []struct {
		name    string
		rates   botclient.DropRates
		spoiler bool
		// drop and spoil are a kill's worth at spot 0 (ore, adena too), 1
		// (spoiled gems), 2 (gems) before the level penalty.
		drop  [3]float64
		spoil [3]float64
	}{
		{"stock", botclient.DefaultDropRates(), false, [3]float64{57.5, 0, 1000}, [3]float64{}},
		{"the live server's", botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}, false, [3]float64{20000 + 3750, 0, 100000}, [3]float64{}},
		{"currency only", botclient.DropRates{Item: 1, Spoil: 1, Currency: 1000}, false, [3]float64{20000 + 37.5, 0, 1000}, [3]float64{}},
		{"fractions round up", botclient.DropRates{Item: 1.5, Spoil: 1, Currency: 2.1}, false, [3]float64{60 + 75, 0, 2000}, [3]float64{}},
		{"a spoiler, spoil rate 5", botclient.DropRates{Item: 100, Spoil: 5, Currency: 1000}, true, [3]float64{20000 + 3750, 0, 100000}, [3]float64{1: 30000}},
		{"a spoiler at the live rates", botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}, true, [3]float64{20000 + 3750, 0, 100000}, [3]float64{1: 6000}},
		{"zero rates", botclient.DropRates{}, true, [3]float64{}, [3]float64{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := currencyRig(t)
			r.w.Self.Level = 40
			if tt.spoiler {
				spoilerRig(r)
			}
			r.cfg.Spots.SetDropRates(tt.rates)
			s := r.spots()
			cast, _ := s.spoilsKills()
			cands := toadCands()
			value := s.HuntValues(cands, at(0))
			for i := range cands {
				kill, ok := s.killTime(s.spotAt(i))
				if !ok {
					t.Fatalf("spot %d: no kill time", i)
				}
				share := dropShare(40, 5)
				exp := (tt.drop[i] + tt.spoil[i]*spoilKill(cast, 40, 5, kill)) * share * 3600 / kill
				if math.Abs(value[i]-exp) > 1e-9*max(exp, 1) {
					t.Errorf("spot %d hunt value %v, want %v", i, value[i], exp)
				}
				earn, _ := s.EarnRate(s.spotAt(i))
				if want := tt.drop[i] * share * 3600 / kill; math.Abs(earn-want) > 1e-9*max(want, 1) {
					t.Errorf("spot %d earn rate %v, want %v", i, earn, want)
				}
				if _, drop := s.SpotWorth(i); math.Abs(drop-tt.drop[i]*share) > 1e-9*max(drop, 1) {
					t.Errorf("spot %d worth %v, want %v", i, drop, tt.drop[i]*share)
				}
			}
		})
	}
}

// TestDropRatesWanted (#1549): a wanted item counts by its kind's rolls too,
// in the part above its sell price (ItemDrop.RatedEach), so a wanted gem's
// spot is worth the item rate times its stock worth, a spoiled one the spoil
// rate times, with the sell price in the spot's drop worth counted once.
func TestDropRatesWanted(t *testing.T) {
	for _, tt := range []struct {
		name  string
		rates botclient.DropRates
		scale [3]float64 // spot 0 (ore), 1 (spoiled gems), 2 (gems)
	}{
		{"item 100", botclient.DropRates{Item: 100, Spoil: 1, Currency: 1}, [3]float64{100, 1, 100}},
		{"spoil 4", botclient.DropRates{Item: 1, Spoil: 4, Currency: 1}, [3]float64{1, 4, 1}},
		{"the live server's", botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}, [3]float64{100, 1, 100}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			value := func(rates botclient.DropRates) map[int]float64 {
				r := valueRig(t)
				spoilerRig(r)
				r.p.Spots.ProjectHuntWeight = 2
				r.hooks.ProjectHunt = func() map[int32]bool { return map[int32]bool{valueGem: true, valueOre: true} }
				r.cfg.Spots.SetDropRates(rates)
				s := r.spots()
				return s.HuntValues(toadCands(), at(0))
			}
			stock, got := value(botclient.DefaultDropRates()), value(tt.rates)
			for i, k := range tt.scale {
				if stock[i] <= 0 {
					t.Fatalf("spot %d is worth %v at the stock rates", i, stock[i])
				}
				if g := got[i] / stock[i]; math.Abs(g-k) > 1e-9*k {
					t.Errorf("spot %d is worth %v times its stock worth, want %v", i, g, k)
				}
			}
		})
	}
}

// TestDropRatesLive (#1549): a change of the registry's rates is read by the
// next pick, the cached spot worths (spotWorths) included: the cache is keyed
// by the rates as it is by the level.
func TestDropRatesLive(t *testing.T) {
	r := valueRig(t)
	s := r.spots()
	if _, drop := s.SpotWorth(2); drop != 1000 {
		t.Fatalf("gem spot drop worth %v, want 1000", drop)
	}
	r.cfg.Spots.SetDropRates(botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000})
	if _, drop := s.SpotWorth(2); drop != 100000 {
		t.Errorf("after the rates 100 the gem spot is worth %v, want 100000 (a stale cache?)", drop)
	}
	r.cfg.Spots.SetDropRates(botclient.DefaultDropRates())
	if _, drop := s.SpotWorth(2); drop != 1000 {
		t.Errorf("back at the stock rates the gem spot is worth %v, want 1000", drop)
	}
	r.cfg.Spots = nil
	if _, drop := s.SpotWorth(2); drop != 0 {
		t.Errorf("without a registry a spot is worth %v, want none", drop)
	}
}

// TestDropRatesHighestAttacker (#1549): the level penalty at the rated numbers
// is the highest attacker's: a pick that judges a spot at a party's top
// member's level (huntValuesBy at view.ShareLevel) cuts the rated worth, the
// hunt value and the earn rate by the same tenth a level 40 killer takes, and
// the kill time stays the bot's own.
func TestDropRatesHighestAttacker(t *testing.T) {
	r := currencyRig(t)
	r.cfg.Spots.SetDropRates(botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000})
	s := r.spots()
	kill := s.killTime
	want := map[int32]float64{valueOre: 5000}
	low, top := s.huntValueBy(0, want, kill, 6), s.huntValueBy(0, want, kill, 40)
	if low <= 0 || math.Abs(top/low-dropShare(40, 5)) > 1e-9 || dropShare(40, 5) != 0.1 {
		t.Errorf("hunt value %v at the bot's level, %v at its party's top level 40: want a tenth", low, top)
	}
	if w6, w40 := s.spotWorthAt(0, 6), s.spotWorthAt(0, 40); math.Abs(w40.drop/w6.drop-0.1) > 1e-9 {
		t.Errorf("worth %v at level 6, %v at level 40: want a tenth", w6.drop, w40.drop)
	}
}

// TestDropRatesDemand (#1549): a demand want (the ledger's hunt worth of an item
// a buyer posted, DH4) counts by the item rate in a spot's hunt value as a
// wanted item does: a hundredth of the kills a drop takes at rate 100, so the
// ore spot is worth 100 times its stock hunt value.
func TestDropRatesDemand(t *testing.T) {
	value := func(rates botclient.DropRates) float64 {
		r := valueRig(t)
		reg := botclient.NewStoreRegistry(nil, r.cfg.Travel, 1, 0)
		var piece botclient.WantPiece
		piece.SetItem(valueOre)
		piece.SetUnits(1)
		piece.SetPrice(7000)
		reg.SetWants(70, []botclient.WantPiece{piece})
		runLedgerOnce(t, reg)
		r.cfg.Market = reg
		r.hooks.DemandWants = func(time.Time) map[int32]int64 { return map[int32]int64{valueOre: 1} }
		demand := view.DemandSettings(r.cfg)
		demand.Weight = 2
		r.cfg.Spots.SetDemand(demand)
		r.cfg.Spots.SetDropRates(rates)
		s := r.spots()
		return s.HuntValue(0, s.HuntWants(at(0)))
	}
	stock, live := value(botclient.DefaultDropRates()), value(botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000})
	if stock <= 0 || math.Abs(live/stock-100) > 1e-9*100 {
		t.Errorf("the ore spot's hunt value is %v at the live rates, %v at the stock ones: want 100 times", live, stock)
	}
}
