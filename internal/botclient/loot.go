package botclient

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// Loot timing. lootRetry and dropRetry bound how often the bot repeats a
// pickup click or a drop request the server left unanswered; the frame
// bucket and gateDrop (pacing.go) bound them as well.
const (
	// lootRetry is how long after a pickup click the bot, no longer on its
	// way, clicks the item again. Every click is answered by ActionFailed
	// whatever its outcome (the server's targeting.go and pickup.go), so
	// only the item leaving the ground tells a pickup worked.
	lootRetry = 3 * time.Second
	// lootFoughtFor is how long after its last blow exchanged with the bot,
	// or a party mate's last blow at it, a creature's drops count as the
	// bot's loot.
	lootFoughtFor = time.Minute
	// dropRetry is how long the bot waits before asking again to drop a
	// stack it already asked to drop: a refused drop answers a message or
	// nothing (the server's config_gates.go and inventory.go).
	dropRetry = 30 * time.Second
	// lootGrace is how long after the bot first sees a ground item it did
	// not fight for it leaves the item alone (LootPolicy.Ground). The server
	// locks a kill's drops to the killer and their party for 15 s
	// (regularLootProtection, data/manager/killrewards.go) and announces
	// neither the owner nor the lift, so an item the bot did not see fall
	// may still be locked; a player who dropped an item has as long to take
	// it back. A raid or grand boss's drops wait lootRaidGrace instead.
	lootGrace = 15 * time.Second
	// lootRaidGrace is lootGrace for the drops of a raid or grand boss
	// (TravelMap.raidBoss): the server locks those for 300 s
	// (raidLootProtection, data/manager/killrewards.go; Hostile.RaidBoss in
	// model/actor/npc/hostile.go). The wire names neither, so the dropper's
	// template tells them; an item that came into sight (SpawnItem) has no
	// dropper and waits lootGrace.
	lootRaidGrace = 300 * time.Second
)

// The NPC template types (npcs/*.xml) whose drops the server locks for
// lootRaidGrace.
const (
	npcTypeRaidBoss  = "RaidBoss"
	npcTypeGrandBoss = "GrandBoss"
)

// GroundLoot is which ground items the bot did not fight for it picks up
// (LootPolicy.Ground).
type GroundLoot uint8

const (
	// GroundNone takes only the drops of the creatures the bot fought.
	GroundNone GroundLoot = iota
	// GroundFit takes the items the bot would keep rather than sell
	// (Brain.keepsItem: adena, its potions, shots and arrows, its supplies
	// and keep set, what the persona's keep hook holds, such as the clan
	// crafter's materials) and the gear that beats what it wears
	// (Brain.beats).
	GroundFit
	// GroundAny takes any item: the farmer's loot.
	GroundAny
)

// partyLootFindersKeepers is the party loot rule under which the picker
// keeps what it picks up (party.go on the server).
const partyLootFindersKeepers = 0

// LootPolicy is what the bot picks up after a fight and what it drops when
// it carries too much (rule 8).
type LootPolicy struct {
	// Pickup queues the items dropped by the creatures the bot fought that
	// land within Radius of it, and picks them up one at a time, oldest
	// first, once no attacker is left. It gives up on an item Timeout after
	// its first click: another player's loot stays locked to them for a
	// while (the server's killrewards.go). False picks up nothing.
	Pickup  bool
	Radius  int32
	Timeout time.Duration
	// LeaveFindersKeepers leaves the loot alone while the bot is a member,
	// not the leader, of a finders keepers party. Off by default (owner
	// decision on #940): a member picks up under finders keepers too, and
	// GroundClaims keeps two bots of the process off one item.
	LeaveFindersKeepers bool
	// StopAbove is the weight percent (SelfState.Load of MaxLoad) a pickup
	// never brings the bot to: a queued item that would is given up, so a
	// bot whose load a town visit cannot shed (SupplyPolicy.ShedMin) stops
	// looting instead of walking at half speed. An item that weighs nothing
	// (adena) is always picked up; with no item weights known, nothing is
	// at or over it. 0 sets no cap: the server's pickup never checks weight
	// (network/pickup.go), and past 100 % the bot cannot move.
	StopAbove int
	// DropAbove is the weight percent at or over which the bot drops one
	// stack of Junk at a time where it stands; 0 drops nothing. Equipped
	// items are never dropped.
	DropAbove int
	Junk      []int32
	// Ground queues, besides the drops of the creatures the bot fought, the
	// other ground items in Radius the bot picks up (#435), lootGrace after
	// it first sees them: none, those that fit the bot, or any. Its own
	// drops and Junk are never taken. A party mate's drop is taken whatever
	// the policy, GroundNone's too (mateDropped).
	Ground GroundLoot
}

