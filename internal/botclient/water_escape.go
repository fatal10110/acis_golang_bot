package botclient

import "time"

// leaveWater gets the bot out of water its pick found no landing in reach
// from (spotState.adrift, #971), where it would idle for good: with no spot
// there is no walk, so the walker's own /unstuck on isolated ground never
// runs. It reads a Scroll of Escape when it carries one and nothing attacks
// it (safeToEscape), once until its next teleport (walker.scrollAt); else,
// or after a read that took it nowhere, it asks /unstuck as the walker does,
// under the shared breaker and the walker's petition refusal
// (walker.escaping, escapeRefused). It holds while the recall cast runs and
// for escapeRetry after its end, the teleport landing just after it, or
// after the packet when no cast started. A bot no longer in water, or one
// the breaker or a refusal stops, gets nothing: the pick runs again after
// spotRetry.
//
// Pacing: the UseItem has no server gate but the item's own
// (network/item_use_gate.go) and goes out once per teleport; the /unstuck
// (RequestUserCommand, ungated: client_ingame.go handleRequestUserCommand)
// goes out escapeRetry apart at least and escapeTries in escapeEvery at
// most (escapeBreaker).
func (b *Brain) leaveWater(now time.Time) (Action, bool) {
	w, s := &b.walk, &b.world.Self
	pos := b.standing(now)
	if b.walker().nav == nil || !w.nav.Water.Contains(int(pos.X), int(pos.Y), int(pos.Z)) {
		b.spot.adrift = false
		return Action{}, false
	}
	if s.Casting(now) {
		return Action{}, true
	}
	if w.escaping {
		if now.Sub(escapeWait(w.escapeAt, s.castEnd)) < escapeRetry {
			return Action{}, true
		}
		w.escaping = false
	}
	if !w.scrollAt.IsZero() && now.Sub(escapeWait(w.scrollAt, s.castEnd)) < escapeRetry {
		return Action{}, true
	}
	if it, ok := b.world.Inventory.ByTemplate(scrollOfEscape); ok && w.scrollAt.IsZero() && b.safeToEscape(now) {
		switch {
		case s.Sitting:
			return b.toggle(now), true
		case now.Sub(b.store.stoodAt) < storeStandSettle:
			// The server queues an item cast behind a stand-up
			// (item_skill_cast.go itemAICastBusy): wait it out.
			return Action{}, true
		}
		b.log.Info("in water, no landing in reach: reading a Scroll of Escape", "at", logPoint(pos))
		a := useItemAction(it)
		a.walk = true
		return a, true
	}
	if w.escapeRefused || b.escape.open(now) {
		return Action{}, false
	}
	w.escaping = true
	b.log.Info("in water, no landing in reach: asking /unstuck", "at", logPoint(pos))
	a := escapeAction()
	a.walk = true
	return a, true
}
