package botclient

import "slices"

// spotWorth is what a kill at a spot is worth in adena, averaged over its
// monsters by their spawn totals and cut by the level penalty a kill by the
// cache's level takes (dropShare at shareLevel): drop by the DROP and CURRENCY categories
// (TravelMap.killValues), spoil by the SPOIL ones on a spoiled kill
// (TravelMap.spoilValues), by monster level, as spoilKill weighs a Spoil
// cast's chance by it. n is the spot's spawn total.
type spotWorth struct {
	n, drop float64
	spoil   []mobWorth
}

// mobWorth is a worth a kill of the monsters of one level.
type mobWorth struct {
	level int
	v     float64
}

// spotWorths caches the spots' worth a kill (spotWorth) by spot index for
// the drop share's level (shareLevel): a spot is priced once a level, so a
// pick walks no drop table (huntValues, #980). Owned by the brain goroutine.
type spotWorths struct {
	level int
	spots map[int]spotWorth
}

// spotWorth is spot i's worth a kill at the drop share's level
// (shareLevel), from the cache (spotWorths), which a change of that level
// empties.
func (b *Brain) spotWorth(i int) spotWorth {
	return b.spotWorthAt(i, b.shareLevel())
}

// spotWorthAt is spotWorth at drop share level, which a pick judges once
// (huntValuesBy).
func (b *Brain) spotWorthAt(i, level int) spotWorth {
	c := &b.spot.worth
	if c.spots == nil || c.level != level {
		*c = spotWorths{level: level, spots: make(map[int]spotWorth)}
	}
	if w, ok := c.spots[i]; ok {
		return w
	}
	m, s := b.cfg.Travel, &b.cfg.Spots.spots[i]
	var w spotWorth
	for _, mob := range s.Monsters {
		w.n += float64(mob.Count)
	}
	for _, mob := range s.Monsters {
		if w.n == 0 {
			break
		}
		share := float64(mob.Count) / w.n * dropShare(level, mob.Level)
		w.drop += share * m.killValues[mob.NPCID]
		x := share * m.spoilValues[mob.NPCID]
		if x <= 0 {
			continue
		}
		if j := slices.IndexFunc(w.spoil, func(e mobWorth) bool { return e.level == mob.Level }); j >= 0 {
			w.spoil[j].v += x
		} else {
			w.spoil = append(w.spoil, mobWorth{level: mob.Level, v: x})
		}
	}
	c.spots[i] = w
	return w
}
