package loot

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// groundScan queues the recorded ground items (groundSeen) whose grace is
// over and that lie within the loot radius, those the policy takes
// (groundTakes) in the order their grace ended; the others leave the record.
// One out of the radius stays recorded while it is in sight.
func (l *Loot) groundScan(now time.Time) {
	p, w, q := &l.p.Loot, l.w, &l.q
	if len(q.ground) == 0 || !p.Pickup || l.leavesLoot() || now.Before(q.pauseUntil) {
		return
	}
	var due []int32
	from, r := w.Self.Position(now), int64(p.Radius)
	for id, at := range q.ground {
		it, ok := w.Ground[id]
		switch {
		case !ok:
			delete(q.ground, id)
		case now.Before(at) || dist2(from, it.Pos) > r*r:
		case it.TemplateID == adenaID && now.Before(l.visit.restUntil) && !q.mates[id]:
		default:
			due = append(due, id)
		}
	}
	slices.SortFunc(due, func(x, y int32) int {
		if c := q.ground[x].Compare(q.ground[y]); c != 0 {
			return c
		}
		return cmp.Compare(x, y)
	})
	// A set, not a search of the queue for each due item: a pile's items fall
	// due together, tens of thousands of them (#1717). Each is due once.
	var queued map[int32]bool
	if len(due) > 0 {
		queued = make(map[int32]bool, len(q.items))
		for _, id := range q.items {
			queued[id] = true
		}
	}
	for _, id := range due {
		delete(q.ground, id)
		if !queued[id] && l.groundTakes(w.Ground[id]) {
			l.enqueue(w.Ground[id], id)
			l.note(w.Ground[id], evQueued)
		}
	}
}

// groundTakes reports whether the policy takes ground item it, which the bot
// did not fight for (LootPolicy.Ground): never its Junk, and always an item a
// party mate dropped (mateDropped), whatever the policy. GroundFit takes a
// piece that beats what the bot wears only while its bag lacks the pieces to
// fill that jewelry slot (Hooks.BeatsWorn). A party's workshop takes every
// crafting item (Hooks.KeeperTakes, #1008).
func (l *Loot) groundTakes(it GroundItem) bool {
	p := &l.p.Loot
	if slices.Contains(p.Junk, it.TemplateID) {
		return false
	}
	if l.keeperTakes(it) || l.q.mates[it.ObjectID] {
		return true
	}
	switch p.Ground {
	case botclient.GroundAny:
		return true
	case botclient.GroundFit:
		if l.keeps(Item{TemplateID: it.TemplateID, Count: it.Count}) {
			return true
		}
		return l.hooks.BeatsWorn != nil && l.hooks.BeatsWorn(it.TemplateID)
	}
	return false
}

// leftMateDrop logs, once per item and reason, why the bot leaves ground item
// id, a party mate's drop, where it lies; it logs nothing for any other item,
// which the bot never promised to take.
func (l *Loot) leftMateDrop(id int32, why string) {
	q := &l.q
	if !q.mates[id] || q.told[id] == why {
		return
	}
	if q.told == nil {
		q.told = make(map[int32]string)
	}
	q.told[id] = why
	it := l.w.Ground[id]
	l.log.Info("loot: a party mate's drop left on the ground", "item", it.TemplateID, "count", it.Count, "why", why)
}

// leftMateDropUnfit is leftMateDrop for an item nextLoot gave up for its
// weight or for want of a slot (Fits); the keeper's fit logs the crafting
// item it refuses itself.
func (l *Loot) leftMateDropUnfit(id int32) {
	it := l.w.Ground[id]
	switch {
	case !l.slotsFit(it):
		l.leftMateDrop(id, "no free inventory slot")
	case !l.Fits(it):
		l.leftMateDrop(id, "its weight would take the load past the cap")
	}
}

// StayLeavesMateDrops logs, once per item, the party mates' drops in sight
// whose grace is over, or that the bot queued before the order, while it is
// ordered to stay, which keeps its loot rule from running. It reads the ground
// record and the queue and queues nothing. Off: nothing.
func (l *Loot) StayLeavesMateDrops(now time.Time) {
	if l == nil {
		return
	}
	q := &l.q
	if len(q.mates) == 0 {
		return
	}
	for _, id := range slices.Sorted(maps.Keys(q.mates)) {
		at, due := q.ground[id]
		if (due && !now.Before(at)) || slices.Contains(q.items, id) {
			if _, ok := l.w.Ground[id]; ok {
				l.leftMateDrop(id, "the bot is ordered to stay")
			}
		}
	}
}

// Queued reports whether a queued item is still waiting at now: combat's
// Hooks.LootQueued, which hands the turn of rule "attacked" to the loot rule
// while it is. Off: no.
func (l *Loot) Queued(now time.Time) bool { return l != nil && l.nextLoot(now) != 0 }

// passOver gives up the item at the head of the queue for another bot's claim
// on it: requeuePassed queues it again once that claim ends.
func (l *Loot) passOver(id int32) {
	q := &l.q
	if q.passed == nil {
		q.passed = make(map[int32]bool)
	}
	q.passed[id] = q.own[id]
	q.skip()
}

