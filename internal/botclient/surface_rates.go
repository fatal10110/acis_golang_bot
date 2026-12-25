package botclient

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"sync"
)

// DropRateMax is the highest rate the -drop-rate-* flags take: a server's rate
// is a small whole number, and a million times a drop is past any real one.
const DropRateMax = 1e6

// DropRates are the game server's drop rates (server.properties
// RateDropItems, RateDropSpoil and RateDropCurrency; shared item.Rates): a
// category rolls once per unit of its kind's rate, a fractional rate counting
// one more roll (item.DropCategory rollOrdered). The new brain reads them as
// the -drop-rate-items, -drop-rate-spoil and -drop-rate-currency settings
// (#1549), through the spot registry; the stock rates are 1, and the present
// brain reads none of them: its numbers stay the rate 1 ones (indexDrops,
// indexKillValues).
type DropRates struct {
	Item, Spoil, Currency float64
}

// DefaultDropRates is the server's stock rates, 1 for each kind.
func DefaultDropRates() DropRates { return DropRates{Item: 1, Spoil: 1, Currency: 1} }

// Check refuses a rate below 0 or over DropRateMax, NaN included; the server
// takes any float and a rate of 0 drops nothing.
func (r DropRates) Check() error {
	for _, c := range []struct {
		flag string
		v    float64
	}{{"item", r.Item}, {"spoil", r.Spoil}, {"currency", r.Currency}} {
		if !(c.v >= 0 && c.v <= DropRateMax) {
			return fmt.Errorf("drop rate %s %s: want 0 to %g", c.flag, strconv.FormatFloat(c.v, 'g', -1, 64), DropRateMax)
		}
	}
	return nil
}

// rolls is how many times the server rolls a category of a kind at rate: one a
// whole unit of it and one more for a remainder (rate 1.5 rolls twice), none
// at 0. The expected units of an item are this times what a roll gives.
func rolls(rate float64) float64 { return math.Ceil(rate) }

// ItemRolls is the number of rolls of a DROP category.
func (r DropRates) ItemRolls() float64 { return rolls(r.Item) }

// SpoilRolls is the number of rolls of a SPOIL category.
func (r DropRates) SpoilRolls() float64 { return rolls(r.Spoil) }

// CurrencyRolls is the number of rolls of a CURRENCY category.
func (r DropRates) CurrencyRolls() float64 { return rolls(r.Currency) }

// RatedEach is the item's expected count a kill at rates r: each is its count
// at rate 1 (indexDrops) times the rolls of its kind. The level penalty
// (dropShare) is the caller's, as for each.
func (d ItemDrop) RatedEach(r DropRates) float64 {
	if d.spoil {
		return d.each * r.SpoilRolls()
	}
	return d.each * r.ItemRolls()
}

// ratedValues keeps the TravelMap's kill and spoil values of one set of rates
// (RatedKillValues, RatedSpoilValues), made once and read by every bot: the
// bots share one TravelMap and one set of rates. mu owns the fields; a map
// once made is never changed.
type ratedValues struct {
	mu    sync.Mutex
	rates DropRates
	made  bool
	kill  map[int32]float64
	spoil map[int32]float64
}

// RatedKillValues is KillValues at rates r: each template's CURRENCY adena
// times the currency rolls and its DROP items' worth times the item rolls.
// The map is KillValues itself where both are 1, so the stock rates keep its
// numbers bit for bit; else it is shared and read only.
func (t *TravelMap) RatedKillValues(r DropRates) map[int32]float64 {
	if r.ItemRolls() == 1 && r.CurrencyRolls() == 1 {
		return t.killValues
	}
	kill, _ := t.rated(r)
	return kill
}

// RatedSpoilValues is SpoilValues at rates r: each template's SPOIL items'
// worth times the spoil rolls. The map is SpoilValues itself at spoil rolls
// 1, else shared and read only.
func (t *TravelMap) RatedSpoilValues(r DropRates) map[int32]float64 {
	if r.SpoilRolls() == 1 {
		return t.spoilValues
	}
	_, spoil := t.rated(r)
	return spoil
}

