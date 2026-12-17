package walk

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// LeaveWater gets the bot out of water its pick found no landing in reach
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
func (w *Walker) LeaveWater(now time.Time) (botclient.Action, bool) {
	s := &w.world.Self
	pos := w.Standing(now)
	if w.size().nav == nil || !w.nav.Water.Contains(int(pos.X), int(pos.Y), int(pos.Z)) {
		if w.hooks.Dry != nil {
			w.hooks.Dry()
		}
		return botclient.Action{}, false
	}
	if s.Casting(now) {
		return botclient.Action{}, true
	}
	if w.escaping {
		if now.Sub(escapeWait(w.escapeAt, s.CastEnd())) < escapeRetry {
			return botclient.Action{}, true
		}
		w.escaping = false
	}
	if !w.scrollAt.IsZero() && now.Sub(escapeWait(w.scrollAt, s.CastEnd())) < escapeRetry {
		return botclient.Action{}, true
	}
	if it, ok := w.world.Inventory.ByTemplate(scrollOfEscape); ok && w.scrollAt.IsZero() && view.SafeToEscape(w.world, now) {
		switch {
		case s.Sitting:
			return w.stand(now), true
		case now.Sub(w.stoodAt()) < storeStandSettle:
			// The server queues an item cast behind a stand-up
			// (item_skill_cast.go itemAICastBusy): wait it out.
			return botclient.Action{}, true
		}
		w.log.Info("in water, no landing in reach: reading a Scroll of Escape", "at", logPoint(pos))
		a := useItemAction(it)
		a.SetWalk(true)
		return a, true
	}
	if w.escapeRefused || w.escape.Open(now) {
		return botclient.Action{}, false
	}
	w.escaping = true
	w.log.Info("in water, no landing in reach: asking /unstuck", "at", logPoint(pos))
	a := escapeAction()
	a.SetWalk(true)
	return a, true
}
