package loot

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// pickupAction clicks ground item id from origin, which picks it up, the
// server walking the character there first when it is out of reach.
func pickupAction(id int32, from botclient.Point) Action {
	var a Action
	a.SetKind(botclient.ActPickup)
	a.SetPayload(botwire.EncodeAction(id, from))
	a.SetObject(id)
	return a
}

// dropAction drops the whole stack it at p.
func dropAction(it Item, p botclient.Point) Action {
	var a Action
	a.SetKind(botclient.ActDrop)
	a.SetPayload(botwire.EncodeRequestDropItem(it.ObjectID, it.Count, p))
	a.SetObject(it.ObjectID)
	return a
}

// Rule is rule "loot": with no attacker left, drop a stack of junk when
// overweight, else pick up the first queued item (a recipe scroll first, then
// the other wanted items, oldest first among equals: enqueue) that fits under
// Loot.StopAbove, standing up first. A click waits lootRetry, and the walk to
// the item the server starts, before the next; Timeout after the first, the
// bot gives the item up, and at once when the server refuses a click it sent
// within pick-up range (Failed).
//
// It sends Action (frame bucket, lootRetry) and RequestDropItem (the drop
// gate, dropRetry per stack). Off: no match.
func (l *Loot) Rule(now time.Time) (Action, bool) {
	if l == nil {
		return Action{}, false
	}
	if len(l.combat.Attackers(now)) > 0 || l.combat.Unfought(now) != 0 {
		return Action{}, false
	}
	if a, ok := l.dropJunk(now); ok {
		return a, true
	}
	id := l.nextLoot(now)
	if id == 0 {
		return Action{}, false
	}
	s, q := &l.w.Self, &l.q
	if s.Sitting {
		return l.stand.Action(now), true
	}
	if !q.clicked.IsZero() && (s.Moving(now) || now.Sub(q.clicked) < lootRetry) {
		return Action{}, true
	}
	from, at := s.Position(now), l.w.Ground[id].Pos
	open := l.walker.PickUpOpen(from, at)
	// A walk, the bot's own or the server's to an item out of reach of a click
	// (it starts the walk, whatever the geodata says), that passes an aggressive
	// monster the bot would not fight is not made: the item is left where it
	// lies, a wanted one set aside until the way is clear (walkClear, holdBack).
	if (!open || !within3(from, at, pickupStand)) && !l.walkClear(from, at, now) {
		l.log.Debug("loot: an item left, an aggressive monster above the bot stands on the way", "item", l.w.Ground[id].TemplateID)
		l.holdBack(id)
		return Action{}, false
	}
	if open {
		return pickupAction(id, from), true
	}
	// Walk to a stand point the pick-up holds from first; an item with none
	// the bot reaches is given up.
	if q.standFor != id {
		st, ok := l.walker.StandPoint(from, at, pickupStand, nav.StandPickUp, 0)
		if !ok {
			q.skip()
			return Action{}, false
		}
		q.stand, q.standFor = st, id
	}
	a, st := l.walker.GoTo(q.stand, walk.Slop, walk.Pickup, now)
	if st != walk.Walking {
		// Unreachable, or there and the pick-up still closed (the item lies
		// off the stand point's floor): give it up.
		q.skip()
		return Action{}, false
	}
	return a, true
}

// dropJunk drops the junk stack with the lowest object id the bot carries,
// unequipped and not asked to drop within dropRetry, when its weight is at or
// over DropAbove and it stands still.
func (l *Loot) dropJunk(now time.Time) (Action, bool) {
	s, p := &l.w.Self, &l.p.Loot
	if p.DropAbove <= 0 || s.MaxLoad <= 0 || below(s.Load, s.MaxLoad, p.DropAbove) || s.Moving(now) {
		return Action{}, false
	}
	var junk Item
	for _, it := range l.w.Inventory.Items {
		if it.Equipped || !slices.Contains(p.Junk, it.TemplateID) || (junk.ObjectID != 0 && it.ObjectID > junk.ObjectID) {
			continue
		}
		if t, ok := l.q.dropped[it.ObjectID]; ok && now.Sub(t) < dropRetry {
			continue
		}
		junk = it
	}
	if junk.ObjectID == 0 {
		return Action{}, false
	}
	return dropAction(junk, s.Position(now)), true
}

// below reports whether cur is under pct percent of maxV; never for an
// unknown maximum.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}