// defaultLootPolicy keeps the load under the server's half-speed band at
// 66.6 % (character_weight_penalty.go): no pickup takes it to 65 %, and
// Junk is dropped from there.
func defaultLootPolicy() LootPolicy {
	return LootPolicy{
		Pickup: true, Radius: 1000, Timeout: 15 * time.Second,
		StopAbove: 65, DropAbove: 65, Ground: GroundFit,
	}
}

// applyGround keeps the items on the ground in sight. A picked up item
// leaves with GetItem, and with the DeleteObject after it.
func (w *World) applyGround(ev Event) {
	if w.Ground == nil {
		w.Ground = make(map[int32]GroundItem)
	}
	switch e := ev.(type) {
	case SpawnItem:
		w.Ground[e.Item.ObjectID] = e.Item
	case DropItem:
		w.Ground[e.Item.ObjectID] = e.Item
	case GetItem:
		delete(w.Ground, e.ObjectID)
	}
}

// pickupAction clicks ground item id from origin, which picks it up, the
// server walking the character there first when it is out of reach.
func pickupAction(id int32, from Point) Action {
	return Action{kind: actPickup, payload: botwire.EncodeAction(id, from), object: id}
}

// dropAction drops the whole stack it at p.
func dropAction(it Item, p Point) Action {
	return Action{kind: actDrop, payload: botwire.EncodeRequestDropItem(it.ObjectID, it.Count, p), object: it.ObjectID}
}

// lootQueue is the bot's loot: the ground items it means to pick up and
// the creatures whose drops it takes. The brain goroutine owns it.
type lootQueue struct {
	// items are the queued ground item ids, oldest first.
	items []int32
	// started and clicked are the first and the last click on items[0],
	// zero before the first.
	started, clicked time.Time
	// pending is whether the server's answer to the last click on items[0]
	// is still due: no other action went out since, and no ActionFailed
	// answered it (lootFailed).
	pending bool
	// fought is when the bot last exchanged a blow with each creature.
	fought map[int32]time.Time
	// mateFought is when a party mate last hit, or cast at, each monster
	// (mateFought): the drops of those the server may reserve to the party.
	mateFought map[int32]time.Time
	// dropped is when the bot last asked to drop each carried stack.
	dropped map[int32]time.Time
	// stand is the stand point the bot walks to before it picks up item
	// standFor (0 for none).
	stand    Point
	standFor int32
	// ground are the ground items in sight the bot did not fight for, not
	// queued yet, and when each may be (lootGrace).
	ground map[int32]time.Time
	// mates are the ground items in sight a party mate dropped (lootEvent),
	// which groundTakes takes whatever the policy (#1275); told is why the
	// bot left each of them alone, logged once (leftMateDrop).
	mates map[int32]bool
	told  map[int32]string
	// claimed is the item the bot holds a GroundClaims claim on, 0 for none.
	claimed int32
	// passed are the items given up for another bot's claim (passOver), by
	// object id, each true for a drop of a creature the bot fought (own).
	passed map[int32]bool
	// own are the queued drops of creatures the bot fought (lootEvent), as
	// against the ground items groundScan queues.
	own map[int32]bool
	// misses counts the ground items given up in a row after clicks that
	// picked nothing up; from lootMisses, ground pickups pause until
	// pauseUntil or the bot's next pickup (#528).
	misses     int
	pauseUntil time.Time
	// full is how many items the bot held when the server refused a
	// pickup for want of a slot (lootRefused), 0 for none (slotsFit).
	full int
	// picked is when the bot last saw its own pickup (GetItem), which
	// starts the server's pickup lock (lootFailed).
	picked time.Time
}

