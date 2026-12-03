package botclient

import (
	"maps"
	"slices"
	"time"
)

// A workshop's crafting loot in its party (#1008, owner decision
// 2026-12-02, D27): a party that seats a workshop is formed finders keepers
// (Command.Keepers), and the workshop collects every crafting-related drop:
// every recipe scroll and every ingredient of a recipe (craftLoot). While
// it is in a finders keepers party the workshop holds a keeper lease on the
// process's GroundClaims (keeperTick). A bot mate of that party leaves those
// drops on the ground (keptForKeeper) and the keeper picks them up, by its
// own kills and its mates' (lootable) and as ground items (groundTakes).
// One that would take the keeper past the half-speed band (loadFits) it
// gives up (GroundClaims.leave), and its mates pick that one up as before;
// every other drop keeps the party's normal loot. What a member gained of
// those items while the keeper was its mate (a spoiler's sweep, an item it
// picked up before the keeper came in range, one the keeper gave up) it
// hands to the workshop by one trade, price 0, when the party ends or the
// workshop leaves it (rule "craftgive").
//
// Pacing: at most craftGiveTries trade requests a hand-over, each sent
// within inviteArrive of the keeper and its answer bounded by the server's
// request expiry (tradeRequestTimeout), the whole hand-over by
// craftGiveWait; one add a row and one confirm a side (the frame pacer).
// The server has no trade flood gate (network/floodprotector.go).

const (
	// craftGiveWait bounds a member's hand-over from the party's end: its
	// walk to the keeper, its requests and the trade.
	craftGiveWait = 2 * time.Minute
	// craftGiveTries is how many trade requests a hand-over sends.
	craftGiveTries = 2
)

// craftLoot is the bot's part in its party's crafting loot, as a member
// that leaves it for its keeper and hands it over. The brain goroutine
// owns it; the keeper leases are GroundClaims.mu's.
type craftLoot struct {
	// items are the crafting-related templates (craftItem), built once
	// from the travel map's recipes.
	items map[int32]bool
	// keeping is set while the bot holds a keeper lease.
	keeping bool
	// keeper is the workshop mate the bot leaves crafting drops for, 0 for
	// none, at where it was last seen; base is what the bot held of the
	// crafting items when it met it.
	keeper int32
	at     Point
	base   map[int32]int32
	// kept are the queued items the bot left for the keeper, and whether
	// each was a drop of a creature it fought (lootQueue.own).
	kept map[int32]bool
	// to is the keeper the bot hands owed to, 0 for none, at its last
	// seen place at, until until; sent is when its pending trade request
	// went out, tries how many went out.
	to    int32
	owed  map[int32]int32
	until time.Time
	sent  time.Time
	tries int
}

// craftItem reports whether template t is crafting-related: a recipe's
// scroll or one of its ingredients. A product that is no other recipe's
// ingredient is not.
func (b *Brain) craftItem(t int32) bool {
	c := &b.ploot
	if c.items == nil {
		c.items = make(map[int32]bool)
		if m := b.cfg.Travel; m != nil {
			for _, r := range m.recipes {
				c.items[r.ScrollID] = true
				for _, g := range r.Materials {
					c.items[g.ItemID] = true
				}
			}
		}
	}
	return t != 0 && c.items[t]
}

// keepsCraft reports whether the bot is a keeper: a workshop in a finders
// keepers party.
func (b *Brain) keepsCraft() bool {
	pt := &b.world.Party
	return b.workshops() && pt.In() && pt.Loot == partyLootFindersKeepers
}

