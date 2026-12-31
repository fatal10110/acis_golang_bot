package loot

import (
	"fmt"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/recipeindex"
)

// The loot counters (#1550). With 100 rolls a kill a corpse leaves several
// stacks, and no drop-only recipe scroll ever reached a bag: the counters tell
// whether the queue loses them or the party's loot rule leaves them to
// another. Each item is counted once per event, in the metrics
// (Deps.Metrics) and in the tally the session's line reads (End). The counts
// are per bot: in a party every member that fought the monster counts its drop
// and queues it, so one scroll the party picks up reads dropped and queued once
// a member, picked once and mate for the others, never left.

// The events of an item, indexed into lootEventNames.
const (
	evDropped = iota
	evQueued
	evPicked
	evTimedOut
	evLeft
	evMate
	evCount
)

// lootEventNames are the metrics labels of the events, indexed by event.
var lootEventNames = [evCount]string{
	evDropped:  botmetrics.LootDropped,
	evQueued:   botmetrics.LootQueued,
	evPicked:   botmetrics.LootPicked,
	evTimedOut: botmetrics.LootTimedOut,
	evLeft:     botmetrics.LootLeft,
	evMate:     botmetrics.LootMate,
}

// counted is what the loot counted of one item in sight: its kind, fixed when
// it was first counted, and the events counted, by bit.
type counted struct {
	scroll, wanted bool
	seen           uint8
}

// tally is a session's count of the items, of the recipe scrolls among them and
// of the wanted ones (scrolls included), by event.
type tally struct {
	all, scrolls, wanted [evCount]int
}

// count adds one event of an item to the metrics and to the tally.
func (t *tally) count(ev int, c counted) {
	t.all[ev]++
	if c.scroll {
		t.scrolls[ev]++
	}
	if c.wanted {
		t.wanted[ev]++
	}
}

// tallyString is the counts of a set by event, "dropped=2 queued=2 ...".
func tallyString(n [evCount]int) string {
	var sb strings.Builder
	for ev, name := range lootEventNames {
		if ev > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%s=%d", name, n[ev])
	}
	return sb.String()
}

// note counts event ev of ground item it, once per item and event. A drop or a
// queueing starts the item's record, fixing its kind; a pickup or a leaving is
// counted only for an item the loot counted before (settle, which forgets the
// item: it is picked up, taken by a mate or left once).
func (l *Loot) note(it GroundItem, ev int) {
	id := it.ObjectID
	c, ok := l.counts[id]
	if !ok {
		if ev != evDropped && ev != evQueued {
			return
		}
		c.scroll = l.isScroll(it.TemplateID)
		c.wanted = l.wanted(it)
	}
	if bit := uint8(1) << ev; c.seen&bit != 0 {
		return
	}
	c.seen |= 1 << ev
	if l.counts == nil {
		l.counts = make(map[int32]counted)
	}
	l.counts[id] = c
	l.sess.count(ev, c)
	l.metrics.Loot(lootEventNames[ev], c.scroll, c.wanted)
}

// settle counts the outcome ev (picked, mate or left) of item id and forgets it: the
// item left the ground, so nothing more happens to it.
func (l *Loot) settle(id int32, ev int) {
	if _, ok := l.counts[id]; ok {
		l.note(GroundItem{ObjectID: id}, ev)
		delete(l.counts, id)
	}
}

// isScroll reports whether template id is a recipe scroll of the travel map, by the process's
// table (recipeindex).
func (l *Loot) isScroll(id int32) bool {
	if l.scrolls == nil {
		if l.cfg.Travel == nil {
			return false
		}
		l.scrolls = recipeindex.Of(l.cfg.Travel).Scrolls
	}
	_, ok := l.scrolls[id]
	return ok
}

// End writes the session's line: what became of the recipe scrolls and the
// wanted items the bot's kills dropped or it queued. Items still lying in sight
// count as left. Nothing is written for a session that met none. A visit to a
// ground pile still open ends here too (endVisit). Off: nothing.
func (l *Loot) End(now time.Time) {
	if l == nil {
		return
	}
	if !l.visit.since.IsZero() {
		l.endVisit(now, "session end")
	}
	for id := range l.counts {
		l.settle(id, evLeft)
	}
	if l.sess.wanted[evDropped]+l.sess.wanted[evQueued] == 0 {
		return
	}
	l.log.Info("loot: scrolls and wanted items of the session",
		"scrolls", tallyString(l.sess.scrolls), "wanted", tallyString(l.sess.wanted), "all", tallyString(l.sess.all))
}
