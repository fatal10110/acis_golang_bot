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
// workshop leaves it (rule "craftgive"). A hand-over that does not settle
// sets what it still owes aside (craftSetAside, #1020): no merchant, store,
// stash or valuables round takes it (keeps), and a later town visit hands it
// over by the market board, price 0 (postCraftHandover): the workshop claims
// it in its town spell and takes those rows by trade as it takes a recipe
// hand-over's scroll (handover.go).
//
// A demand party (DH6, docs/demand-hunts.md "Demand parties") routes its
// order's items the same way to the receiver its hunt names
// (PartyHunt.Receiver), a workshop or not: its leader, at the hunt spot,
// holds an order lease for the receiver on the hunt's items
// (GroundClaims.keepOrder, leaseOrder); the receiver keeps them as a keeper
// keeps its crafting items (keeperItem), and its mates leave them on the
// ground for it (keeperOf) and hand it what they gained of them when the
// party ends or the receiver leaves (recvTick, rule "craftgive"). A
// hand-over to a receiver that is no workshop that does not settle sets
// nothing aside: the member sells the items by its own customer sale
// (customersale.go), as the receiver would.
//
// Pacing: at most craftGiveTries trade requests a hand-over, each sent
// within inviteArrive of the keeper and its answer bounded by the server's
// request expiry (tradeRequestTimeout), the whole hand-over by
// craftGiveWait; one add a row and one confirm a side (the frame pacer).
// The board hand-over keeps handover.go's bounds: one trade request per
// claim, the board's post and claim TTLs, the workshop's handoverWait; at
// most craftAsidePosts posts, none past craftAsideWait.
// The server has no trade flood gate (network/floodprotector.go).