// keeperTick renews a keeper's lease and finds a member's keeper: the first
// mate of its finders keepers party, by object id, that holds one. A
// member whose keeper left the party, or whose party ended, owes it what
// it gained of the crafting items since it met it (craftOwed).
func (b *Brain) keeperTick(now time.Time) {
	g, c, self := b.cfg.Ground, &b.ploot, b.world.Self.ObjectID
	if b.keepsCraft() {
		g.keep(self, now)
		c.keeping, c.keeper, c.base = true, 0, nil
		return
	}
	if g == nil {
		return
	}
	if c.keeping {
		g.unkeep(self)
		c.keeping = false
	}
	pt := &b.world.Party
	var keeper int32
	if pt.In() && pt.Loot == partyLootFindersKeepers {
		for _, id := range slices.Sorted(maps.Keys(pt.Members)) {
			if g.keeper(id, now) {
				keeper = id
				break
			}
		}
	}
	if keeper != 0 {
		if c.keeper != keeper {
			c.keeper, c.base = keeper, b.craftHeld()
			b.log.Info("party loot: leaving crafting drops for the workshop", "workshop", keeper)
		}
		if o := b.world.Objects[keeper]; o != nil {
			c.at = o.Position(now)
		} else if m := pt.Members[keeper]; m != nil && !m.PosAt.IsZero() {
			c.at = m.Pos
		}
		return
	}
	if c.keeper == 0 {
		return
	}
	owed := b.craftOwed()
	if len(owed) > 0 && c.to != 0 {
		b.log.Info("party loot: a hand-over runs, crafting items owed to the earlier workshop stay", "workshop", c.keeper, "items", len(owed))
	}
	if len(owed) > 0 && c.to == 0 {
		c.to, c.owed, c.until, c.sent, c.tries = c.keeper, owed, now.Add(craftGiveWait), time.Time{}, 0
		g.give(self, c.to, c.until)
		b.log.Info("party loot: handing crafting items to the workshop", "workshop", c.to, "items", len(owed))
	}
	c.keeper, c.base = 0, nil
}

// craftHeld is what the bot carries of each crafting item, but for its own
// supplies: the shots of every grade (shotTable) and its trip targets
// (supplyTargets), which a restock adds to while it is in the party and it
// spends itself.
func (b *Brain) craftHeld() map[int32]int32 {
	own := make(map[int32]bool)
	for _, s := range b.supplyTargets() {
		own[s.item] = true
	}
	shots := b.shotTable()
	held := make(map[int32]int32)
	for _, it := range b.world.Inventory.Items {
		t := it.TemplateID
		if _, shot := shots[t]; it.Equipped || shot || own[t] || !b.craftItem(t) {
			continue
		}
		held[t] += it.Count
	}
	return held
}

// craftOwed is what the bot holds of each crafting item past what it held
// when it met its keeper.
func (b *Brain) craftOwed() map[int32]int32 {
	var owed map[int32]int32
	for t, n := range b.craftHeld() {
		if n -= b.ploot.base[t]; n > 0 {
			if owed == nil {
				owed = make(map[int32]int32)
			}
			owed[t] = n
		}
	}
	return owed
}

// keptForKeeper reports whether the bot leaves ground item id for its
// keeper at now: a crafting item its keeper mate did not give up, while
// that mate is in sight, alive and within the bot's loot radius of the
// item. A keeper that is dead, away or out of sight does not leave it to
// decay: the bot picks it up and hands it over later (craftOwed).
func (b *Brain) keptForKeeper(id int32, now time.Time) bool {
	c := &b.ploot
	if c.keeper == 0 || b.world.Party.Members[c.keeper] == nil {
		return false
	}
	it, ok := b.world.Ground[id]
	if !ok || !b.craftItem(it.TemplateID) || b.cfg.Ground.left(id, now) {
		return false
	}
	o := b.world.Objects[c.keeper]
	if o == nil || o.Dead {
		return false
	}
	r := int64(b.persona.Loot.Radius)
	return dist2(o.Position(now), it.Pos) <= r*r
}

// keepForKeeper sets the head of the loot queue aside for the keeper:
// requeueKept puts it back once the keeper gives it up or leaves.
func (b *Brain) keepForKeeper(id int32) {
	l, c := &b.loot, &b.ploot
	if c.kept == nil {
		c.kept = make(map[int32]bool)
	}
	c.kept[id] = l.own[id]
	l.skip()
}

// requeueKept queues again the items set aside for the keeper that the
// bot no longer leaves (keptForKeeper) and forgets those gone from the
// ground, which bounds them by what lies in sight.
func (b *Brain) requeueKept(now time.Time) {
	l, c := &b.loot, &b.ploot
	for _, id := range slices.Sorted(maps.Keys(c.kept)) {
		if _, ok := b.world.Ground[id]; !ok {
			delete(c.kept, id)
			continue
		}
		if b.keptForKeeper(id, now) {
			continue
		}
		if c.kept[id] {
			if l.own == nil {
				l.own = make(map[int32]bool)
			}
			l.own[id] = true
		}
		delete(c.kept, id)
		if !slices.Contains(l.items, id) {
			l.items = append(l.items, id)
		}
	}
}