// rated returns the kill and spoil values at r, making them when r is not the
// rates of the last call.
func (t *TravelMap) rated(r DropRates) (kill, spoil map[int32]float64) {
	c := t.ratedVals
	if c == nil {
		// A map not made by NewTravelMap keeps nothing.
		c = new(ratedValues)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.made && c.rates == r {
		return c.kill, c.spoil
	}
	ki, kc, ks := r.ItemRolls(), r.CurrencyRolls(), r.SpoilRolls()
	c.kill = make(map[int32]float64, len(t.killValues))
	for npc, v := range t.killValues {
		var drop float64
		for _, d := range t.drops[npc] {
			if !d.spoil {
				drop += d.each * sellValue(d.item, t.prices)
			}
		}
		// The kill value is the sum of both kinds, summed in another order than
		// drop: what the sum leaves over is the currency, never below 0.
		cur := max(v-drop, 0)
		c.kill[npc] = max(0, v+(ki-1)*drop+(kc-1)*cur)
	}
	c.spoil = make(map[int32]float64, len(t.spoilValues))
	for npc, v := range t.spoilValues {
		c.spoil[npc] = v * ks
	}
	c.rates, c.made = r, true
	return c.kill, c.spoil
}

// Rated is the source at rates r: its Chance (the percent a roll lands, at rate
// 1) is the expected scrolls a kill in percent, times the rolls of its kind, so
// it passes 100 where a kill drops one more than once; the kills a find takes
// are 100 over it. The level penalty and the share of the spot's spawns are the
// caller's (docs/crafter-market.md section 3).
func (s ScrollSource) Rated(r DropRates) ScrollSource {
	if s.Spoil {
		s.Chance *= r.SpoilRolls()
	} else {
		s.Chance *= r.ItemRolls()
	}
	return s
}

// RatedScrollSources are the sources at rates r (ScrollSource.Rated), the
// likeliest first, the lower level on a tie, as indexScrollSources orders
// them: a drop source passes a spoil source of the same chance where the item
// rate is the higher. The slice is a new one; the stock rates give a copy of
// src.
func RatedScrollSources(src []ScrollSource, r DropRates) []ScrollSource {
	out := make([]ScrollSource, len(src))
	for i, s := range src {
		out[i] = s.Rated(r)
	}
	spoil := func(s ScrollSource) int {
		if s.Spoil {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(out, func(x, y ScrollSource) int {
		return cmp.Or(cmp.Compare(y.Chance, x.Chance), cmp.Compare(x.Level, y.Level), cmp.Compare(x.NPC, y.NPC), cmp.Compare(spoil(x), spoil(y)))
	})
	return out
}

// RatedSupply is the supply ceiling S of template id at rates r
// (docs/valuables/score.md "Supply ceiling"): the DROP items an hour times the
// item rolls plus the weighted SPOIL items an hour times the spoil rolls, as
// RatedEach rolls them. HERB and CURRENCY categories count nothing at any rate.
// It is S itself where both rolls are 1, so the stock rates keep its numbers
// bit for bit. The supply is made once and never changed, so it is read by
// every bot without a lock.
func (m *TravelMap) RatedSupply(r DropRates, id int32) float64 {
	sup := m.supply[id]
	ki, ks := r.ItemRolls(), r.SpoilRolls()
	if ki == 1 && ks == 1 {
		return sup.perHour
	}
	// The drop part is what the sum leaves over once the spoil part is out,
	// never below 0 (the sum was made in one order, the parts in another).
	drop := max(sup.perHour-sup.spoilPerHour, 0)
	return ki*drop + ks*sup.spoilPerHour
}

// RatedValueScore is ValueScore at rates r: the rarity R follows the supply the
// rolls make (RatedSupply), so an item the item rate floods is less rare by
// the factor. The stock rates give ValueScore's score bit for bit.
func (m *TravelMap) RatedValueScore(r DropRates, p ValuablePolicy, id int32, enchant int) valueScore {
	return m.valueScoreAt(p, id, enchant, m.RatedSupply(r, id))
}
