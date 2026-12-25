package botclient

import (
	"math"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/item"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDropRatesCheck (#1549): a rate of 0 to DropRateMax passes, as the server
// takes any float and a rate of 0 drops nothing; a negative, NaN or huge one
// is refused with its kind named.
func TestDropRatesCheck(t *testing.T) {
	for _, tt := range []struct {
		name string
		r    DropRates
		ok   bool
	}{
		{"stock", DefaultDropRates(), true},
		{"the live server's", DropRates{Item: 100, Spoil: 1, Currency: 1000}, true},
		{"zero", DropRates{}, true},
		{"fraction", DropRates{Item: 0.5, Spoil: 1.5, Currency: 2}, true},
		{"the top", DropRates{DropRateMax, DropRateMax, DropRateMax}, true},
		{"item negative", DropRates{Item: -1, Spoil: 1, Currency: 1}, false},
		{"spoil NaN", DropRates{Item: 1, Spoil: math.NaN(), Currency: 1}, false},
		{"currency over", DropRates{Item: 1, Spoil: 1, Currency: DropRateMax * 2}, false},
		{"item infinite", DropRates{Item: math.Inf(1), Spoil: 1, Currency: 1}, false},
	} {
		if err := tt.r.Check(); (err == nil) != tt.ok {
			t.Errorf("%s: Check = %v, want ok %v", tt.name, err, tt.ok)
		}
	}
}

// TestSpotRegistryDropRates (#1549): the registry holds the stock 1s until set
// and then the rates set.
func TestSpotRegistryDropRates(t *testing.T) {
	r := NewSpotRegistry(nil, 1)
	if got := r.DropRates(); got != (DropRates{1, 1, 1}) {
		t.Fatalf("stock rates %+v, want 1 1 1", got)
	}
	r.SetDropRates(DropRates{Item: 100, Spoil: 1, Currency: 1000})
	if got := r.DropRates(); got != (DropRates{100, 1, 1000}) {
		t.Fatalf("rates %+v, want 100 1 1000", got)
	}
}

const (
	rateAdena int32 = 57
	rateOre   int32 = 1001
	rateGem   int32 = 1002
	rateRare  int32 = 1003
)

// rateNPCs is one template of each kind the roll tells apart: 70 % of a kill
// rolls 692 to 1383 adena; 50 % of a kill picks one of an ore (40 %, 1 to 3)
// or a gem (30 %, 2); a spoiled kill rolls a gem (20 %) and a rare (50 %, 2
// to 4) each on its own.
func rateNPCs() map[int32]datapack.NPC {
	return map[int32]datapack.NPC{1: {Drops: []datapack.DropCategory{
		{Kind: datapack.DropKindCurrency, Chance: 70, Drops: []datapack.Drop{{ItemID: rateAdena, Min: 692, Max: 1383, Chance: 100}}},
		{Kind: datapack.DropKindDrop, Chance: 50, Drops: []datapack.Drop{{ItemID: rateOre, Min: 1, Max: 3, Chance: 40}, {ItemID: rateGem, Min: 2, Max: 2, Chance: 30}}},
		{Kind: datapack.DropKindSpoil, Chance: 100, Drops: []datapack.Drop{{ItemID: rateGem, Min: 1, Max: 1, Chance: 20}, {ItemID: rateRare, Min: 2, Max: 4, Chance: 50}}},
	}}}
}

func rateTravel(npcs map[int32]datapack.NPC) *TravelMap {
	prices := map[int32]int32{rateOre: 200, rateGem: 1000, rateRare: 600}
	return &TravelMap{
		prices:      prices,
		killValues:  indexKillValues(npcs, prices),
		spoilValues: indexSpoilValues(npcs, prices),
		drops:       indexDrops(npcs),
		ratedVals:   new(ratedValues),
	}
}

// TestRatedValuesStock (#1549): at the stock rates the rated views are the
// unrated indexes themselves, bit for bit, so a rate of 1 changes nothing; a
// rate of 0.5 rolls once as the server does (ceil), and 1.5 twice.
func TestRatedValuesStock(t *testing.T) {
	m := rateTravel(rateNPCs())
	for _, r := range []DropRates{DefaultDropRates(), {Item: 0.5, Spoil: 0.25, Currency: 0.9}} {
		kill, spoil := m.RatedKillValues(r), m.RatedSpoilValues(r)
		if len(kill) != 1 || kill[1] != m.killValues[1] || spoil[1] != m.spoilValues[1] {
			t.Errorf("rates %+v: kill %v spoil %v, want %v %v", r, kill, spoil, m.killValues, m.spoilValues)
		}
	}
	base := m.killValues[1]
	if got := m.RatedKillValues(DropRates{Item: 1.5, Spoil: 1, Currency: 1})[1]; got <= base {
		t.Errorf("item rate 1.5 gives %v, want more than %v: it rolls twice", got, base)
	}
}

// TestRatedValues (#1549): the kill value is the currency part times its rolls
// plus the DROP part times its own, the spoil value times the spoil rolls.
func TestRatedValues(t *testing.T) {
	m := rateTravel(rateNPCs())
	const (
		currency = 0.7 * (692 + 1383) / 2        // adena a kill
		drop     = 0.5 * (0.4*2*100 + 0.3*2*500) // ore sold at 100, gem at 500
		spoil    = 0.2*1*500 + 0.5*3*300         // gem and rare, sold at half
	)
	if got := m.killValues[1]; math.Abs(got-(currency+drop)) > 1e-9 {
		t.Fatalf("kill value %v, want %v", got, currency+drop)
	}
	for _, tt := range []struct {
		name         string
		r            DropRates
		kill, spoilV float64
	}{
		{"live server", DropRates{Item: 100, Spoil: 1, Currency: 1000}, 1000*currency + 100*drop, spoil},
		{"item only", DropRates{Item: 100, Spoil: 1, Currency: 1}, currency + 100*drop, spoil},
		{"currency only", DropRates{Item: 1, Spoil: 1, Currency: 1000}, 1000*currency + drop, spoil},
		{"spoil only", DropRates{Item: 1, Spoil: 7, Currency: 1}, currency + drop, 7 * spoil},
		{"fractions round up", DropRates{Item: 1.5, Spoil: 2.2, Currency: 0.1}, currency + 2*drop, 3 * spoil},
		{"zero", DropRates{}, 0, 0},
	} {
		if got := m.RatedKillValues(tt.r)[1]; math.Abs(got-tt.kill) > 1e-6*max(tt.kill, 1) {
			t.Errorf("%s: kill value %v, want %v", tt.name, got, tt.kill)
		}
		if got := m.RatedSpoilValues(tt.r)[1]; math.Abs(got-tt.spoilV) > 1e-6*max(tt.spoilV, 1) {
			t.Errorf("%s: spoil value %v, want %v", tt.name, got, tt.spoilV)
		}
	}
	// A TravelMap not made by NewTravelMap still answers, and a change of rates
	// is read at once.
	bare := rateTravel(rateNPCs())
	bare.ratedVals = nil
	if got, want := bare.RatedKillValues(DropRates{100, 1, 1000})[1], 1000*currency+100*drop; math.Abs(got-want) > 1e-6*want {
		t.Errorf("no cache: %v, want %v", got, want)
	}
	m.RatedKillValues(DropRates{Item: 100, Spoil: 1, Currency: 1})
	if got, want := m.RatedKillValues(DropRates{Item: 2, Spoil: 1, Currency: 1})[1], currency+2*drop; math.Abs(got-want) > 1e-9 {
		t.Errorf("rates changed: kill value %v, want %v", got, want)
	}
}

// TestRatedEachSharedRoll (#1549): the expected units of an item at rates r
// the bot counts (ItemDrop.RatedEach, a kill of a category that always rolls
// and always drops) are exactly the units the server's roll hands out
// (item.RollKillReward, one pick a roll), for DROP and SPOIL.
func TestRatedEachSharedRoll(t *testing.T) {
	for _, kind := range []datapack.DropKind{datapack.DropKindDrop, datapack.DropKindSpoil} {
		for _, rate := range []float64{0.5, 1, 1.5, 2, 10, 100} {
			cats := []datapack.DropCategory{{Kind: kind, Chance: 100, Drops: []datapack.Drop{{ItemID: rateOre, Min: 3, Max: 3, Chance: 100}}}}
			rates := item.Rates{Item: rate, Spoil: rate + 1, Currency: 1}
			var pool item.SpoilPool
			pool.Mark(7)
			var units int32
			for _, d := range item.RollKillReward(cats, &pool, 1, false, rates, false) {
				units += d.Count
			}
			for _, s := range pool.Sweep() {
				units += s.Count
			}
			ds := indexDrops(map[int32]datapack.NPC{1: {Drops: cats}})[1]
			if len(ds) != 1 {
				t.Fatalf("%v: drops %v", kind, ds)
			}
			r := DropRates{Item: rate, Spoil: rate + 1, Currency: 1}
			if got := ds[0].RatedEach(r); got != float64(units) {
				t.Errorf("%v at rate %v: RatedEach %v, the server's roll %d units", kind, rate, got, units)
			}
		}
	}
}

// TestRatedValuesSharedRoll (#1549): the rated kill and spoil values of a
// template at the live server's rates match the mean worth of the server's
// rolls (item.RollKillReward over many kills) within 3 %, with and without the
// level penalty (the caller's dropShare cuts the chance, which stays under
// 100 %, as the server's multiplier does).
func TestRatedValuesSharedRoll(t *testing.T) {
	npcs := rateNPCs()
	m := rateTravel(npcs)
	r := DropRates{Item: 100, Spoil: 1, Currency: 1000}
	rates := item.Rates{Item: r.Item, Spoil: r.Spoil, Currency: r.Currency}
	price := func(id, n int32) float64 { return sellValue(id, m.prices) * float64(n) }
	for _, lm := range []float64{1, 0.5, 0.1} {
		// The adena and the DROP items (a kill, no spoil mark), then the SPOIL
		// items alone: a spoil roll is rare and wants more kills to average.
		const kills, spoiled = 3000, 30000
		var kill, spoil float64
		for range kills {
			for _, d := range item.RollKillReward(npcs[1].Drops, nil, lm, false, rates, false) {
				kill += price(d.ItemID, d.Count)
			}
		}
		for range spoiled {
			var pool item.SpoilPool
			pool.Mark(7)
			item.RollKillReward(npcs[1].Drops[2:], &pool, lm, false, rates, false)
			for _, s := range pool.Sweep() {
				spoil += price(s.ItemID, s.Count)
			}
		}
		kill, spoil = kill/kills, spoil/spoiled
		wantKill := m.RatedKillValues(r)[1] * lm
		wantSpoil := m.RatedSpoilValues(r)[1] * lm
		if math.Abs(kill-wantKill) > 0.03*wantKill || math.Abs(spoil-wantSpoil) > 0.1*wantSpoil {
			t.Errorf("level multiplier %v: the roll gives %.0f and %.0f a kill, the rated values say %.0f and %.0f", lm, kill, spoil, wantKill, wantSpoil)
		}
	}
}

// TestRatedScrollSources (#1549): the sources at the live server's rates count
// a drop source's chance 100 times, a spoil source's once, and a drop source
// passes the spoil one it trailed; rate 1 leaves the order and the chances
// of indexScrollSources as they are.
func TestRatedScrollSources(t *testing.T) {
	src := []ScrollSource{
		{NPC: 3, Level: 41, Chance: 0.5, Spoil: true},
		{NPC: 1, Level: 41, Chance: 0.2785},
		{NPC: 2, Level: 40, Chance: 0.01},
	}
	if stock := RatedScrollSources(src, DefaultDropRates()); !slices.Equal(stock, src) {
		t.Errorf("rate 1 gives %v, want %v", stock, src)
	}
	got := RatedScrollSources(src, DropRates{Item: 100, Spoil: 1, Currency: 1000})
	if len(got) != 3 || got[0].NPC != 1 || got[1].NPC != 2 || got[2].NPC != 3 {
		t.Fatalf("order %v, want sources 1, 2, 3", got)
	}
	for i, c := range []float64{27.85, 1, 0.5} {
		if math.Abs(got[i].Chance-c) > 1e-9 {
			t.Errorf("source %d chance %v, want %v", got[i].NPC, got[i].Chance, c)
		}
	}
	if src[0].Chance != 0.5 || src[1].Chance != 0.2785 {
		t.Errorf("the input changed: %v", src)
	}
}