// keeperFits reports whether the bot may pick up ground item id: anything
// but a keeper's crafting item that it has no room for (lootFits) or that
// would take it past the half-speed band (loadFits), which it gives up for
// its mates (GroundClaims.leave).
func (b *Brain) keeperFits(id int32, now time.Time) bool {
	it, ok := b.world.Ground[id]
	if !ok || !b.keepsCraft() || !b.craftItem(it.TemplateID) ||
		b.lootFits(it) && b.loadFits(buyRow{Item: it.TemplateID, Count: max(it.Count, 1)}) {
		return true
	}
	if !b.cfg.Ground.left(id, now) {
		b.log.Info("party loot: a crafting drop too heavy, left for the party", "item", it.TemplateID, "count", it.Count)
	}
	b.cfg.Ground.leave(id, now)
	return false
}

// keeperTakes reports whether a keeper takes ground item it, which it did
// not fight for: every crafting item.
func (b *Brain) keeperTakes(it GroundItem) bool {
	return b.keepsCraft() && b.craftItem(it.TemplateID)
}

// ruleCraftGive is the member's hand-over of the crafting items it owes
// its keeper (craftOwed): it walks within inviteArrive of the keeper, sends
// a trade request and runs the trade (craftGiveStep). It holds the turn
// while it walks and while its request waits; craftGiveTries requests, or
// craftGiveWait, end it.
func (b *Brain) ruleCraftGive(now time.Time) (Action, bool) {
	c, w := &b.ploot, b.world
	if c.to == 0 {
		return Action{}, false
	}
	if !now.Before(c.until) {
		b.craftGiveOver("timed out")
		return Action{}, false
	}
	if len(b.craftGiveLeft()) == 0 {
		b.craftGiveOver("nothing left to hand")
		return Action{}, false
	}
	switch {
	case w.Trade.Open():
		return Action{}, w.Trade.PartnerID == c.to
	case !c.sent.IsZero():
		if now.Sub(c.sent) < tradeRequestTimeout {
			return Action{}, true
		}
		b.craftGiveFailed("no answer")
		return Action{}, c.to != 0
	case w.Self.InCombat:
		return Action{}, false
	}
	o, to := w.Objects[c.to], c.at
	seen := o != nil && o.Kind == KindPlayer
	if seen {
		to = o.Position(now)
		if dist2(w.Self.Position(now), to) <= int64(inviteArrive)*int64(inviteArrive) {
			return tradeRequestAction(c.to), true
		}
	}
	a, st := b.goTo(to, inviteArrive, walkPlace, now)
	switch {
	case st == walkWalking:
		return a, true
	case st == walkArrived && seen:
		return tradeRequestAction(c.to), true
	}
	b.craftGiveOver("the workshop out of sight")
	return Action{}, false
}

// craftGiveLeft is what the bot still owes its keeper: craftGiveOwed past
// what it carries.
func (b *Brain) craftGiveLeft() map[int32]int32 {
	left := make(map[int32]int32)
	for t, n := range b.ploot.owed {
		if n = min(n, b.carried(t)); n > 0 {
			left[t] = n
		}
	}
	return left
}

// craftGiveFailed ends a request or a trade that did not hand the items
// over: the next request follows while tries are left.
func (b *Brain) craftGiveFailed(why string) {
	c := &b.ploot
	c.sent = time.Time{}
	if c.tries >= craftGiveTries {
		b.craftGiveOver(why)
	}
}

// craftGiveOver ends the bot's hand-over for why.
func (b *Brain) craftGiveOver(why string) {
	c := &b.ploot
	if c.to == 0 {
		return
	}
	b.cfg.Ground.endGive(b.world.Self.ObjectID)
	b.log.Info("party loot: crafting hand-over over", "workshop", c.to, "why", why)
	c.to, c.owed, c.until, c.sent, c.tries = 0, nil, time.Time{}, time.Time{}, 0
}

