package loot

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// A visit to a ground pile: what bounds it (docs/new-brain/loot.md, "A ground
// pile").
const (
	// pileOver is how many stacks of the others' adena queued within
	// Loot.Radius open a visit: a kill's category rolls leave about ten stacks,
	// so only a pile queues this many.
	pileOver = 50
	// pileFor is how long a visit lasts from its first decision. The loot rule
	// ranks above the gear, market and shop errands, which wait meanwhile.
	pileFor = 30 * time.Minute
	// pileRest is how long after a visit that ran pileFor the bot leaves the
	// others' adena alone, and how long without adena in reach ends a visit.
	pileRest = 10 * time.Minute
	// pileTries is how many items one decision of a visit may give up for want
	// of a way there before it passes the turn: each may cost a path search.
	pileTries = 8
	// pileCells is how many cells the searches of one decision of a visit may
	// expand before it gives no further item a try: one search's budget, so a
	// give-up that flooded it is the decision's last, and the ones that cost no
	// search still go pileTries a decision (#1717).
	pileCells = walk.Budget
	// pileHeld is how long a visit leaves a stack an aggressive monster stands
	// on the way to before it looks again: monsters move, the pile stays.
	pileHeld = time.Minute
)

// pileVisit is the bot's visit to a ground pile and the tally of its line.
type pileVisit struct {
	// since is the visit's first decision, zero for none; seen its last.
	since, seen time.Time
	// restUntil is when the others' adena is taken again after a visit that ran
	// pileFor.
	restUntil time.Time
	// on is whether the decision at hand is one of a visit.
	on bool
	// clicked and count are the last adena stack of the others the visit
	// clicked, and its size.
	clicked, count int32
	// clicks, picked, adena and givenUp are the line's: clicks on the others'
	// adena, the stacks and the adena of those the bot got, and the items given
	// up for want of a way there.
	clicks, picked, givenUp int
	adena                   int64
}

// pileStep keeps the visit at now, after the items due are queued and before the
// head of the queue is read. A visit opens at pileOver stacks of the others'
// adena within reach and ends after pileFor, or once none was in reach for
// pileRest. In it the items out of Loot.Radius go back to the ground record, so
// the bot is not walked back across the pile.
func (l *Loot) pileStep(now time.Time) {
	v := &l.visit
	v.on = false
	if !v.since.IsZero() && now.Sub(v.seen) >= pileRest {
		l.endVisit(v.seen, "no pile in reach")
	}
	if now.Before(v.restUntil) {
		l.shelve(now, true)
		return
	}
	if v.since.IsZero() {
		if !l.adenaInReach(now, pileOver) {
			return
		}
		v.since, v.seen = now, now
	}
	if now.Sub(v.since) >= pileFor {
		l.endVisit(now, "its time is up")
		v.restUntil = now.Add(pileRest)
		l.shelve(now, true)
		return
	}
	v.on = true
	l.shelve(now, false)
	if l.adenaInReach(now, 1) {
		v.seen = now
	}
}

// adenaInReach reports whether need stacks of the others' adena are queued
// within Loot.Radius at now.
func (l *Loot) adenaInReach(now time.Time, need int) bool {
	q := &l.q
	if len(q.items) < need {
		return false
	}
	from, r := l.w.Self.Position(now), int64(l.p.Loot.Radius)
	for _, id := range q.items {
		if it, ok := l.w.Ground[id]; ok && it.TemplateID == adenaID && !q.own[id] && !q.mates[id] && dist2(from, it.Pos) <= r*r {
			if need--; need == 0 {
				return true
			}
		}
	}
	return false
}

// shelve returns queued ground items to the ground record, from which a later
// scan queues them again: in a visit the unwanted ones out of Loot.Radius,
// while rest all the adena. The bot's own drops and a party mate's stay.
func (l *Loot) shelve(now time.Time, rest bool) {
	q := &l.q
	from, r := l.w.Self.Position(now), int64(l.p.Loot.Radius)
	i := -1
	q.items = slices.DeleteFunc(q.items, func(id int32) bool {
		i++
		it, ok := l.w.Ground[id]
		switch {
		case !ok || q.own[id] || q.mates[id]:
			return false
		case rest:
			if it.TemplateID != adenaID {
				return false
			}
		case dist2(from, it.Pos) <= r*r || l.wanted(it):
			return false
		}
		if i == 0 {
			q.unclick()
		}
		l.groundSeen(id, now, 0)
		return true
	})
}

// unclick forgets what the queue holds of its head's clicks and walk.
func (q *queue) unclick() {
	q.started, q.clicked, q.standFor, q.pending = time.Time{}, time.Time{}, 0, false
}