const (
	// craftGiveWait bounds a member's hand-over from the party's end: its
	// walk to the keeper, its requests and the trade.
	craftGiveWait = 2 * time.Minute
	// craftGiveTries is how many trade requests a hand-over sends.
	craftGiveTries = 2
	// craftAsideWait bounds how long a member keeps aside what a hand-over
	// that did not settle left owed (craftSetAside), from that end: a
	// workshop's hunt spell and town spell (WorkshopPersona, 30-60 and
	// 20-40 minutes), so one of its town spells falls within it. A board
	// hand-over of them that is live then runs on to the board's TTLs.
	craftAsideWait = 2 * time.Hour
	// craftAsidePosts is how many board hand-overs of them it posts.
	craftAsidePosts = 2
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
	// aside is what a hand-over that did not settle left owed to workshop
	// asideTo, 0 for none (#1020): kept from every sale, stash and
	// valuables round (keeps) until asideUntil, and past it while its board
	// hand-over is live (postCraftHandover); posts counts those posted.
	aside      map[int32]int32
	asideTo    int32
	asideUntil time.Time
	posts      int
	// orders are the order's items of the bot's own order lease (DH6): it
	// is its demand party's receiver; nil for none.
	orders []int32
	// recv is the receiver mate the bot leaves its order's items for
	// (DH6), 0 for none, at where it was last seen; recvItems are its
	// lease's items, recvBase what the bot held of them when it met it.
	recv      int32
	recvAt    Point
	recvItems []int32
	recvBase  map[int32]int32
	// toRecv is set while the hand-over to `to` is a receiver's that no
	// workshop's took in: its failure sets nothing aside.
	toRecv bool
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
// it gained of the crafting items since it met it (craftOwed). A demand
// party's leader renews its receiver's order lease (leaseOrder), the
// receiver reads it, and a member finds its receiver (recvTick, DH6).
func (b *Brain) keeperTick(now time.Time) {
	b.craftAsideTick(now)
	g, c, self := b.cfg.Ground, &b.ploot, b.world.Self.ObjectID
	b.leaseOrder(now)
	c.orders = g.OrderItems(self, now)
	if b.keepsCraft() {
		g.Keep(self, now)
		c.keeping, c.keeper, c.base = true, 0, nil
		b.recvTick(now)
		return
	}
	if g == nil {
		return
	}
	if c.keeping {
		g.Unkeep(self)
		c.keeping = false
	}
	b.craftKeeperTick(now)
	b.recvTick(now)
}

// craftKeeperTick finds a member's workshop keeper (keeperTick).
func (b *Brain) craftKeeperTick(now time.Time) {
	g, c, self := b.cfg.Ground, &b.ploot, b.world.Self.ObjectID
	pt := &b.world.Party
	var keeper int32
	if pt.In() && pt.Loot == partyLootFindersKeepers {
		for _, id := range slices.Sorted(maps.Keys(pt.Members)) {
			if g.Keeper(id, now) {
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
		c.to, c.owed, c.until, c.sent, c.tries, c.toRecv = c.keeper, owed, now.Add(craftGiveWait), time.Time{}, 0, false
		g.Give(self, c.to, slices.Sorted(maps.Keys(owed)), c.until)
		b.log.Info("party loot: handing crafting items to the workshop", "workshop", c.to, "items", len(owed))
	}
	c.keeper, c.base = 0, nil
}

// leaseOrder renews, for the demand party the bot leads at its hunt spot
// (huntHolds) with finders keepers loot, its receiver's order lease on the
// hunt's items (DH6, GroundClaims.keepOrder): the mates leave those for it.
func (b *Brain) leaseOrder(now time.Time) {
	h := b.partyHunt()
	if h == nil || len(h.Items) == 0 || b.world.Party.Loot != partyLootFindersKeepers || !b.huntHolds() {
		return
	}
	if recv := b.huntReceiver(); recv != 0 {
		b.cfg.Ground.KeepOrder(recv, h.Items, now)
	}
}

// recvTick finds a member's receiver: the mate of its finders keepers
// party, by object id, that holds an order lease (DH6), none for the
// receiver itself. A member whose receiver left the party, or whose party
// ended, owes it what it gained of the order's items since it met it: a
// hand-over to it, or, when the same mate's workshop hand-over runs, part
// of that one.
func (b *Brain) recvTick(now time.Time) {
	g, c, self, pt := b.cfg.Ground, &b.ploot, b.world.Self.ObjectID, &b.world.Party
	var recv int32
	var items []int32
	if len(c.orders) == 0 && pt.In() && pt.Loot == partyLootFindersKeepers {
		for _, id := range slices.Sorted(maps.Keys(pt.Members)) {
			if items = g.OrderItems(id, now); len(items) > 0 {
				recv = id
				break
			}
		}
	}
	if recv != 0 {
		if c.recv != recv {
			c.recv, c.recvBase = recv, b.heldOf(items)
			b.log.Info("party loot: leaving the order's items for the receiver", "receiver", recv, "items", len(items))
		}
		c.recvItems = items
		if o := b.world.Objects[recv]; o != nil {
			c.recvAt = o.Position(now)
		} else if m := pt.Members[recv]; m != nil && !m.PosAt.IsZero() {
			c.recvAt = m.Pos
		}
		return
	}
	if c.recv == 0 {
		return
	}
	var owed map[int32]int32
	for t, n := range b.heldOf(c.recvItems) {
		if n -= c.recvBase[t]; n > 0 {
			if owed == nil {
				owed = make(map[int32]int32)
			}
			owed[t] = n
		}
	}
	switch {
	case len(owed) == 0:
	case c.to == c.recv:
		for t, n := range owed {
			c.owed[t] = max(c.owed[t], n)
		}
		g.Give(self, c.to, slices.Sorted(maps.Keys(c.owed)), c.until)
	case c.to != 0:
		b.log.Info("party loot: a hand-over runs, the order's items owed to the receiver stay", "receiver", c.recv, "items", len(owed))
	default:
		c.to, c.at, c.owed, c.until, c.sent, c.tries, c.toRecv = c.recv, c.recvAt, owed, now.Add(craftGiveWait), time.Time{}, 0, true
		g.Give(self, c.to, slices.Sorted(maps.Keys(owed)), c.until)
		b.log.Info("party loot: handing the order's items to the receiver", "receiver", c.to, "items", len(owed))
	}
	c.recv, c.recvItems, c.recvBase = 0, nil, nil
}

// heldOf is what the bot carries of each of items, unequipped.
func (b *Brain) heldOf(items []int32) map[int32]int32 {
	held := make(map[int32]int32)
	for _, it := range b.world.Inventory.Items {
		if !it.Equipped && slices.Contains(items, it.TemplateID) {
			held[it.TemplateID] += it.Count
		}
	}
	return held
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
// keeper at now: an item its keeper mate (keeperOf: its receiver for an
// order's item, its workshop for a crafting one) did not give up, while
// that mate is in sight, alive and within the bot's loot radius of the
// item. A keeper that is dead, away or out of sight does not leave it to
// decay: the bot picks it up and hands it over later (craftOwed, recvTick).
func (b *Brain) keptForKeeper(id int32, now time.Time) bool {
	it, ok := b.world.Ground[id]
	if !ok {
		return false
	}
	k := b.keeperOf(it.TemplateID)
	if k == 0 || b.world.Party.Members[k] == nil || b.cfg.Ground.Left(id, now) {
		return false
	}
	o := b.world.Objects[k]
	if o == nil || o.Dead {
		return false
	}
	r := int64(b.persona.Loot.Radius)
	return dist2(o.Position(now), it.Pos) <= r*r
}

// keeperOf is the mate the bot leaves ground item template t for: its
// receiver for an item of its order (DH6), else its workshop keeper for a
// crafting item, 0 for none.
func (b *Brain) keeperOf(t int32) int32 {
	c := &b.ploot
	if c.recv != 0 && slices.Contains(c.recvItems, t) {
		return c.recv
	}
	if c.keeper != 0 && b.craftItem(t) {
		return c.keeper
	}
	return 0
}

// keeperItem reports whether the bot keeps template t for its party: a
// keeper's crafting item (keepsCraft) or an item of the order it receives
// (DH6, craftLoot.orders).
func (b *Brain) keeperItem(t int32) bool {
	return b.keepsCraft() && b.craftItem(t) || slices.Contains(b.ploot.orders, t)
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
// but a keeper's item (keeperItem) that it has no room for (lootFits) or that
// would take it past the half-speed band (loadFits), which it gives up for
// its mates (GroundClaims.leave).
func (b *Brain) keeperFits(id int32, now time.Time) bool {
	it, ok := b.world.Ground[id]
	if !ok || !b.keeperItem(it.TemplateID) ||
		b.lootFits(it) && b.loadFits(buyRow{Item: it.TemplateID, Count: max(it.Count, 1)}) {
		return true
	}
	if !b.cfg.Ground.Left(id, now) {
		b.log.Info("party loot: a crafting drop too heavy, left for the party", "item", it.TemplateID, "count", it.Count)
	}
	b.cfg.Ground.Leave(id, now)
	return false
}

// keeperTakes reports whether a keeper takes ground item it, which it did
// not fight for: every crafting item, and a receiver every item of its
// order (keeperItem).
func (b *Brain) keeperTakes(it GroundItem) bool {
	return b.keeperItem(it.TemplateID)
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
		step := stepWalk
		if !c.sent.IsZero() {
			step = stepRequest
		}
		b.giveUp(errandCraftGive, step, reasonTimeout, now)
		b.craftGiveOver("timed out", true, now)
		return Action{}, false
	}
	if len(b.craftGiveLeft()) == 0 {
		b.craftGiveOver("nothing left to hand", false, now)
		return Action{}, false
	}
	switch {
	case w.Trade.Open():
		return Action{}, w.Trade.PartnerID == c.to
	case !c.sent.IsZero():
		if now.Sub(c.sent) < tradeRequestTimeout {
			return Action{}, true
		}
		b.craftGiveFailed("no answer", reasonUnanswered, now)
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
	why := reasonUnreachable
	if st == walkArrived {
		why = reasonLost
	}
	b.giveUp(errandCraftGive, stepWalk, why, now)
	b.craftGiveOver("the workshop out of sight", true, now)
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
// over at now, for reason: the next request follows while tries are left.
func (b *Brain) craftGiveFailed(why string, reason giveUpReason, now time.Time) {
	c := &b.ploot
	c.sent = time.Time{}
	if c.tries >= craftGiveTries {
		b.giveUp(errandCraftGive, stepRequest, reason, now)
		b.craftGiveOver(why, true, now)
	}
}

// craftGiveOver ends the bot's hand-over for why at now; one that failed
// sets what it still owes aside for a later one (craftSetAside).
func (b *Brain) craftGiveOver(why string, failed bool, now time.Time) {
	c := &b.ploot
	if c.to == 0 {
		return
	}
	left := b.craftGiveLeft()
	switch {
	case failed && c.toRecv:
		b.log.Info("party loot: the order's items stay for the bot's own sale", "receiver", c.to, "items", len(left))
	case failed:
		b.craftSetAside(c.to, left, now)
	case c.toRecv:
		for _, t := range slices.Sorted(maps.Keys(left)) {
			b.log.Info("demand: item handed", "item", t, "count", left[t], "customer", c.to, "price", 0)
		}
	}
	b.cfg.Ground.EndGive(b.world.Self.ObjectID)
	b.log.Info("party loot: crafting hand-over over", "workshop", c.to, "why", why)
	c.to, c.owed, c.until, c.sent, c.tries, c.toRecv = 0, nil, time.Time{}, time.Time{}, 0, false
}

// craftGiveSent records the giver's trade request to partner at now.
func (b *Brain) craftGiveSent(partner int32, now time.Time) {
	if c := &b.ploot; c.to != 0 && c.to == partner && c.sent.IsZero() {
		c.sent = now
		c.tries++
	}
}

// craftGiveEvent moves the giver's hand-over on with ev, before the world
// applies it at now: a settled trade with its keeper ends it, an unsettled
// one or a refusal of its request fails the request.
func (b *Brain) craftGiveEvent(ev Event, now time.Time) {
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
			b.craftGiveFailed("trade not settled", reasonUnsettled, now)
			return
		}
		b.craftGiveOver("handed", false, now)
	case SystemMessage:
		if !b.world.Trade.Open() && tradeRequestRefusals[e.ID] {
			b.craftGiveFailed("request refused", reasonRefused, now)
		}
	}
}

// craftGiveFrom reports whether partner is a member handing the keeper
// its crafting items, or the receiver its order's items (DH6): the keeper
// accepts its trade request.
func (b *Brain) craftGiveFrom(partner int32, now time.Time) bool {
	return partner != 0 && b.cfg.Ground.Giving(partner, now) == b.world.Self.ObjectID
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
			if !b.craftItem(it.TemplateID) && !slices.Contains(b.cfg.Ground.GivingItems(t.PartnerID, now), it.TemplateID) {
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
	if a, ok := b.craftGiveAdd(b.craftGiveLeft()); ok {
		return a
	}
	if len(t.Own) == 0 {
		return tradeCancelAction()
	}
	if !b.inTradeRange(t.PartnerID, now) {
		return b.fareCloser(t.PartnerID, now)
	}
	return tradeConfirmAction()
}

// craftGiveAdd is a giver's next add of left, what it hands over by
// template, which it spends: none while its last add is not in yet, else
// the add of an offerable row its offer still lacks (a cancel once the
// partner confirmed: the server refuses an add then); ok false once it
// lacks nothing it could add.
func (b *Brain) craftGiveAdd(left map[int32]int32) (Action, bool) {
	t := &b.world.Trade
	if t.added > len(t.Own) {
		return Action{}, true
	}
	for _, it := range t.Own {
		left[it.TemplateID] -= it.Count
	}
	for _, row := range t.Offerable {
		if n := min(left[row.TemplateID], row.Count); n > 0 && !slices.ContainsFunc(t.Own, func(o TradeItem) bool { return o.ObjectID == row.ObjectID }) {
			if t.OtherOk {
				return tradeCancelAction(), true
			}
			return addTradeItemAction(TradeItem{ObjectID: row.ObjectID, TemplateID: row.TemplateID, Count: n, SubCategory: row.SubCategory}), true
		}
	}
	return Action{}, false
}

// craftSetAside keeps left, what a hand-over to workshop to that did not
// settle still owes it, aside from now until craftAsideWait (#1020): added
// to what the bot keeps aside for that workshop, in place of what it kept
// for another, whose items go back to the bot's own policy.
func (b *Brain) craftSetAside(to int32, left map[int32]int32, now time.Time) {
	if len(left) == 0 {
		return
	}
	c := &b.ploot
	if c.asideTo != to {
		if c.asideTo != 0 {
			b.log.Info("party loot: crafting items kept for an earlier workshop released", "workshop", c.asideTo, "items", len(c.aside))
		}
		c.aside, c.asideTo = make(map[int32]int32), to
	}
	for t, n := range left {
		c.aside[t] += n
	}
	c.asideUntil, c.posts = now.Add(craftAsideWait), 0
	b.log.Info("party loot: crafting items kept aside for a later hand-over", "workshop", to, "items", len(c.aside))
}

// craftAside reports whether the bot keeps template t aside for a later
// hand-over to a workshop: keeps holds it. The keep is by template, so
// units past what it owes stay kept with them, within the keep's bounds
// (craftAsideTick).
func (b *Brain) craftAside(t int32) bool {
	return b.ploot.aside[t] > 0
}

// craftAsideTick bounds what the bot keeps aside at now by what it carries,
// and ends the keep once nothing is left, or, while no board hand-over of it
// is live, past craftAsideWait or craftAsidePosts posts.
func (b *Brain) craftAsideTick(now time.Time) {
	c := &b.ploot
	if c.asideTo == 0 {
		return
	}
	for t, n := range c.aside {
		if n = min(n, b.carried(t)); n > 0 {
			c.aside[t] = n
		} else {
			delete(c.aside, t)
		}
	}
	switch {
	case len(c.aside) == 0:
		b.craftAsideEnd("nothing left")
	case b.hand.rows != nil:
		// Its board hand-over is live: the board's TTLs bound it.
	case !now.Before(c.asideUntil):
		b.giveUp(errandCraftHandover, stepPost, reasonTimeout, now)
		b.craftAsideEnd("timed out")
	case c.posts >= craftAsidePosts:
		b.giveUp(errandCraftHandover, stepPost, reasonTries, now)
		b.craftAsideEnd("posts spent")
	}
}

// craftAsideEnd ends the keep for why: what is left goes back to the bot's
// own policy.
func (b *Brain) craftAsideEnd(why string) {
	c := &b.ploot
	b.log.Info("party loot: crafting items no longer kept aside", "workshop", c.asideTo, "why", why, "items", len(c.aside))
	c.aside, c.asideTo, c.asideUntil, c.posts = nil, 0, time.Time{}, 0
}

// craftAsideDone takes rows, handed over by the board, off what the bot
// keeps aside.
func (b *Brain) craftAsideDone(rows []buyRow) {
	c := &b.ploot
	for _, r := range rows {
		if c.aside[r.Item] -= r.Count; c.aside[r.Item] <= 0 {
			delete(c.aside, r.Item)
		}
	}
	if c.asideTo != 0 && len(c.aside) == 0 {
		b.craftAsideEnd("handed")
	}
}

// postCraftHandover posts a board hand-over of what the bot keeps aside
// once per town visit (handoverRun.post), price 0, naming its workshop as
// the only claimant, and reports whether it did: the bot in a town of the
// board where that workshop has a listing (its town spell there), within
// craftAsideWait and craftAsidePosts. The rows are what it keeps aside and
// carries, by template.
func (b *Brain) postCraftHandover(now time.Time) bool {
	h, c := &b.hand, &b.ploot
	if !h.post || c.asideTo == 0 || c.posts >= craftAsidePosts || !now.Before(c.asideUntil) {
		return false
	}
	town, ok := b.boardTown(now)
	if !ok || !slices.ContainsFunc(b.readBoard(now).listings, func(l MarketListing) bool { return l.owner == c.asideTo && l.town == town }) {
		return false
	}
	var rows []buyRow
	for _, t := range slices.Sorted(maps.Keys(c.aside)) {
		if n := min(c.aside[t], b.carried(t)); n > 0 {
			rows = append(rows, buyRow{Item: t, Count: n})
		}
	}
	if len(rows) == 0 {
		return false
	}
	c.posts++
	id := b.cfg.Market.PostCraftHandover(b.world.Self.ObjectID, c.asideTo, town, rows, now)
	h.post, h.id, h.sent, h.failed, h.handed, h.sale, h.price, h.rows = false, id, time.Time{}, false, 0, 0, 0, rows
	b.cfg.log.Info("crafting hand-over posted", "id", id, "workshop", c.asideTo, "town", town, "rows", len(rows))
	return true
}

// craftAsideStands reports whether the bot's crafting hand-over e still
// stands on its side: it names the workshop the bot keeps the items aside
// for, and the bot carries every row.
func (b *Brain) craftAsideStands(e MarketHandover) bool {
	if c := &b.ploot; c.asideTo == 0 || !slices.Contains(e.crafters, c.asideTo) {
		return false
	}
	for _, r := range b.hand.rows {
		if b.carried(r.Item) < r.Count {
			return false
		}
	}
	return true
}

// takesCraft reports whether the workshop would claim a crafting
// hand-over of rows: crafting items only, which keep it under the
// half-speed band (loadFits).
func (b *Brain) takesCraft(rows []buyRow) bool {
	for _, r := range rows {
		if !b.craftItem(r.Item) {
			return false
		}
	}
	return b.loadFits(rows...)
}

// craftHandStep is the customer's next move in a crafting hand-over's
// trade: it adds its rows (craftGiveAdd), takes nothing, and confirms after
// the workshop did, within range.
func (b *Brain) craftHandStep(now time.Time) Action {
	t := &b.world.Trade
	if len(t.Other) > 0 {
		return tradeCancelAction()
	}
	if t.OwnOk || t.confirmed {
		return Action{}
	}
	left := make(map[int32]int32, len(b.hand.rows))
	for _, r := range b.hand.rows {
		left[r.Item] += r.Count
	}
	if a, ok := b.craftGiveAdd(left); ok {
		return a
	}
	if len(t.Own) == 0 {
		return tradeCancelAction()
	}
	if !t.OtherOk || !b.inTradeRange(t.PartnerID, now) {
		return Action{}
	}
	return tradeConfirmAction()
}

// craftTakeStep is the workshop's next move in a claimed crafting
// hand-over's trade: it offers nothing, takes no item or count past the
// claim's rows, and confirms once every row is in, within range, while
// they keep it under the half-speed band.
func (b *Brain) craftTakeStep(now time.Time) Action {
	t := &b.world.Trade
	if len(t.Own) > 0 {
		return tradeCancelAction()
	}
	need := make(map[int32]int32, len(b.hand.takes))
	for _, r := range b.hand.takes {
		need[r.Item] += r.Count
	}
	for _, it := range t.Other {
		if need[it.TemplateID] -= it.Count; need[it.TemplateID] < 0 {
			return tradeCancelAction()
		}
	}
	for _, n := range need {
		if n > 0 {
			return Action{}
		}
	}
	if t.OwnOk || t.confirmed || !b.inTradeRange(t.PartnerID, now) {
		return Action{}
	}
	if !b.loadFits(b.hand.takes...) {
		return tradeCancelAction()
	}
	return tradeConfirmAction()
}