// next drops the head items that left the ground or ran out of time and
// returns the first one left, 0 for none. One that ran out of time was
// clicked and never picked up (missed).
func (l *lootQueue) next(ground map[int32]GroundItem, timeout time.Duration, now time.Time) int32 {
	for len(l.items) > 0 {
		id := l.items[0]
		_, ok := ground[id]
		if ok && (l.started.IsZero() || now.Sub(l.started) < timeout) {
			return id
		}
		if ok {
			l.missed(id, now)
		}
		l.items = l.items[1:]
		delete(l.own, id)
		l.started, l.clicked, l.pending = time.Time{}, time.Time{}, false
	}
	return 0
}

// skip takes the item at the head of the queue out of it.
func (l *lootQueue) skip() {
	if len(l.items) > 0 {
		delete(l.own, l.items[0])
		l.items = l.items[1:]
	}
	l.started, l.clicked, l.standFor, l.pending = time.Time{}, time.Time{}, 0, false
}

// sent records a pickup or a drop that went out at now. Any other action
// leaves no click's answer pending: an ActionFailed after it may answer it
// (a refused cast or item use, lootFailed).
func (l *lootQueue) sent(a Action, now time.Time) {
	l.pending = false
	switch a.kind {
	case actPickup:
		if len(l.items) > 0 && l.items[0] == a.object {
			if l.started.IsZero() {
				l.started = now
			}
			l.clicked, l.pending = now, true
		}
	case actDrop:
		if l.dropped == nil {
			l.dropped = make(map[int32]time.Time)
		}
		maps.DeleteFunc(l.dropped, func(_ int32, t time.Time) bool { return now.Sub(t) >= dropRetry })
		l.dropped[a.object] = now
	}
}

// lootEvent keeps the loot queue: the creatures the bot exchanges blows
// with, and the drops of those it fought. A queued drop arms the reaction
// delay so the pickup follows the kill.
func (b *Brain) lootEvent(ev Event, now time.Time) {
	self := b.world.Self.ObjectID
	switch e := ev.(type) {
	case Attack:
		for _, h := range e.Hits {
			switch self {
			case e.AttackerID:
				b.fought(h.TargetID, now)
			case h.TargetID:
				b.fought(e.AttackerID, now)
			default:
				b.mateFought(e.AttackerID, h.TargetID, now)
			}
		}
	case MagicSkillUse:
		switch self {
		case e.CasterID:
			b.fought(e.TargetID, now)
		case e.TargetID:
			b.fought(e.CasterID, now)
		default:
			b.mateFought(e.CasterID, e.TargetID, now)
		}
	case SpawnItem:
		b.groundSeen(e.Item.ObjectID, now, lootGrace)
	case GetItem:
		b.loot.forget(e.ObjectID)
		b.cfg.Ground.drop(e.ObjectID)
		if e.PickerID == self {
			b.loot.misses, b.loot.pauseUntil, b.loot.picked = 0, time.Time{}, now
		}
	case DeleteObject:
		// The record forgets what World.Ground forgets (World.Apply), so it
		// stays bounded by what lies in sight, also for a member that
		// leaves the loot alone and never scans it (groundScan).
		b.loot.forget(e.ObjectID)
	case TeleportToLocation:
		if e.ObjectID == self && !e.Fast {
			clear(b.loot.ground)
			clear(b.loot.mates)
			clear(b.loot.told)
			clear(b.loot.passed)
		}
	case DropItem:
		if !b.lootable(e, now) {
			if e.DropperID != b.world.Self.ObjectID {
				b.mateDropped(e)
				b.groundSeen(e.Item.ObjectID, now, b.dropGrace(e.DropperID))
			}
			return
		}
		// Items gone from the ground leave the queue, which bounds it by
		// what lies in sight; the head stays for next to retire with its
		// clicks.
		l := &b.loot
		if len(l.items) > 0 {
			head := l.items[0]
			l.items = slices.DeleteFunc(l.items, func(id int32) bool {
				_, ok := b.world.Ground[id]
				return !ok && id != head
			})
		}
		if !slices.Contains(l.items, e.Item.ObjectID) {
			l.items = append(l.items, e.Item.ObjectID)
		}
		if l.own == nil {
			l.own = make(map[int32]bool)
		}
		maps.DeleteFunc(l.own, func(id int32, _ bool) bool { return !slices.Contains(l.items, id) })
		l.own[e.Item.ObjectID] = true
		if b.reactAt.IsZero() {
			b.reactAt = now.Add(b.reactDelay())
		}
	}
}

