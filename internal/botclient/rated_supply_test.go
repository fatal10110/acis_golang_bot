package botclient

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// ratedSupplyMap is a travel map whose scoreLoot is dropped by scoreMob (S 6,
// DROP) and spoiled from scoreSpoiler (S 6 times the spoil weight 0.2, 1.2),
// and given by scoreHerb and scoreCoin as HERB and CURRENCY, which count
// nothing.
func ratedSupplyMap() *TravelMap {
	one := func(npc int32) *datapack.Maker {
		return scoreMaker("m", "default_maker", nil, scoreSpawn(npc, 1, time.Minute))
	}
	dp := scoreDatapack(one(scoreMob), one(scoreSpoiler), one(scoreHerb), one(scoreCoin))
	return NewTravelMap(dp, DefaultSupplyConfig())
}

// TestRatedSupply: S at the rates is the DROP items an hour times the item
// rolls plus the weighted SPOIL items an hour times the spoil rolls; the stock
// rates are S itself, bit for bit; the currency rate changes nothing.
func TestRatedSupply(t *testing.T) {
	m := ratedSupplyMap()
	const drop, spoil = 6.0, 1.2
	if got := m.supply[scoreLoot]; math.Abs(got.perHour-(drop+spoil)) > 1e-9 || math.Abs(got.spoilPerHour-spoil) > 1e-9 {
		t.Fatalf("supply %+v, want S %v and spoil %v", got, drop+spoil, spoil)
	}
	for _, tt := range []struct {
		name string
		r    DropRates
		want float64
	}{
		{"stock", DefaultDropRates(), drop + spoil},
		{"the live server's", DropRates{Item: 100, Spoil: 1, Currency: 1000}, 100*drop + spoil},
		{"currency alone", DropRates{Item: 1, Spoil: 1, Currency: 1000}, drop + spoil},
		{"spoil alone", DropRates{Item: 1, Spoil: 5, Currency: 1}, drop + 5*spoil},
		{"fractions roll up", DropRates{Item: 1.5, Spoil: 0.5, Currency: 1}, 2*drop + spoil},
		{"zero", DropRates{}, 0},
	} {
		if got := m.RatedSupply(tt.r, scoreLoot); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: S %v, want %v", tt.name, got, tt.want)
		}
	}
	if got, want := m.RatedSupply(DropRates{Item: 0.5, Spoil: 1, Currency: 3}, scoreLoot), m.supply[scoreLoot].perHour; got != want {
		t.Errorf("rolls of 1: S %v, want %v bit for bit", got, want)
	}
	if got := m.RatedSupply(DropRates{Item: 100, Spoil: 1, Currency: 1}, 99999); got != 0 {
		t.Errorf("an unknown item has S %v, want 0", got)
	}
}

// TestRatedValueScore: an item the item rate floods is less rare by the
// factor (R is log10(CommonSupply / S)); the stock rates give ValueScore's
// score, and ValueScore itself does not follow the rates.
func TestRatedValueScore(t *testing.T) {
	m := ratedSupplyMap()
	p := DefaultValuablePolicy()
	p.CommonSupply, p.RMax = 1e5, 10
	stock := m.ValueScore(p, scoreLoot, 0)
	if got := m.RatedValueScore(DefaultDropRates(), p, scoreLoot, 0); got != stock {
		t.Errorf("stock rates score %+v, want ValueScore's %+v", got, stock)
	}
	if want := math.Log10(p.CommonSupply / 7.2); math.Abs(stock.r-want) > 1e-9 {
		t.Fatalf("stock R %v, want %v", stock.r, want)
	}
	live := m.RatedValueScore(DropRates{Item: 100, Spoil: 1, Currency: 1000}, p, scoreLoot, 0)
	if want := math.Log10(p.CommonSupply / (100*6 + 1.2)); math.Abs(live.r-want) > 1e-9 || math.Abs(live.s-601.2) > 1e-9 {
		t.Errorf("live rates R %v S %v, want R %v S 601.2", live.r, live.s, want)
	}
	if live.r >= stock.r || live.v >= stock.v {
		t.Errorf("an item rolled 100 times is no rarer: live %+v, stock %+v", live, stock)
	}
	if after := m.ValueScore(p, scoreLoot, 0); after != stock {
		t.Errorf("ValueScore moved with the rates: %+v, want %+v", after, stock)
	}
	if got := m.RatedValueScore(DropRates{Item: 100, Spoil: 1, Currency: 1}, p, 99999, 0); got != (valueScore{}) {
		t.Errorf("an unpriced template scores %+v, want nothing", got)
	}
}
