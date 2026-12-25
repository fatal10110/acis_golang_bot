package loot

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The inventory slot limit (#528). The server refuses a pickup needing a slot
// past the character's inventory limit (UserInfo.InvLimit, every item held
// counting, worn ones included) with ActionFailed and SystemMessage 129
// (network/pickup.go), but only when it checks the picker's room at all:
// outside a party, or in a finders-keepers one (pickupNeedsRoom). It is an
// operational limit, not a persona default: no pickup the bot knows the server
// refuses goes out.

// roomChecked reports whether the server checks the bot's own inventory room
// for a ground item it picks up (pickup.go pickupNeedsRoom): outside a party,
// or in a finders-keepers one.
func (l *Loot) roomChecked() bool {
	pt := &l.w.Party
	return !pt.In() || pt.Loot == partyLootFindersKeepers
}

// slotsNeeded is how many inventory slots picking up ground item it takes, as
// the server counts them (itemcontainer.Inventory.SlotsNeededFor): none for a
// stackable item whose template the bot holds, nor for a herb (the datapack's,
// TravelMap.Herbs), else one.
func (l *Loot) slotsNeeded(it GroundItem) int {
	if t := l.cfg.Travel; t != nil && t.Herbs()[it.TemplateID] {
		return 0
	}
	if _, held := l.w.Inventory.ByTemplate(it.TemplateID); it.Stackable && held {
		return 0
	}
	return 1
}

// slotsFit reports whether the server has room for ground item it in the bot's
// inventory: it needs no slot, or the room is not checked (roomChecked), or the
// bot holds fewer items than its inventory limit. After a pickup refused for
// want of a slot (Refused), no item needing one fits until the bot holds fewer
// items than it did then. Within view.BagFull of the limit only an item the bot has
// a use for takes a slot (wantsSlot), so the last places stay for gear,
// materials and the scrolls it keeps (#1560). With the limit unknown only that
// refusal counts.
func (l *Loot) slotsFit(it GroundItem) bool {
	if l.slotsNeeded(it) == 0 {
		return true
	}
	n, q := len(l.w.Inventory.Items), &l.q
	if q.full > 0 && n < q.full {
		q.full = 0
	}
	if q.full > 0 {
		return false
	}
	lim := l.w.Self.InvLimit
	if lim <= 0 || !l.roomChecked() {
		return true
	}
	return !view.BagFull(l.w) || n < int(lim) && l.wantsSlot(it)
}

// wantsSlot reports whether ground item it is worth one of the last places of
// the bag (slotsFit): what the bot keeps (a recipe scroll of a sale, a project
// or a workshop), a valuable, what its party's keeper takes, an ingredient of
// its project or an item the market asks for (wantedMore, #1555), a piece of
// gear, a weapon or armor of any kind (a magic book, a fishing rod) or a
// crafting material (TravelMap.Gear, TravelMap.Equipment, TravelMap.CraftItems,
// #1562). The cheap kinds are left: a recipe scroll nobody wants, a spellbook,
// a key, a life stone, which the town visit sells once a merchant is within
// Shop.Reach; until
// then the rule decides what is lost.
func (l *Loot) wantsSlot(it GroundItem) bool {
	held := Item{TemplateID: it.TemplateID, Count: it.Count}
	if l.wantedMore(it) || l.keeps(held) || l.hooks.Valuable != nil && l.hooks.Valuable(held) {
		return true
	}
	t := l.cfg.Travel
	if t == nil || l.isScroll(it.TemplateID) {
		return false
	}
	_, gear := t.Gear()[it.TemplateID]
	return gear || t.Equipment()[it.TemplateID] || t.CraftItems()[it.TemplateID]
}

// Refused handles a SystemMessage id: a refused pickup for want of a slot
// (message 129) gives the item clicked up at once, and pickups needing a slot
// wait until one frees (slotsFit). Off: nothing.
func (l *Loot) Refused(id int32, _ time.Time) {
	if l == nil || id != msgSlotsFull {
		return
	}
	q := &l.q
	q.full = max(len(l.w.Inventory.Items), 1)
	if !q.clicked.IsZero() {
		q.skip()
	}
}

// Failed handles an ActionFailed at now. The server answers every pickup click
// with one (network/pickup.go), but only a click within its pick-up range it
// runs at once is answered after the pickup ran:
//   - a click from farther starts a walk, answered first, and the pickup runs
//     at the item, answered there (walkOrForwardPickup, network/targeting.go);
//   - a click during the pickup lock (pickupLock), the bot's own cast or swing
//     (livePickupBlockedDeferrable, network/pickup.go) or its stand-up
//     (inPostureTransition, network/targeting.go, 2.5 s: storeStandSettle
//     covers it) is deferred: answered at once, run once the hold ends. The
//     server keeps one deferred pickup, so retiring the item would make the
//     next click replace it, and so on through the hold.
//
// So with the answer to a click on the head item pending (Sent: no other
// action since, whose refusal the ActionFailed may be), the bot within
// pickupStand of the item and the click not held, the item leaves the queue at
// once (#686): taken, a GetItem follows; refused (the item locked to another,
// claimed, an open trade, no slot), the bot no longer waits Loot.Timeout for
// it. It counts no miss (lootMisses): a refusal holds the loot rule no longer,
// and the item, out of the queue and the ground record, is clicked again only
// once it is seen anew. Otherwise the lootRetry re-click and Loot.Timeout
// stand. Off: nothing.
func (l *Loot) Failed(now time.Time) {
	if l == nil {
		return
	}
	q := &l.q
	if !q.pending || len(q.items) == 0 {
		return
	}
	if it, ok := l.w.Ground[q.items[0]]; ok && !within3(l.w.Self.Position(now), it.Pos, pickupStand) {
		// The walk's answer: the pickup's own follows at the item.
		return
	}
	q.pending = false
	if l.pickupHeld(q.clicked) {
		return
	}
	q.skip()
}

// pickupHeld reports whether the server defers a pickup click the bot sent at
// t rather than run it (Failed): within pickupLock of its last pickup, during
// its own cast or swing, or within storeStandSettle of its stand-up.
func (l *Loot) pickupHeld(t time.Time) bool {
	s := &l.w.Self
	if d := t.Sub(l.q.picked); d >= 0 && d < pickupLock {
		return true
	}
	var stood time.Time
	if l.stood != nil {
		stood = l.stood()
	}
	return s.Casting(t) || s.Swinging(t) || t.Sub(stood) < storeStandSettle
}

// within3 reports whether p lies within rng of at in 3D.
func within3(p, at botclient.Point, rng float64) bool {
	return math.Hypot(math.Sqrt(float64(dist2(p, at))), float64(p.Z-at.Z)) <= rng
}