// fought records a blow between the bot and creature id at now. Only a
// creature the bot may fight counts: a heal or buff exchanged with a party
// member or a friendly player is no fight, so that player's dropped junk is
// never queued.
func (b *Brain) fought(id int32, now time.Time) {
	if id == 0 || id == b.world.Self.ObjectID {
		return
	}
	if _, mate := b.world.Party.Members[id]; mate {
		return
	}
	if o := b.world.object(id); o == nil || b.fightKind(id, o, now) == fightNone {
		return
	}
	l := &b.loot
	if l.fought == nil {
		l.fought = make(map[int32]time.Time)
	}
	maps.DeleteFunc(l.fought, func(_ int32, t time.Time) bool { return now.Sub(t) > lootFoughtFor })
	l.fought[id] = now
}

// mateFought records a hit or cast at now by party mate, or by a mate's
// summon (mateSummon), on target when target is a monster. The server gives
// a kill's drops to its top damage dealer, a summon's damage counting as its
// owner's, and any member of the dealer's party may pick them up
// (npcs_rewards.go CalculateRewards, inventory/service.go LootLocked); the
// wire names neither the dealer nor the drop's owner, so a monster a mate
// hit counts as the party's. One whose top dealer was outside the party
// answers the pickup with ActionFailed, which retires the item (lootFailed).
// A heal or buff on a mate is no hit: its target is no monster.
// lootFoughtFor bounds the record, like fought.
func (b *Brain) mateFought(mate, target int32, now time.Time) {
	if !(b.partyMate(mate) || b.mateSummon(mate)) || !b.world.monster(target) {
		return
	}
	l := &b.loot
	if l.mateFought == nil {
		l.mateFought = make(map[int32]time.Time)
	}
	maps.DeleteFunc(l.mateFought, func(_ int32, t time.Time) bool { return now.Sub(t) > lootFoughtFor })
	l.mateFought[target] = now
}

// mateSummon reports whether id is a summon of a party mate: the server
// shows another player's servitor or pet as an NPCInfo titled with its
// owner's character name (visibility.go summonInfoSnapshot), kept in
// pvp.owners, with no owner object id, so the mate is matched by name.
func (b *Brain) mateSummon(id int32) bool {
	name := b.pvp.owners[id]
	return name != "" && b.partyMateNamed(name)
}

// lootable reports whether the bot queues drop e: dropped by a creature it
// fought, or, while in a party, by a monster a mate hit (mateFought),
// within its loot radius, outside a finders keepers party it does not lead
// when the policy leaves those alone.
func (b *Brain) lootable(e DropItem, now time.Time) bool {
	p, w := &b.persona.Loot, b.world
	if !p.Pickup || e.DropperID == w.Self.ObjectID {
		return false
	}
	if !b.foughtFor(e.DropperID, now) {
		return false
	}
	if b.leavesLoot() {
		return false
	}
	r := int64(p.Radius)
	return dist2(w.Self.Position(now), e.Item.Pos) <= r*r
}

// foughtFor reports whether the drops of dropper count as the bot's loot at
// now: the bot exchanged a blow with it, or, while the bot is in a party, a
// mate hit it, within lootFoughtFor.
func (b *Brain) foughtFor(dropper int32, now time.Time) bool {
	if t, ok := b.loot.fought[dropper]; ok && now.Sub(t) <= lootFoughtFor {
		return true
	}
	t, ok := b.loot.mateFought[dropper]
	return ok && b.world.Party.In() && now.Sub(t) <= lootFoughtFor
}

