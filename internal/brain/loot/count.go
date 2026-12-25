package loot

import (
	"fmt"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// The loot counters (#1550). With 100 rolls a kill a corpse leaves several
// stacks, and no drop-only recipe scroll ever reached a bag: the counters tell
// whether the queue loses them or the party's loot rule leaves them to
// another. Each item is counted once per event, in the metrics
// (Deps.Metrics) and in the tally the session's line reads (End).

// The events of an item, indexed into lootEventNames.
const (
	evDropped = iota
	evQueued
	evPicked
	evTimedOut
	evLeft
	evCount
)

// lootEventNames are the metrics labels of the events, indexed by event.
var lootEventNames = [evCount]string{
	evDropped:  botmetrics.LootDropped,
	evQueued:   botmetrics.LootQueued,
	evPicked:   botmetrics.LootPicked,
	evTimedOut: botmetrics.LootTimedOut,
	evLeft:     botmetrics.LootLeft,
}

// outcome is the events that end an item's story: it is picked up or it is
// left, once.
const outcome = 1<<evPicked | 1<<evLeft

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
// counted only for an item the loot counted before, and only one of the two.
func (l *Loot) note(it GroundItem, ev int) {
	id := it.ObjectID
	c, ok := l.counts[id]
	if !ok {
		if ev != evDropped && ev != evQueued {
			return
		}
		c.scroll = l.isScroll(it.TemplateID)
		c.wanted = c.scroll || l.keeperTakes(it)
	}
	if bit := uint8(1) << ev; c.seen&bit != 0 || bit&outcome != 0 && c.seen&outcome != 0 {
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

// settle counts the outcome ev (picked or left) of item id and forgets it: the
// item left the ground, so nothing more happens to it.
func (l *Loot) settle(id int32, ev int) {
	if _, ok := l.counts[id]; ok {
		l.note(GroundItem{ObjectID: id}, ev)
		delete(l.counts, id)
	}
}

// isScroll reports whether template id is a recipe scroll of the travel map.
func (l *Loot) isScroll(id int32) bool {
	if l.scrolls == nil {
		l.scrolls = make(map[int32]bool)
		if t := l.cfg.Travel; t != nil {
			for _, r := range t.Recipes() {
				l.scrolls[r.ScrollID] = true
			}
		}
	}
	return l.scrolls[id]
}

// End writes the session's line: what became of the recipe scrolls and the
// wanted items the bot's kills dropped or it queued. Items still lying in sight
// count as left. Nothing is written for a session that met none. Off: nothing.
func (l *Loot) End(_ time.Time) {
	if l == nil {
		return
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
