package loot

import (
	"slices"
	"time"
)

// What the bot wants more than the rest of a corpse's drops (#1550). With 100
// rolls a kill a corpse leaves several stacks, the server keeps each for the
// killer for 15 s (regularLootProtection, droproll.go), and the queue takes one
// click every 3 s: ten stacks outlast the protection, and a recipe scroll the
// bot lacks is worth more than the adena in front of it.

// wanted reports whether ground item it is one the bot takes before the rest:
// a recipe scroll of the travel map, or an item the party's keeper takes
// (Hooks.KeeperTakes: the crafting items of a workshop, the items of an order).
func (l *Loot) wanted(it GroundItem) bool {
	return l.isScroll(it.TemplateID) || l.keeperTakes(it)
}

// enqueue queues item id, lying as it. A wanted item goes ahead of the items
// that are not, behind those wanted already queued (oldest first among them)
// and behind a head the bot clicked already: Failed pairs the server's answers
// with the head, so a click in flight keeps its place. Any other item goes last.
func (l *Loot) enqueue(it GroundItem, id int32) {
	q := &l.q
	at := len(q.items)
	if it.ObjectID == id && l.wanted(it) {
		at = 0
		if !q.started.IsZero() {
			at = min(1, len(q.items))
		}
		for at < len(q.items) && l.wantedID(q.items[at]) {
			at++
		}
	}
	q.items = slices.Insert(q.items, at, id)
}

// wantedID is wanted for the queued item id; an item gone from the ground is
// not.
func (l *Loot) wantedID(id int32) bool {
	it, ok := l.w.Ground[id]
	return ok && l.wanted(it)
}

// clockFrom is when the time Loot.Timeout bounds starts for head id: its first
// click, or for a wanted item the last blow the bot exchanged since, so the
// fight that held the loot rule off does not use up the time the bot had to
// click the item (next).
func (l *Loot) clockFrom(id int32) time.Time {
	q := &l.q
	if q.lastBlow.After(q.started) && l.wantedID(id) {
		return q.lastBlow
	}
	return q.started
}