// leavesLoot reports whether the policy leaves the loot alone: the bot is
// a member, not the leader, of a finders keepers party.
func (b *Brain) leavesLoot() bool {
	pt := &b.world.Party
	return b.persona.Loot.LeaveFindersKeepers && pt.In() && pt.LeaderID != b.world.Self.ObjectID && pt.Loot == partyLootFindersKeepers
}

// dropGrace is how long the bot leaves alone a drop of dropper it did not
// fight for: lootRaidGrace for a raid or grand boss, lootGrace for any
// other. The boss's corpse stays in sight when its drops fall: the server
// deletes it only when the corpse decays.
func (b *Brain) dropGrace(dropper int32) time.Duration {
	if o := b.world.object(dropper); o != nil && o.Kind == KindNPC && b.cfg.Travel.raidBoss(o.NPCID) {
		return lootRaidGrace
	}
	return lootGrace
}

// raidBoss reports whether NPC template npcID is a raid or grand boss;
// false without a travel map.
func (m *TravelMap) raidBoss(npcID int32) bool {
	return m != nil && m.bosses[npcID]
}

// groundSeen records ground item id, which the bot did not fight for, in
// sight at now: grace on, groundScan may queue it. A later sighting keeps
// the first. Items leave the record as they leave World.Ground
// (lootEvent), which bounds it by what lies in sight at a constant cost per
// sighting (#495).
func (b *Brain) groundSeen(id int32, now time.Time, grace time.Duration) {
	l := &b.loot
	if p := &b.persona.Loot; !p.Pickup || p.Ground == GroundNone && !l.mates[id] {
		return
	}
	if l.ground == nil {
		l.ground = make(map[int32]time.Time)
	}
	if _, ok := l.ground[id]; !ok {
		l.ground[id] = now.Add(grace)
	}
}

// groundScan queues the recorded ground items (groundSeen) whose grace is
// over and that lie within the loot radius, those the policy takes
// (groundTakes) in the order their grace ended; the others leave the
// record. One out of the radius stays recorded while it is in sight.
func (b *Brain) groundScan(now time.Time) {
	p, w, l := &b.persona.Loot, b.world, &b.loot
	if len(l.ground) == 0 || !p.Pickup || b.leavesLoot() || now.Before(l.pauseUntil) {
		return
	}
	var due []int32
	from, r := w.Self.Position(now), int64(p.Radius)
	for id, at := range l.ground {
		it, ok := w.Ground[id]
		switch {
		case !ok:
			delete(l.ground, id)
		case now.Before(at) || dist2(from, it.Pos) > r*r:
		default:
			due = append(due, id)
		}
	}
	slices.SortFunc(due, func(x, y int32) int {
		if c := l.ground[x].Compare(l.ground[y]); c != 0 {
			return c
		}
		return cmp.Compare(x, y)
	})
	for _, id := range due {
		delete(l.ground, id)
		if !slices.Contains(l.items, id) && b.groundTakes(w.Ground[id]) {
			l.items = append(l.items, id)
		}
	}
}

// groundTakes reports whether the policy takes ground item it, which the
// bot did not fight for (LootPolicy.Ground): never its Junk, and always an
// item a party mate dropped (mateDropped), whatever the policy. GroundFit
// takes a piece that beats what the bot wears only while its bag lacks
// the pieces to fill that jewelry slot (bagFills). A party's workshop
// takes every crafting item (keeperTakes, #1008).
func (b *Brain) groundTakes(it GroundItem) bool {
	p := &b.persona.Loot
	if slices.Contains(p.Junk, it.TemplateID) {
		return false
	}
	if b.keeperTakes(it) || b.loot.mates[it.ObjectID] {
		return true
	}
	switch p.Ground {
	case GroundAny:
		return true
	case GroundFit:
		if b.keepsItem(Item{TemplateID: it.TemplateID, Count: it.Count}) {
			return true
		}
		w := b.worn()
		return b.beats(it.TemplateID, &w) && !b.bagFills(it.TemplateID, &w)
	}
	return false
}

