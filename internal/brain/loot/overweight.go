package loot

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Overweight is rule "overweight", the overweight recovery (#488), an
// operational limit rather than a persona default: from the immobile band the
// bot drops what it carries where it stands, one stack per decision, until its
// load is under the half-speed band again. A town trip cannot shed the load of
// a bot that cannot move, and a Scroll of Escape would leave it as stuck in
// town. It drops its Loot.Junk first, lowest object id first, then the
// heaviest stack it would sell, a piece of a set it keeps last (shedItem);
// worn, kept, quest, augmented, enchanted and valuable items are never
// dropped.
//
// It runs ahead of "attacked": a drop needs no move, so a bot in combat sheds
// as well, and between drops, while the drop gate is closed, it leaves the
// decision to the fight. Rule "overweight hold", after "attacked", holds the
// rules after it until the next drop.
//
// It sends RequestDropItem: the drop gate (Deps.Allow) spaces the drops at the
// server's drop gate (config_gates.go DropItemDelay), and dropRetry spaces a
// repeated drop of one stack. The server's drop never checks weight
// (network/inventory.go dropLiveItem), so an immobile bot may drop. Off: no
// match.
func (l *Loot) Overweight(now time.Time) (Action, bool) {
	if l == nil {
		return Action{}, false
	}
	a, ok := l.shedStep(now)
	if !ok || a.Kind() != botclient.ActDrop || l.allow != nil && !l.allow(a, now) {
		return Action{}, false
	}
	return a, true
}

// OverweightHold is rule "overweight hold": it holds every rule after
// "attacked" while the bot sheds: no rest, errand, trip or farming until its
// load is under the half-speed band or nothing is left to drop. Off: no match.
func (l *Loot) OverweightHold(now time.Time) (Action, bool) {
	if l == nil {
		return Action{}, false
	}
	if _, ok := l.shedStep(now); ok {
		return Action{}, true
	}
	return Action{}, false
}

// shedStep is the overweight recovery's next step: the drop of shedItem at the
// bot's position, or a hold without an action while the bot walks at a speed
// above 0, since the drop names where it stands; a move stalled at speed 0
// stands where the server holds it (SelfState.Stalled). It reports false when
// the bot is not shedding or has nothing left to drop.
func (l *Loot) shedStep(now time.Time) (Action, bool) {
	s := &l.w.Self
	switch band := view.WeightBand(s.Load, s.MaxLoad); {
	case band >= view.ImmobileBand:
		l.shedding = true
	case band < view.SlowBand:
		l.shedding = false
	}
	if !l.shedding {
		return Action{}, false
	}
	it, ok := l.shedItem(now)
	if !ok {
		return Action{}, false
	}
	if s.Moving(now) && !s.Stalled() {
		return Action{}, true
	}
	return dropAction(it, s.Position(now)), true
}

// shedItem is the stack shedStep drops next: the Loot.Junk stack with the
// lowest object id, else the heaviest stack of a known weight
// (TravelMap.Weights) the bot would sell rather than keep, and only then the
// heaviest piece of a set it keeps (Hooks.KeepsForSet: the set it buys towards
// or the second set of its build, #1040); never a worn, quest, augmented,
// enchanted or valuable item, adena, nor a stack it asked to drop within
// dropRetry. With no item weights known it drops only junk.
func (l *Loot) shedItem(now time.Time) (Item, bool) {
	var junk, heavy, kept Item
	var heaviest, keptWeight int64
	t, h := l.cfg.Travel, &l.hooks
	for _, it := range l.w.Inventory.Items {
		if it.Equipped || it.TemplateID == adenaID || it.SubCategory == subCategoryQuest || it.Augmentation != 0 {
			continue
		}
		if at, ok := l.q.dropped[it.ObjectID]; ok && now.Sub(at) < dropRetry {
			continue
		}
		if slices.Contains(l.p.Loot.Junk, it.TemplateID) {
			if junk.ObjectID == 0 || it.ObjectID < junk.ObjectID {
				junk = it
			}
			continue
		}
		if t == nil || it.Enchant > 0 || l.keeps(it) || h.WearsNext != nil && h.WearsNext(it) || h.FallsBack != nil && h.FallsBack(it) || h.Valuable != nil && h.Valuable(it) {
			continue
		}
		wt := int64(t.Weights()[it.TemplateID]) * int64(max(it.Count, 1))
		if h.KeepsForSet != nil && h.KeepsForSet(it) {
			if wt > keptWeight || (wt == keptWeight && wt > 0 && it.ObjectID < kept.ObjectID) {
				kept, keptWeight = it, wt
			}
			continue
		}
		if wt > heaviest || (wt == heaviest && wt > 0 && it.ObjectID < heavy.ObjectID) {
			heavy, heaviest = it, wt
		}
	}
	switch {
	case junk.ObjectID != 0:
		return junk, true
	case heavy.ObjectID != 0:
		return heavy, true
	}
	return kept, kept.ObjectID != 0
}
