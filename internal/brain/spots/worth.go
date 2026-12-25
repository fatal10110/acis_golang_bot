package spots

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// spotWorth is what a kill at a spot is worth in adena, averaged over its
// monsters by their spawn totals and cut by the level penalty a kill by the
// cache's level takes (dropShare at the share level): drop by the DROP and
// CURRENCY categories (TravelMap.KillValues), spoil by the SPOIL ones on a
// spoiled kill (TravelMap.SpoilValues), by monster level, as spoilKill weighs a
// Spoil cast's chance by it. n is the spot's spawn total.
type spotWorth struct {
	n, drop float64
	spoil   []mobWorth
}

// mobWorth is a worth a kill of the monsters of one level.
type mobWorth struct {
	level int
	v     float64
}

// spotWorths caches the spots' worth a kill (spotWorth) by spot index for the
// drop share's level (view.ShareLevel): a spot is priced once a level, so a
// pick walks no drop table (huntValues, #980). Owned by the brain goroutine.
type spotWorths struct {
	level int
	rates botclient.DropRates
	spots map[int]spotWorth
}

// dropRates are the server's drop rates the bot's spot values take (#1549).
func (s *Spots) dropRates() botclient.DropRates { return view.DropRates(s.cfg) }

// shareLevel is the level whose drop share the bot's spot values take.
func (s *Spots) shareLevel() int {
	return view.ShareLevel(s.w, s.p, view.Slot(s.cfg))
}

// SpotWorth is spot i's worth a kill at the drop share's level, from the cache
// (spotWorths), which a change of that level or of the drop rates empties; zero for no spot i or no
// travel map.
func (s *Spots) SpotWorth(i int) (n, drop float64) {
	if !s.active() || s.travel() == nil || s.Spot(i) == nil {
		return 0, 0
	}
	w := s.spotWorthAt(i, s.shareLevel(), s.dropRates())
	return w.n, w.drop
}

// spotWorthAt is the worth at drop share level and drop rates, which a pick
// judges once (huntValuesBy). The cache holds the server's rates (dropRates);
// other rates (the orders' unit, HuntValueStock) are made without it.
func (s *Spots) spotWorthAt(i, level int, rates botclient.DropRates) spotWorth {
	if rates != s.dropRates() {
		return s.spotWorthOf(i, level, rates)
	}
	c := &s.worth
	if c.spots == nil || c.level != level || c.rates != rates {
		*c = spotWorths{level: level, rates: rates, spots: make(map[int]spotWorth)}
	}
	if w, ok := c.spots[i]; ok {
		return w
	}
	w := s.spotWorthOf(i, level, rates)
	c.spots[i] = w
	return w
}

// spotWorthOf is spot i's worth at drop share level and rates.
func (s *Spots) spotWorthOf(i, level int, rates botclient.DropRates) spotWorth {
	m, sp := s.travel(), s.spotAt(i)
	kills, spoils := m.RatedKillValues(rates), m.RatedSpoilValues(rates)
	var w spotWorth
	for _, mob := range sp.Monsters {
		w.n += float64(mob.Count)
	}
	for _, mob := range sp.Monsters {
		if w.n == 0 {
			break
		}
		share := float64(mob.Count) / w.n * dropShare(level, mob.Level)
		w.drop += share * kills[mob.NPCID]
		x := share * spoils[mob.NPCID]
		if x <= 0 {
			continue
		}
		if j := slices.IndexFunc(w.spoil, func(e mobWorth) bool { return e.level == mob.Level }); j >= 0 {
			w.spoil[j].v += x
		} else {
			w.spoil = append(w.spoil, mobWorth{level: mob.Level, v: x})
		}
	}
	return w
}