// forget drops what the queue holds of ground item id, which left the
// ground.
func (l *lootQueue) forget(id int32) {
	delete(l.ground, id)
	delete(l.mates, id)
	delete(l.told, id)
}

// mateDropped marks the item of drop e as a party mate's, when its dropper
// is one of the bot's party members and the bot picks up at all: a mate's
// deliberate drop is meant to be taken, so groundTakes takes it whatever the
// policy, the bot's Junk excepted (#1275). The mate may be a player, who
// drops a recipe the party needs, or another bot shedding load: the wire
// tells neither, and the pickup caps (lootFits) keep the second from
// becoming a loop, as they do for a farmer. The mark lasts while the item
// lies in sight (forget), which bounds it like the ground record.
func (b *Brain) mateDropped(e DropItem) {
	if !b.persona.Loot.Pickup || !b.partyMate(e.DropperID) {
		return
	}
	l := &b.loot
	if l.mates == nil {
		l.mates = make(map[int32]bool)
	}
	l.mates[e.Item.ObjectID] = true
}

// leftMateDrop logs, once per item and reason, why the bot leaves ground
// item id, a party mate's drop, where it lies; it logs nothing for any other
// item, which the bot never promised to take.
func (b *Brain) leftMateDrop(id int32, why string) {
	l := &b.loot
	if !l.mates[id] || l.told[id] == why {
		return
	}
	if l.told == nil {
		l.told = make(map[int32]string)
	}
	l.told[id] = why
	it := b.world.Ground[id]
	b.log.Info("loot: a party mate's drop left on the ground", "item", it.TemplateID, "count", it.Count, "why", why)
}

// leftMateDropUnfit is leftMateDrop for an item nextLoot gave up for its
// weight or for want of a slot (lootFits); keeperFits logs the crafting item
// it refuses itself.
func (b *Brain) leftMateDropUnfit(id int32) {
	it := b.world.Ground[id]
	switch {
	case !b.slotsFit(it):
		b.leftMateDrop(id, "no free inventory slot")
	case !b.lootFits(it):
		b.leftMateDrop(id, "its weight would take the load past the cap")
	}
}

// stayLeavesMateDrops logs, once per item, the party mates' drops in sight
// whose grace is over, or that the bot queued before the order, while it is
// ordered to stay, which keeps its loot rule from running. It reads the
// ground record and the queue and queues nothing.
func (b *Brain) stayLeavesMateDrops(now time.Time) {
	l := &b.loot
	if len(l.mates) == 0 {
		return
	}
	for _, id := range slices.Sorted(maps.Keys(l.mates)) {
		at, due := l.ground[id]
		if (due && !now.Before(at)) || slices.Contains(l.items, id) {
			if _, ok := b.world.Ground[id]; ok {
				b.leftMateDrop(id, "the bot is ordered to stay")
			}
		}
	}
}

// lootQueued reports whether a queued item is still waiting at now.
func (b *Brain) lootQueued(now time.Time) bool {
	return b.nextLoot(now) != 0
}

// passOver gives up the item at the head of the queue for another bot's
// claim on it: requeuePassed queues it again once that claim ends.
func (b *Brain) passOver(id int32) {
	l := &b.loot
	if l.passed == nil {
		l.passed = make(map[int32]bool)
	}
	l.passed[id] = l.own[id]
	l.skip()
}

