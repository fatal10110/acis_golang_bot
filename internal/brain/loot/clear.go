package loot

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// walkClear reports whether the walk from from to ground item at passes no
// aggressive monster whose fight the bot would not take: a live, attackable
// monster whose template has an aggro range, and whose level is over the bot's
// plus what its spots allow (SpotPolicy.AggroAboveOf, the bound a far walk to a
// spot keeps, spots' routeSafe), with the straight line within that range of it.
// The walker's own route bends round the geodata, so the line is the check of
// what the walk comes near, not the walk. Without a travel map, or a level of the
// template, nothing is known and the walk is clear.
func (l *Loot) walkClear(from, to botclient.Point, now time.Time) bool {
	t := l.cfg.Travel
	if t == nil {
		return true
	}
	level := int(l.w.Self.Level)
	bound := level + l.p.Spots.AggroAboveOf(level)
	for _, o := range l.w.Objects {
		if o.Kind != botclient.KindNPC || o.Dead || o.Summon || !o.Attackable {
			continue
		}
		r := t.AggroOf(o.NPCID)
		if r <= 0 || t.LevelOf(o.NPCID) <= bound {
			continue
		}
		if segmentDist(o.Position(now), from, to) <= float64(r) {
			return false
		}
	}
	return true
}

// segmentDist is the distance on the X/Y plane from p to the segment ab.
func segmentDist(p, a, b botclient.Point) float64 {
	ax, ay := float64(a.X), float64(a.Y)
	dx, dy := float64(b.X)-ax, float64(b.Y)-ay
	px, py := float64(p.X)-ax, float64(p.Y)-ay
	d2 := dx*dx + dy*dy
	if d2 == 0 {
		return math.Hypot(px, py)
	}
	u := max(0, min(1, (px*dx+py*dy)/d2))
	return math.Hypot(px-u*dx, py-u*dy)
}