// requeuePassed queues again, in object id order, the items passed over
// (passOver) on which no other bot's claim runs at now: it lapsed or was given
// back. While one runs the item is not tried, so it comes back at most once
// per claim that ends. One outside the loot radius waits, and one that is no
// drop of a creature the bot fought must still be one the policy takes
// (groundTakes). Those gone from the ground are forgotten, which bounds the
// set by what lies in sight.
func (l *Loot) requeuePassed(now time.Time) {
	p, w, q := &l.p.Loot, l.w, &l.q
	if len(q.passed) == 0 {
		return
	}
	from, r := w.Self.Position(now), int64(p.Radius)
	for _, id := range slices.Sorted(maps.Keys(q.passed)) {
		it, ok := w.Ground[id]
		if !ok {
			delete(q.passed, id)
			continue
		}
		if l.leavesLoot() || dist2(from, it.Pos) > r*r || l.cfg.Ground.HeldByOther(id, w.Self.ObjectID, now) {
			continue
		}
		own := q.passed[id]
		delete(q.passed, id)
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

// nextLoot is the queued item to pick up at now, 0 for none: the head of the
// queue, after the ground items due (groundScan), giving up the ones too heavy
// to carry or with no slot for them (Fits). One another bot of the process is
// after (GroundClaims) is passed over until that bot's claim ends (passOver,
// requeuePassed). A ground item that would take the weight the supplies still
// need (groundLeavesSupplies) goes back to the ground record (groundSeen), so
// a scan after the supplies are bought takes it; so does one while a loot
// stall pauses ground items (groundPaused), so the first scan after the pause
// takes it (#686). A crafting item the bot leaves for its party's workshop is
// set aside (Hooks.KeptForKeeper), and one too heavy for the workshop given up
// to the party (Hooks.KeeperFits, #1008). The bot claims the item it returns
// and gives back the one it held before.
func (l *Loot) nextLoot(now time.Time) int32 {
	l.groundScan(now)
	if l.hooks.RequeueKept != nil {
		l.hooks.RequeueKept(now)
	}
	l.requeuePassed(now)
	l.requeueAside(now)
	l.pileStep(now)
	q, self := &l.q, l.w.Self.ObjectID
	var scan pileScan
	for skipped := 0; ; skipped++ {
		id := q.next(l.w.Ground, l.p.Loot.Timeout, now, l.clockFrom)
		if id != 0 {
			id = l.pileHead(id, now, &scan)
		}
		for _, gone := range q.expired {
			l.note(GroundItem{ObjectID: gone}, evTimedOut)
		}
		q.expired = q.expired[:0]
		if id != 0 && l.hooks.KeptForKeeper != nil && l.hooks.KeptForKeeper(id, now) {
			if l.hooks.KeepForKeeper != nil {
				l.hooks.KeepForKeeper(id, q.own[id])
			}
			q.skip()
			continue
		}
		if id != 0 && !q.own[id] && !l.groundLeavesSupplies(l.w.Ground[id]) {
			l.leftMateDrop(id, "its weight would leave no room for the supplies the bot lacks")
			q.skip()
			l.groundSeen(id, now, lootGrace)
			continue
		}
		if id != 0 && q.groundPaused(id, now) {
			q.skip()
			l.groundSeen(id, now, 0)
			continue
		}
		if id != 0 {
			kept := l.keeperFits(id, now)
			if !kept || !l.Fits(l.w.Ground[id]) {
				if kept { // the party's fit logs the item it refuses itself
					l.leftMateDropUnfit(id)
				}
				q.skip()
				continue
			}
		}
		if id != 0 && !l.cfg.Ground.Claim(id, self, now) {
			l.passOver(id)
			continue
		}
		if q.claimed != id {
			l.cfg.Ground.Release(q.claimed, self)
			q.claimed = id
		}
		if skipped >= longSkips {
			l.log.Info("loot: a long decision", "skipped", skipped, "queued", len(q.items), "looked", scan.looked)
		}
		return id
	}
}

// Fits reports whether picking up ground item it keeps the load under
// Loot.StopAbove percent of the weight limit and, whatever the persona sets,
// under the limit itself: the server's pickup never checks weight
// (network/pickup.go) and from the limit the bot cannot move (#488). Its
// weight is its count times its template's (TravelMap.Weights); with the
// weights known, adena and an item that weighs nothing always fit, and one the
// table lacks weighs an unknown amount and never does. With no weights known,
// it counts as nothing and the load alone must be under the caps. Whatever the
// weight, it must have a slot (slotsFit, #528). Off: no.
func (l *Loot) Fits(it GroundItem) bool {
	if l == nil {
		return false
	}
	s, pct := &l.w.Self, l.p.Loot.StopAbove
	if !l.slotsFit(it) {
		return false
	}
	if s.MaxLoad <= 0 {
		return true
	}
	var w int64
	if weights := l.weights(); len(weights) > 0 {
		unit, ok := weights[it.TemplateID]
		if !ok && it.TemplateID != adenaID {
			return false
		}
		if w = int64(unit) * int64(max(it.Count, 1)); w == 0 {
			return true
		}
	}
	load := int64(s.Load) + w
	return load < int64(s.MaxLoad) && (pct <= 0 || load*100 < int64(s.MaxLoad)*int64(pct))
}

// weights are the item weights of the travel map, none without one.
func (l *Loot) weights() map[int32]int32 {
	if t := l.cfg.Travel; t != nil {
		return t.Weights()
	}
	return nil
}

// groundLeavesSupplies reports whether picking up ground item it, which the
// bot did not fight for, still leaves room under Supply.BuyLoad percent of the
// weight limit for the supplies it lacks (the use meter's Short), so the next
// shop visit can buy them (#573): ground gear in a littered town filled the bag
// up to Loot.StopAbove, past BuyLoad, and the restock bought no scrolls. An
// item the bot keeps (its supplies among them) and a bot that lacks no supply
// take the item as Fits allows; so does one whose BuyLoad, weight limit or
// item weights are unknown, and one whose persona sets no Loot.StopAbove: no
// loot weight cap, this one among them.
func (l *Loot) groundLeavesSupplies(it GroundItem) bool {
	if l.p.Loot.StopAbove <= 0 || l.keeps(Item{TemplateID: it.TemplateID, Count: it.Count}) {
		return true
	}
	short, ok := l.meter.Short()
	if !ok || short == 0 {
		return true
	}
	s := &l.w.Self
	w := int64(l.weights()[it.TemplateID]) * int64(max(it.Count, 1))
	return (int64(s.Load)+w+short)*100 <= int64(s.MaxLoad)*int64(l.p.Supply.BuyLoad)
}

// keeps reports whether the bot keeps carried item it rather than sell it:
// the shop's answer, or without one the keep that needs no shop (Hooks.Keeps).
func (l *Loot) keeps(it Item) bool {
	if l.hooks.Keeps != nil {
		return l.hooks.Keeps(it)
	}
	id, p := it.TemplateID, l.p
	switch {
	case id == adenaID || id == scrollOfEscape || slices.Contains(p.Shop.Keep, id) || slices.Contains(p.Potions, id) ||
		slices.Contains(p.Shots, id):
		return true
	case slices.ContainsFunc(p.Shop.Restock, func(r botclient.Restock) bool { return r.Item == id }):
		return true
	case view.IsShadow(l.cfg.Travel, id) || view.KeepsRecovery(l.w, p, id) || view.KeepsPvPItem(l.w, p, id) || l.shots.Keeps(id):
		return true
	case slices.ContainsFunc(l.meter.Supplies(), func(s usemeter.Supply) bool { return s.Item == id }):
		return true
	case l.keepsForKit(id):
		return true
	}
	return view.Hold(l.w, p, it).Keep
}

// keepsForKit reports whether template id is a consumable the bot's build lives
// on, which the shop would keep (shop's uses and inKeepSet): the arrows of the
// bow it wields, the reagent of a skill of its kit it knows (the life of a
// summon included) and the build's buff potion. Enchant scrolls, books, dyes and
// the other keeps of the shop's tables stay out: they need its state.
func (l *Loot) keepsForKit(id int32) bool {
	if id == 0 {
		return false
	}
	build := l.build()
	if id == view.GearClass(build).BuffPotion {
		return true
	}
	if t := l.cfg.Travel; t != nil {
		for _, it := range l.w.Inventory.Items {
			if arrow, ok := t.ArrowsOf(it.TemplateID); it.Equipped && ok && arrow == id {
				return true
			}
		}
		k := build.Kit
		skills := []int32{k.Relax, k.Flee}
		for _, st := range k.Rotation {
			skills = append(skills, st.Skill)
		}
		for _, bf := range k.Buffs {
			skills = append(skills, bf.Skill)
		}
		for _, h := range k.Heals {
			skills = append(skills, h.Skill)
		}
		for _, tg := range k.Toggles {
			skills = append(skills, tg.Skill)
		}
		for _, sk := range skills {
			if s, ok := l.w.Skills[sk]; ok {
				if r := t.ReagentOf(sk, s.Level); r.Count() > 0 && r.Item() == id {
					return true
				}
			}
		}
		for _, sk := range slices.Concat(k.Summons, k.Corpse.Summons) {
			if slices.ContainsFunc(l.servitor.Life(sk), func(r servitor.Reagent) bool { return r.Item == id }) {
				return true
			}
		}
	}
	return false
}

// build is the kernel's build fact, the zero build without one.
func (l *Loot) build() facts.Build {
	if l.buildFn == nil {
		return facts.Build{}
	}
	return l.buildFn()
}

// keeperTakes reports whether the party's keeper takes ground item it
// (Hooks.KeeperTakes).
func (l *Loot) keeperTakes(it GroundItem) bool {
	return l.hooks.KeeperTakes != nil && l.hooks.KeeperTakes(it)
}

// keeperFits reports whether the bot may pick up ground item id as far as the
// party's keeper is concerned (Hooks.KeeperFits).
func (l *Loot) keeperFits(id int32, now time.Time) bool {
	return l.hooks.KeeperFits == nil || l.hooks.KeeperFits(id, now)
}
