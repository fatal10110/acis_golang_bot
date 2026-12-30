package walk

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// LeaveWater gets the bot out of water its pick found no landing in reach
// from (spotState.adrift, #971), where it would idle for good: with no spot
// there is no walk, so the walker's own /unstuck on isolated ground never
// runs. The way out is the recall (recall). A bot no longer in water, or one
// the recall gets nothing for, gets nothing: the pick runs again after
// spotRetry.
func (w *Walker) LeaveWater(now time.Time) (botclient.Action, bool) {
	if !w.InWater(now) {
		if w.hooks.Dry != nil {
			w.hooks.Dry()
		}
		return botclient.Action{}, false
	}
	return w.recall(w.Standing(now), "in water, no landing in reach", now)
}

// LeaveGround takes the bot off ground no walk or trip leaves (the spots' cut
// off verdict, spots.CutOff, #1678) by the recall (recall).
func (w *Walker) LeaveGround(now time.Time) (botclient.Action, bool) {
	return w.recall(w.Standing(now), "cut off from every gatekeeper and spot", now)
}

// InWater reports whether the bot stands in a water zone, where it swims and,
// once its breath ran out, drowns. False without navigation.
func (w *Walker) InWater(now time.Time) bool {
	if w == nil || w.nav == nil {
		return false
	}
	pos := w.Standing(now)
	return w.nav.Water.Contains(int(pos.X), int(pos.Y), int(pos.Z))
}

// recall is the way out of a place no walk leaves, the bot standing at pos,
// why the reason its line names. It reads a Scroll of Escape when the bot
// carries one and nothing attacks it (view.SafeToEscape), once until its next
// teleport (walker.scrollAt): the server recalls it to the nearest town after
// the item's 20 s cast (skill 2013). Else, or after a read cut short or never
// started, it asks /unstuck as the walker does (standing a seated bot up
// first), under the shared breaker and the walker's petition refusal
// (walker.escaping, escapeRefused): a 5 minute cast (skill 2099) to the
// nearest town. It holds while the recall cast runs and for escapeRetry after
// its end, the teleport landing just after it, or after the packet when no
// cast started. A bot the breaker or a refusal stops gets nothing.
//
// A recall whose cast ran to its end and took the bot nowhere is asked no
// more from that map tile (noteRecall): the bot walks off by water instead
// (startLeaving), and gets nothing where there is no such way.
//
// Pacing: the UseItem has no server gate but the item's own
// (network/item_use_gate.go) and goes out once per teleport; the /unstuck
// (RequestUserCommand, ungated: client_ingame.go handleRequestUserCommand)
// goes out escapeRetry apart at least and escapeTries in escapeEvery at
// most (escapeBreaker).
func (w *Walker) recall(pos botclient.Point, why string, now time.Time) (botclient.Action, bool) {
	s := &w.world.Self
	if s.Casting(now) {
		return botclient.Action{}, true
	}
	if w.leaving.on {
		return w.leave(now)
	}
	if w.escaping {
		if now.Sub(escapeWait(w.escapeAt, s.CastEnd())) < escapeRetry {
			return botclient.Action{}, true
		}
		w.escaping = false
		w.noteRecall(pos, w.escapeAt)
	}
	if !w.scrollAt.IsZero() {
		if now.Sub(escapeWait(w.scrollAt, s.CastEnd())) < escapeRetry {
			return botclient.Action{}, true
		}
		w.noteRecall(pos, w.scrollAt)
	}
	if w.recallsNowhere(pos) {
		return w.startLeaving(pos, why, now)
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
		w.log.Info(why+": reading a Scroll of Escape", "at", logPoint(pos))
		a := useItemAction(it)
		a.SetWalk(true)
		return a, true
	}
	if w.escapeRefused || w.escape.Open(now) {
		return botclient.Action{}, false
	}
	// The server refuses a seated caster (model/actor/cast/player_gate.go
	// playerStateBlocksCast, ErrSitting): stand first. It queues the cast
	// behind the stand-up.
	if s.Sitting {
		return w.stand(now), true
	}
	w.escaping = true
	w.log.Info(why+": asking /unstuck", "at", logPoint(pos))
	a := escapeAction()
	a.SetWalk(true)
	return a, true
}