// craftGiveSent records the giver's trade request to partner at now.
func (b *Brain) craftGiveSent(partner int32, now time.Time) {
	if c := &b.ploot; c.to != 0 && c.to == partner && c.sent.IsZero() {
		c.sent = now
		c.tries++
	}
}

// craftGiveEvent moves the giver's hand-over on with ev, before the world
// applies it: a settled trade with its keeper ends it, an unsettled one or
// a refusal of its request fails the request.
func (b *Brain) craftGiveEvent(ev Event) {
	c := &b.ploot
	if c.to == 0 || c.sent.IsZero() {
		return
	}
	switch e := ev.(type) {
	case SendTradeDone:
		if b.world.Trade.PartnerID != c.to {
			return
		}
		if !e.Success {
			b.craftGiveFailed("trade not settled")
			return
		}
		b.craftGiveOver("handed")
	case SystemMessage:
		if !b.world.Trade.Open() && tradeRequestRefusals[e.ID] {
			b.craftGiveFailed("request refused")
		}
	}
}

// craftGiveFrom reports whether partner is a member handing the keeper
// its crafting items: the keeper accepts its trade request.
func (b *Brain) craftGiveFrom(partner int32, now time.Time) bool {
	return b.workshops() && partner != 0 && b.cfg.Ground.giving(partner, now) == b.world.Self.ObjectID
}

// craftGiveTrade reports whether the open trade hands crafting items to a
// keeper, and whether the bot gives them.
func (b *Brain) craftGiveTrade(now time.Time) (giver, ok bool) {
	partner := b.world.Trade.PartnerID
	if c := &b.ploot; c.to != 0 && c.to == partner {
		return true, true
	}
	return false, b.craftGiveFrom(partner, now)
}

// craftGiveStep is the bot's next move in a crafting hand-over's trade.
// The giver adds what it owes (craftGiveLeft), a row an add once the last
// add is in, takes nothing, and confirms once its rows are in; the keeper
// offers nothing, takes crafting items only, and confirms after the giver
// did while they keep it under the half-speed band (loadFits). Each
// confirms only within range. Anything else, a timeout or a fight cancels
// the trade.
func (b *Brain) craftGiveStep(giver bool, now time.Time) Action {
	t, p := &b.world.Trade, &b.persona.Trade
	if (p.Timeout > 0 && now.Sub(t.At) >= p.Timeout) || b.world.Self.InCombat {
		return tradeCancelAction()
	}
	if !giver {
		if len(t.Own) > 0 {
			return tradeCancelAction()
		}
		rows := make([]buyRow, 0, len(t.Other))
		for _, it := range t.Other {
			if !b.craftItem(it.TemplateID) {
				return tradeCancelAction()
			}
			rows = append(rows, buyRow{Item: it.TemplateID, Count: it.Count})
		}
		if t.OwnOk || t.confirmed || !t.OtherOk || len(t.Other) == 0 || !b.inTradeRange(t.PartnerID, now) {
			return Action{}
		}
		if !b.loadFits(rows...) {
			return tradeCancelAction()
		}
		return tradeConfirmAction()
	}
	if len(t.Other) > 0 {
		return tradeCancelAction()
	}
	if t.OwnOk || t.confirmed {
		return Action{}
	}
	if t.added > len(t.Own) {
		return Action{} // the last add is not in yet
	}
	left := b.craftGiveLeft()
	for _, it := range t.Own {
		left[it.TemplateID] -= it.Count
	}
	for _, row := range t.Offerable {
		if n := min(left[row.TemplateID], row.Count); n > 0 && !slices.ContainsFunc(t.Own, func(o TradeItem) bool { return o.ObjectID == row.ObjectID }) {
			if t.OtherOk {
				return tradeCancelAction()
			}
			return addTradeItemAction(TradeItem{ObjectID: row.ObjectID, TemplateID: row.TemplateID, Count: n, SubCategory: row.SubCategory})
		}
	}
	if len(t.Own) == 0 {
		return tradeCancelAction()
	}
	if !b.inTradeRange(t.PartnerID, now) {
		return b.fareCloser(t.PartnerID, now)
	}
	return tradeConfirmAction()
}
