package loot

import (
	"maps"
	"slices"
	"time"
)

// What the bot wants more than the rest of a corpse's drops (#1550). With 100
// rolls a kill a corpse leaves several stacks, the server keeps each for the
// killer for 15 s (regularLootProtection, droproll.go), and the queue takes one
// click every 3 s: ten stacks outlast the protection, and a recipe scroll the
// bot lacks is worth more than the adena in front of it.

// wanted reports whether ground item it is one the bot takes before the rest:
// a recipe scroll of the travel map, or an item wantedMore names.
func (l *Loot) wanted(it GroundItem) bool {
	return l.isScroll(it.TemplateID) || l.wantedMore(it)
}

// wantedMore reports whether ground item it is a wanted item that is no recipe
// scroll of the travel map: one the party's keeper takes (Hooks.KeeperTakes: the
// crafting items of a workshop, the items of an order), an ingredient of the
// bot's own recipe project (Hooks.ProjectWants) or an item the market asks for
// (Hooks.DemandWants, #1555). The two feature hooks read a set their owner
// refreshes, so this is cheap enough for every queued item (rank).
func (l *Loot) wantedMore(it GroundItem) bool {
	return l.keeperTakes(it) || l.ownWants(it.TemplateID)
}

// ownWants reports whether template id is a project ingredient or a demanded
// item (Hooks.ProjectWants, Hooks.DemandWants); nil hooks want nothing.
func (l *Loot) ownWants(id int32) bool {
	h := &l.hooks
	return h.ProjectWants != nil && h.ProjectWants(id) || h.DemandWants != nil && h.DemandWants(id)
}

// The places of the queue: a recipe scroll first, then the other wanted items
// (a keeper's materials), then the rest.
const (
	rankRest = iota
	rankWanted
	rankScroll
)

// rank is the place of ground item it in the queue.
func (l *Loot) rank(it GroundItem) int {
	switch {
	case l.isScroll(it.TemplateID):
		return rankScroll
	case l.wantedMore(it):
		return rankWanted
	}
	return rankRest
}

// enqueue queues item id, lying as it. A recipe scroll goes ahead of the other
// items, behind the scrolls queued already; a wanted item (wantedMore) goes
// behind the scrolls and the wanted items queued and ahead of the rest, oldest
// first among equals, and a head the bot clicked already keeps its place:
// Failed pairs the server's answers with the head, so a click in flight is not
// moved. Any other item goes last. A workshop's keeper takes every ingredient, so
// a scroll that fell last stands first of ten.
func (l *Loot) enqueue(it GroundItem, id int32) {
	q := &l.q
	at := len(q.items)
	if r := l.rank(it); it.ObjectID == id && r > rankRest {
		at = 0
		if !q.started.IsZero() {
			at = min(1, len(q.items))
		}
		for at < len(q.items) && l.rankID(q.items[at]) >= r {
			at++
		}
	}
	q.items = slices.Insert(q.items, at, id)
}

// rankID is rank for the queued item id; an item gone from the ground has none.
func (l *Loot) rankID(id int32) int {
	it, ok := l.w.Ground[id]
	if !ok {
		return rankRest
	}
	return l.rank(it)
}

// wantedID is wanted for the queued item id; an item gone from the ground is
// not.
func (l *Loot) wantedID(id int32) bool {
	it, ok := l.w.Ground[id]
	return ok && l.wanted(it)
}

// holdBack gives up queued head id, for an aggressive monster on the way to it
// (walkClear). A wanted item is set aside, not lost: requeueAside queues it
// again once the way is clear, while the items behind it go on. Any other is
// left where it lies; a visit to a pile records it again, to be looked at after
// pileHeld.
func (l *Loot) holdBack(id int32, now time.Time) {
	q := &l.q
	if l.wantedID(id) {
		if q.aside == nil {
			q.aside = make(map[int32]bool)
		}
		q.aside[id] = q.own[id]
	} else if l.visit.on {
		l.groundSeen(id, now, pileHeld)
	}
	q.skip()
}

// requeueAside queues again, in object id order, the items set aside
// (holdBack) the way to which is clear at now: no aggressive monster stands on
// it, or the item lies within reach of a click. One outside the loot radius
// waits; one that is no drop of a creature the bot fought must still be one the
// policy takes (groundTakes). Those gone from the ground are forgotten, which
// bounds the set by what lies in sight.
func (l *Loot) requeueAside(now time.Time) {
	p, w, q := &l.p.Loot, l.w, &l.q
	if len(q.aside) == 0 {
		return
	}
	from, r := w.Self.Position(now), int64(p.Radius)
	for _, id := range slices.Sorted(maps.Keys(q.aside)) {
		it, ok := w.Ground[id]
		if !ok {
			delete(q.aside, id)
			continue
		}
		if l.leavesLoot() || dist2(from, it.Pos) > r*r || !within3(from, it.Pos, pickupStand) && !l.walkClear(from, it.Pos, now) {
			continue
		}
		own := q.aside[id]
		delete(q.aside, id)
		if slices.Contains(q.items, id) || !own && !l.groundTakes(it) {
			continue
		}
		if own {
			if q.own == nil {
				q.own = make(map[int32]bool)
			}
			q.own[id] = true
		}
		l.enqueue(it, id)
	}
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
