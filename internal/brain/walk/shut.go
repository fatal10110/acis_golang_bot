package walk

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// A bot is shut in by closed doors once its walks to a place ended for a
// closed door toward walkShutPlaces places, each walkShutApart from the
// others, with no walk to a place finding a route between them (#1622,
// docs/walking.md "Shut in by closed doors"). One place behind a door, asked
// again every walkRetry, never counts twice, and a player who moves about a
// closed room stays one place.
const (
	walkShutPlaces = 6
	walkShutApart  = 1000
)

// shutRun is the places of the run so far. It outlives a reset.
type shutRun struct {
	at [walkShutPlaces]botclient.Point
	n  int
}

// add takes a walk toward dest that ended for a closed door and reports
// whether the run holds walkShutPlaces places.
func (r *shutRun) add(dest botclient.Point) bool {
	near := func(p botclient.Point) bool { return horizontal2(p, dest) < walkShutApart*walkShutApart }
	if r.n < len(r.at) && !slices.ContainsFunc(r.at[:r.n], near) {
		r.at[r.n] = dest
		r.n++
	}
	return r.n == len(r.at)
}

// shutIn takes the walk whose plan found no way but through a closed door and
// reports whether it may leave by /unstuck. Only a walk to a place counts: a
// mob, a pickup or a leader behind a door says nothing of the bot.
func (w *Walker) shutIn() bool {
	if w.purpose != Place {
		return false
	}
	if w.staysPut() {
		w.shut.n = 0
		return false
	}
	return w.shut.add(w.dest)
}

// staysPut reports whether the bot keeps its place whatever doors are closed
// on it: a member of a party it does not lead, a bot whose clan holds a clan
// hall (the bot knows no hall's ground, and the siegable halls are where bots
// get shut in) and one taking part in a siege.
func (w *Walker) staysPut() bool {
	p := &w.world.Party
	return p.In() && p.LeaderID != w.world.Self.ObjectID || w.world.Clan.HallID != 0 ||
		w.hooks.InSiege != nil && w.hooks.InSiege()
}