// pileScan is what one nextLoot keeps between the heads pileHead takes. The
// first is found by a look at every queued item; from the second on the queue's
// items are ordered once and taken from that order, so a decision that skips S
// of N queued items looks at no more than 2N of them, not S times N: a pile
// queues tens of thousands, and a bot that can take none of them skips each
// (#1717).
type pileScan struct {
	scanned bool
	// order is the items as the scans left would take them, the next first;
	// nil until the second scan.
	order []int32
	// looked counts the queued items looked up, for the long decision's line.
	looked int
}

// pileHead returns the head of the queue a visit takes next, head unless the
// visit moves another there: a drop of a creature the bot fought, else the
// nearest item. A head the bot clicked or walks to keeps its place (Failed
// pairs the server's answers with it), as a recipe scroll or a wanted item does.
// While a loot stall pauses ground items (lootMisses) the order stands: each is
// set aside one by one (nextLoot). s is the nextLoot's, which between two calls
// takes no more from the queue than its head.
func (l *Loot) pileHead(head int32, now time.Time, s *pileScan) int32 {
	q := &l.q
	if !l.visit.on || !q.started.IsZero() || q.standFor == head || q.groundPaused(head, now) || l.rankID(head) > rankRest {
		return head
	}
	var best int
	switch {
	case !s.scanned:
		s.scanned = true
		best = l.pileNearest(now, s)
	default:
		if s.order == nil {
			s.order = l.pileOrder(now, s)
		}
		// An item of the order that left the queue as a head of its own is
		// passed by.
		for best = -1; best < 0 && len(s.order) > 0; s.order = s.order[1:] {
			best = slices.Index(q.items, s.order[0])
		}
		best = max(best, 0)
	}
	id := q.items[best]
	copy(q.items[1:best+1], q.items[:best])
	q.items[0] = id
	return id
}

// pileNearest is the index in the queue of the item pileHead takes: the first
// drop of a creature the bot fought, else the first of the nearest items.
func (l *Loot) pileNearest(now time.Time, s *pileScan) int {
	q := &l.q
	from := l.w.Self.Position(now)
	best, near := 0, int64(-1)
	for i, id := range q.items {
		s.looked++
		it, ok := l.w.Ground[id]
		if !ok {
			continue
		}
		if q.own[id] {
			return i
		}
		if d := dist3(from, it.Pos); near < 0 || d < near {
			best, near = i, d
		}
	}
	return best
}

// pileOrder is the queued items still on the ground in the order pileNearest
// would take them one after another: the bot's own drops as queued, then by
// distance, the earlier queued first of two as near.
func (l *Loot) pileOrder(now time.Time, s *pileScan) []int32 {
	q := &l.q
	from := l.w.Self.Position(now)
	type spot struct {
		id int32
		d  int64
	}
	spots := make([]spot, 0, len(q.items))
	for _, id := range q.items {
		s.looked++
		it, ok := l.w.Ground[id]
		if !ok {
			continue
		}
		d := int64(-1)
		if !q.own[id] {
			d = dist3(from, it.Pos)
		}
		spots = append(spots, spot{id, d})
	}
	slices.SortStableFunc(spots, func(a, b spot) int { return cmp.Compare(a.d, b.d) })
	order := make([]int32, len(spots))
	for i, sp := range spots {
		order[i] = sp.id
	}
	return order
}

// dist3 is the squared distance between a and b: a pile spans floors, and an
// item under the bot's feet on another one is far.
func dist3(a, b botclient.Point) int64 {
	dz := int64(a.Z - b.Z)
	return dist2(a, b) + dz*dz
}

// pileClick records the click on the queue's head for the visit's line.
func (l *Loot) pileClick() {
	v, id := &l.visit, l.q.items[0]
	if it, ok := l.w.Ground[id]; ok && v.on && it.TemplateID == adenaID && !l.q.own[id] {
		v.clicked, v.count = id, max(it.Count, 1)
		v.clicks++
	}
}

// pilePicked counts the bot's pickup of item id for the visit's line.
func (l *Loot) pilePicked(id int32) {
	v := &l.visit
	if id != 0 && id == v.clicked {
		v.picked++
		v.adena += int64(v.count)
		v.clicked = 0
	}
}

// endVisit writes the line of the visit that ended at end and forgets it.
func (l *Loot) endVisit(end time.Time, why string) {
	v := &l.visit
	l.log.Info("loot: a visit to a ground pile ended", "why", why, "minutes", int(end.Sub(v.since).Minutes()),
		"clicks", v.clicks, "picked", v.picked, "adena", v.adena, "given_up", v.givenUp)
	*v = pileVisit{restUntil: v.restUntil}
}