// requeuePassed queues again, in object id order, the items passed over
// (passOver) on which no other bot's claim runs at now: it lapsed or was
// given back. While one runs the item is not tried, so it comes back at most
// once per claim that ends. One outside the loot radius waits, and one that
// is no drop of a creature the bot fought must still be one the policy takes
// (groundTakes). Those gone from the ground are forgotten, which bounds the
// set by what lies in sight.
func (b *Brain) requeuePassed(now time.Time) {
	p, w, l := &b.persona.Loot, b.world, &b.loot
	if len(l.passed) == 0 {
		return
	}
	from, r := w.Self.Position(now), int64(p.Radius)
	for _, id := range slices.Sorted(maps.Keys(l.passed)) {
		it, ok := w.Ground[id]
		if !ok {
			delete(l.passed, id)
			continue
		}
		if b.leavesLoot() || dist2(from, it.Pos) > r*r || b.cfg.Ground.heldByOther(id, w.Self.ObjectID, now) {
			continue
		}
		own := l.passed[id]
		delete(l.passed, id)
		if slices.Contains(l.items, id) || !own && !b.groundTakes(it) {
			continue
		}
		if own {
			if l.own == nil {
				l.own = make(map[int32]bool)
			}
			l.own[id] = true
		}
		l.items = append(l.items, id)
	}
}

// nextLoot is the queued item to pick up at now, 0 for none: the head of
// the queue, after the ground items due (groundScan), giving up the ones
// too heavy to carry or with no slot for them (lootFits). One another bot of
// the process is after (GroundClaims) is passed over until that bot's claim
// ends (passOver, requeuePassed). A ground item that would take
// the weight the supplies still need (groundLeavesSupplies) goes back to
// the ground record (groundSeen), so a scan after the supplies are bought
// takes it; so does one while a loot stall pauses ground items
// (groundPaused), so the first scan after the pause takes it (#686). A
// crafting item the bot leaves for its party's workshop is set aside
// (keptForKeeper), and one too heavy for the workshop given up to the party
// (keeperFits, #1008). The bot claims the item it returns and gives back
// the one it held before.
func (b *Brain) nextLoot(now time.Time) int32 {
	b.groundScan(now)
	b.requeueKept(now)
	b.requeuePassed(now)
	l, self := &b.loot, b.world.Self.ObjectID
	for {
		id := l.next(b.world.Ground, b.persona.Loot.Timeout, now)
		if id != 0 && b.keptForKeeper(id, now) {
			b.keepForKeeper(id)
			continue
		}
		if id != 0 && !l.own[id] && !b.groundLeavesSupplies(b.world.Ground[id]) {
			b.leftMateDrop(id, "its weight would leave no room for the supplies the bot lacks")
			l.skip()
			b.groundSeen(id, now, lootGrace)
			continue
		}
		if id != 0 && l.groundPaused(id, now) {
			l.skip()
			b.groundSeen(id, now, 0)
			continue
		}
		if id != 0 {
			kept := b.keeperFits(id, now)
			if !kept || !b.lootFits(b.world.Ground[id]) {
				if kept { // keeperFits logs the item it refuses itself
					b.leftMateDropUnfit(id)
				}
				l.skip()
				continue
			}
		}
		if id != 0 && !b.cfg.Ground.claim(id, self, now) {
			b.passOver(id)
			continue
		}
		if l.claimed != id {
			b.cfg.Ground.release(l.claimed, self)
			l.claimed = id
		}
		return id
	}
}

