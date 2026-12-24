package view

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// NearestPlayer is the live player in sight nearest the bot at now that ok
// passes, 0 for none; ok runs nearest first (ties by object id), so a costly
// check runs only until one passes. The distance is the horizontal one. It
// replaces Brain.nearestPlayer, which the duels and the player hunting both
// use.
func NearestPlayer(w *botclient.World, now time.Time, ok func(id int32, o *botclient.Object) bool) int32 {
	from := w.Self.Position(now)
	type cand struct {
		id int32
		d  int64
	}
	var cs []cand
	for id, o := range w.Objects {
		if o.Kind == botclient.KindPlayer && !o.Dead && id != w.Self.ObjectID {
			cs = append(cs, cand{id, dist2(from, o.Position(now))})
		}
	}
	slices.SortFunc(cs, func(x, y cand) int { return cmp.Or(cmp.Compare(x.d, y.d), cmp.Compare(x.id, y.id)) })
	for _, c := range cs {
		if ok(c.id, w.Objects[c.id]) {
			return c.id
		}
	}
	return 0
}
