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
			s := unpriced(r.spots())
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
				s := unpriced(r.spots())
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
// is the highest attacker's: a bot leading a bot party with a level 40 member
// takes a tenth of level 5 monsters' worth in its spot worth, hunt value and
// earn rate alike, against the same bot solo (shareLevel, view.ShareLevel), the
// kill time staying its own.
func TestDropRatesHighestAttacker(t *testing.T) {
	type values struct{ worth, hunt, earn, kill float64 }
	measure := func(mate int32) (values, int) {
		r := currencyRig(t)
		r.cfg.Spots.SetDropRates(botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000})
		r.hooks.ProjectHunt = func() map[int32]bool { return map[int32]bool{valueOre: true} }
		r.p.Spots.ProjectHuntWeight = 2
		if mate > 0 {
			r.cfg.AttachLink()
			r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Mate"})
			r.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Loot: 1, Members: []botclient.PartyMember{{ObjectID: mateID, Name: "Mate", Level: mate, HP: 100, MaxHP: 100}}}, t0)
		}
		s := r.spots()
		kill, ok := s.killTime(s.spotAt(0))
		if !ok {
			t.Fatal("no kill time")
		}
		var v values
		v.kill = kill
		_, v.worth = s.SpotWorth(0)
		v.hunt = s.HuntValues(toadCands(), at(0))[0]
		v.earn, _ = s.EarnRate(s.spotAt(0))
		return v, s.shareLevel()
	}
	solo, soloLevel := measure(0)
	party, partyLevel := measure(40)
	if soloLevel != int(squire6.level) || partyLevel != 40 {
		t.Fatalf("share level solo %d, leading %d: want %d and 40", soloLevel, partyLevel, squire6.level)
	}
	if dropShare(40, 5) != 0.1 || dropShare(soloLevel, 5) != 1 {
		t.Fatalf("fixture: shares %v and %v, want 0.1 and 1", dropShare(40, 5), dropShare(soloLevel, 5))
	}
	for name, ratio := range map[string]float64{
		"spot worth": party.worth / solo.worth, "hunt value": party.hunt / solo.hunt, "earn rate": party.earn / solo.earn,
	} {
		if math.Abs(ratio-0.1) > 1e-9 {
			t.Errorf("%s leading with a level 40 member is %v of its solo value, want a tenth (solo %+v, leading %+v)", name, ratio, solo, party)
		}
	}
	if party.kill != solo.kill {
		t.Errorf("kill time %v leading, %v solo: want the bot's own", party.kill, solo.kill)
	}
}

// TestDropRatesStockUnit (#1549): EarnRateStock and HuntValueStock price at the
// stock rates whatever the registry holds (the unit of the hunt orders), and
// leave the live rates' cached worths alone.
func TestDropRatesStockUnit(t *testing.T) {
	stock := func() (float64, float64) {
		r := currencyRig(t)
		r.hooks.ProjectHunt = func() map[int32]bool { return map[int32]bool{valueOre: true} }
		r.p.Spots.ProjectHuntWeight = 2
		s := unpriced(r.spots())
		earn, _ := s.EarnRate(s.spotAt(0))
		return earn, s.HuntValue(0, s.HuntWants(at(0)))
	}
	wantEarn, wantHunt := stock()
	r := currencyRig(t)
	r.hooks.ProjectHunt = func() map[int32]bool { return map[int32]bool{valueOre: true} }
	r.p.Spots.ProjectHuntWeight = 2
	live := botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}
	r.cfg.Spots.SetDropRates(live)
	s := unpriced(r.spots())
	rated, _ := s.EarnRate(s.spotAt(0))
	s.SpotWorth(0)
	earn, _ := s.EarnRateStock(s.spotAt(0))
	hunt := s.HuntValueStock(0, s.HuntWants(at(0)))
	// The stock numbers are made apart: the cache of the live rates stays.
	if s.worth.rates != live || len(s.worth.spots) == 0 {
		t.Errorf("the worth cache holds rates %+v and %d spots after the stock calls, want the live rates' kept", s.worth.rates, len(s.worth.spots))
	}
	if wantEarn <= 0 || wantHunt <= 0 || rated <= wantEarn {
		t.Fatalf("fixture: stock earn %v, hunt %v, rated earn %v", wantEarn, wantHunt, rated)
	}
	if earn != wantEarn || hunt != wantHunt {
		t.Errorf("at the live rates the stock earn rate is %v and hunt value %v, want %v and %v", earn, hunt, wantEarn, wantHunt)
	}
	if again, _ := s.EarnRate(s.spotAt(0)); again != rated {
		t.Errorf("earn rate %v after the stock call, was %v", again, rated)
	}
	if _, drop := s.SpotWorth(0); drop != 20000+3750 {
		t.Errorf("worth %v after a stock hunt value, want the rated 23750", drop)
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
		s := unpriced(r.spots())
		return s.HuntValue(0, s.HuntWants(at(0)))
	}
	stock, live := value(botclient.DefaultDropRates()), value(botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000})
	if stock <= 0 || math.Abs(live/stock-100) > 1e-9*100 {
		t.Errorf("the ore spot's hunt value is %v at the live rates, %v at the stock ones: want 100 times", live, stock)
	}
}