// lootFits reports whether picking it up keeps the load under
// Loot.StopAbove percent of the weight limit and, whatever the persona
// sets, under the limit itself: the server's pickup never checks weight
// (network/pickup.go) and from the limit the bot cannot move (#488). Its
// weight is its count times its template's (TravelMap.weights); with the
// weights known, adena and an item that weighs nothing always fit, and one
// the table lacks weighs an unknown amount and never does. With no weights known,
// it counts as nothing and the load alone must be under the caps. Whatever
// the weight, it must have a slot (slotsFit, #528).
func (b *Brain) lootFits(it GroundItem) bool {
	s, pct := &b.world.Self, b.persona.Loot.StopAbove
	if !b.slotsFit(it) {
		return false
	}
	if s.MaxLoad <= 0 {
		return true
	}
	var w int64
	if t := b.cfg.Travel; t != nil && len(t.weights) > 0 {
		unit, ok := t.weights[it.TemplateID]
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

// groundLeavesSupplies reports whether picking up ground item it, which the
// bot did not fight for, still leaves room under Supply.BuyLoad percent of
// the weight limit for the supplies it lacks (supplyShort), so the next
// shop visit can buy them (#573): ground gear in a littered town filled the
// bag up to Loot.StopAbove, past BuyLoad, and the restock bought no
// scrolls. An item the bot keeps (keepsItem: its supplies among them) and
// a bot that lacks no supply take the item as lootFits allows; so does one
// whose BuyLoad, weight limit or item weights are unknown, and one whose
// persona sets no Loot.StopAbove: no loot weight cap, this one among them.
func (b *Brain) groundLeavesSupplies(it GroundItem) bool {
	if b.persona.Loot.StopAbove <= 0 || b.keepsItem(Item{TemplateID: it.TemplateID, Count: it.Count}) {
		return true
	}
	short, ok := b.supplyShort()
	if !ok || short == 0 {
		return true
	}
	s := &b.world.Self
	w := int64(b.cfg.Travel.weights[it.TemplateID]) * int64(max(it.Count, 1))
	return (int64(s.Load)+w+short)*100 <= int64(s.MaxLoad)*int64(b.persona.Supply.BuyLoad)
}

// ruleLoot is rule 8: with no attacker left, drop a stack of junk when
// overweight, else pick up the oldest queued item that fits under
// Loot.StopAbove, standing up first. A
// click waits lootRetry, and the walk to the item the server starts, before
// the next; Timeout after the first, the bot gives the item up, and at once
// when the server refuses a click it sent within pick-up range
// (lootFailed).
//
// It sends Action (frame bucket, lootRetry) and RequestDropItem (gateDrop,
// dropRetry per stack).
func (b *Brain) ruleLoot(now time.Time) (Action, bool) {
	if len(b.attackers(now)) > 0 || b.unfought(now) != 0 {
		return Action{}, false
	}
	if a, ok := b.dropJunk(now); ok {
		return a, true
	}
	id := b.nextLoot(now)
	if id == 0 {
		return Action{}, false
	}
	s, l := &b.world.Self, &b.loot
	if s.Sitting {
		return b.toggle(now), true
	}
	if !l.clicked.IsZero() && (s.Moving(now) || now.Sub(l.clicked) < lootRetry) {
		return Action{}, true
	}
	from, at := s.Position(now), b.world.Ground[id].Pos
	w := b.walker()
	if w.pickUpOpen(from, at) {
		return pickupAction(id, from), true
	}
	// Closed from here: walk to a stand point the pick-up holds from first;
	// an item with none the bot reaches is given up.
	if l.standFor != id {
		st, ok := w.standPoint(from, at, pickupStand, nav.StandPickUp, 0)
		if !ok {
			l.skip()
			return Action{}, false
		}
		l.stand, l.standFor = st, id
	}
	a, st := b.goTo(l.stand, walkSlop, walkPickup, now)
	if st != walkWalking {
		// Unreachable, or there and the pick-up still closed (the item
		// lies off the stand point's floor): give it up.
		l.skip()
		return Action{}, false
	}
	return a, true
}

// pickupStand is how far from an item a pick-up stand point may lie:
// inside the server's 36-unit pick-up range (network/dispatch.go), so the
// pick-up from there needs no walk.
const pickupStand = 30

// dropJunk drops the junk stack with the lowest object id the bot carries,
// unequipped and not asked to drop within dropRetry, when its weight is at
// or over DropAbove and it stands still.
func (b *Brain) dropJunk(now time.Time) (Action, bool) {
	s, p := &b.world.Self, &b.persona.Loot
	if p.DropAbove <= 0 || s.MaxLoad <= 0 || below(s.Load, s.MaxLoad, p.DropAbove) || s.Moving(now) {
		return Action{}, false
	}
	var junk Item
	for _, it := range b.world.Inventory.Items {
		if it.Equipped || !slices.Contains(p.Junk, it.TemplateID) || (junk.ObjectID != 0 && it.ObjectID > junk.ObjectID) {
			continue
		}
		if t, ok := b.loot.dropped[it.ObjectID]; ok && now.Sub(t) < dropRetry {
			continue
		}
		junk = it
	}
	if junk.ObjectID == 0 {
		return Action{}, false
	}
	return dropAction(junk, s.Position(now)), true
}
