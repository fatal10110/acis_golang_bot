package loot

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Event keeps the loot queue with ev, one of Attack, MagicSkillUse, SpawnItem,
// GetItem, DeleteObject, TeleportToLocation and DropItem: the creatures the
// bot exchanges blows with, and the drops of those it fought. A queued drop
// arms the reaction delay so the pickup follows the kill. Off: nothing.
func (l *Loot) Event(ev botclient.Event, now time.Time) {
	if l == nil {
		return
	}
	self, q := l.w.Self.ObjectID, &l.q
	switch e := ev.(type) {
	case botclient.Attack:
		for _, h := range e.Hits {
			switch self {
			case e.AttackerID:
				l.fought(h.TargetID, now)
			case h.TargetID:
				l.fought(e.AttackerID, now)
			default:
				l.mateFought(e.AttackerID, h.TargetID, now)
			}
		}
	case botclient.MagicSkillUse:
		switch self {
		case e.CasterID:
			l.fought(e.TargetID, now)
		case e.TargetID:
			l.fought(e.CasterID, now)
		default:
			l.mateFought(e.CasterID, e.TargetID, now)
		}
	case botclient.SpawnItem:
		l.groundSeen(e.Item.ObjectID, now, lootGrace)
	case botclient.GetItem:
		switch {
		case e.PickerID == self:
			l.settle(e.ObjectID, evPicked)
			l.pilePicked(e.ObjectID)
		case view.PartyMate(l.w, e.PickerID):
			// The party has it: not a loss of the queue or the loot rule.
			l.settle(e.ObjectID, evMate)
		default:
			l.settle(e.ObjectID, evLeft)
		}
		q.forget(e.ObjectID)
		l.cfg.Ground.Drop(e.ObjectID)
		if e.PickerID == self {
			q.misses, q.pauseUntil, q.picked = 0, time.Time{}, now
		}
	case botclient.DeleteObject:
		// The record forgets what World.Ground forgets (World.Apply), so it
		// stays bounded by what lies in sight, also for a member that leaves
		// the loot alone and never scans it (groundScan).
		l.settle(e.ObjectID, evLeft)
		q.forget(e.ObjectID)
	case botclient.TeleportToLocation:
		if e.ObjectID == self && !e.Fast {
			for id := range l.counts {
				l.settle(id, evLeft)
			}
			clear(q.ground)
			clear(q.mates)
			clear(q.told)
			clear(q.passed)
			clear(q.aside)
		}
	case botclient.DropItem:
		l.dropped(e, now)
	}
}

// dropped keeps drop e: queued when the bot fought the dropper, else the
// record of a ground item it may take later.
func (l *Loot) dropped(e botclient.DropItem, now time.Time) {
	q := &l.q
	if e.DropperID != l.w.Self.ObjectID && l.foughtFor(e.DropperID, now) {
		l.note(e.Item, evDropped)
	}
	if !l.lootable(e, now) {
		if e.DropperID != l.w.Self.ObjectID {
			l.mateDropped(e)
			l.groundSeen(e.Item.ObjectID, now, l.dropGrace(e.DropperID))
		}
		return
	}
	// Items gone from the ground leave the queue, which bounds it by what
	// lies in sight; the head stays for next to retire with its clicks.
	if len(q.items) > 0 {
		head := q.items[0]
		q.items = slices.DeleteFunc(q.items, func(id int32) bool {
			_, ok := l.w.Ground[id]
			return !ok && id != head
		})
	}
	if !slices.Contains(q.items, e.Item.ObjectID) {
		l.enqueue(e.Item, e.Item.ObjectID)
	}
	l.note(e.Item, evQueued)
	if q.own == nil {
		q.own = make(map[int32]bool)
	}
	maps.DeleteFunc(q.own, func(id int32, _ bool) bool { return !slices.Contains(q.items, id) })
	q.own[e.Item.ObjectID] = true
	if l.react != nil {
		l.react(now)
	}
}

// fought records a blow between the bot and creature id at now. Only a
// creature the bot may fight counts: a heal or buff exchanged with a party
// member or a friendly player is no fight, so that player's dropped junk is
// never queued.
func (l *Loot) fought(id int32, now time.Time) {
	if id == 0 || id == l.w.Self.ObjectID {
		return
	}
	if _, mate := l.w.Party.Members[id]; mate {
		return
	}
	if o := l.w.Object(id); o == nil || !l.combat.MayFightKind(id, o, now) {
		return
	}
	q := &l.q
	if q.fought == nil {
		q.fought = make(map[int32]time.Time)
	}
	maps.DeleteFunc(q.fought, func(_ int32, t time.Time) bool { return now.Sub(t) > lootFoughtFor })
	q.fought[id] = now
	q.lastBlow = now
}

// mateFought records a hit or cast at now by party mate, or by a mate's
// summon (mateSummon), on target when target is a monster. The server gives a
// kill's drops to its top damage dealer, a summon's damage counting as its
// owner's, and any member of the dealer's party may pick them up
// (npcs_rewards.go CalculateRewards, inventory/service.go LootLocked); the
// wire names neither the dealer nor the drop's owner, so a monster a mate hit
// counts as the party's. One whose top dealer was outside the party answers
// the pickup with ActionFailed, which retires the item (Failed). A heal or
// buff on a mate is no hit: its target is no monster. lootFoughtFor bounds
// the record, like fought.
func (l *Loot) mateFought(mate, target int32, now time.Time) {
	if !(view.PartyMate(l.w, mate) || l.mateSummon(mate)) || !l.w.Monster(target) {
		return
	}
	q := &l.q
	if q.mateFought == nil {
		q.mateFought = make(map[int32]time.Time)
	}
	maps.DeleteFunc(q.mateFought, func(_ int32, t time.Time) bool { return now.Sub(t) > lootFoughtFor })
	q.mateFought[target] = now
}

// mateSummon reports whether id is a summon of a party mate: the server shows
// another player's servitor or pet as an NPCInfo titled with its owner's
// character name (visibility.go summonInfoSnapshot), kept by pvp, with no owner
// object id, so the mate is matched by name.
func (l *Loot) mateSummon(id int32) bool {
	name := l.pvp.OwnerName(id)
	return name != "" && view.PartyMateNamed(l.w, name)
}

// lootable reports whether the bot queues drop e: dropped by a creature it
// fought, or, while in a party, by a monster a mate hit (mateFought), within
// its loot radius, outside a finders keepers party it does not lead when the
// policy leaves those alone.
func (l *Loot) lootable(e botclient.DropItem, now time.Time) bool {
	p, w := &l.p.Loot, l.w
	if !p.Pickup || e.DropperID == w.Self.ObjectID {
		return false
	}
	if !l.foughtFor(e.DropperID, now) || l.leavesLoot() {
		return false
	}
	r := int64(p.Radius)
	return dist2(w.Self.Position(now), e.Item.Pos) <= r*r
}

// foughtFor reports whether the drops of dropper count as the bot's loot at
// now: the bot exchanged a blow with it, or, while the bot is in a party, a
// mate hit it, within lootFoughtFor.
func (l *Loot) foughtFor(dropper int32, now time.Time) bool {
	if t, ok := l.q.fought[dropper]; ok && now.Sub(t) <= lootFoughtFor {
		return true
	}
	t, ok := l.q.mateFought[dropper]
	return ok && l.w.Party.In() && now.Sub(t) <= lootFoughtFor
}

// leavesLoot reports whether the policy leaves the loot alone: the bot is a
// member, not the leader, of a finders keepers party.
func (l *Loot) leavesLoot() bool {
	pt := &l.w.Party
	return l.p.Loot.LeaveFindersKeepers && pt.In() && pt.LeaderID != l.w.Self.ObjectID && pt.Loot == partyLootFindersKeepers
}

// dropGrace is how long the bot leaves alone a drop of dropper it did not
// fight for: lootRaidGrace for a raid or grand boss, lootGrace for any other.
// The boss's corpse stays in sight when its drops fall: the server deletes it
// only when the corpse decays.
func (l *Loot) dropGrace(dropper int32) time.Duration {
	if o := l.w.Object(dropper); o != nil && o.Kind == botclient.KindNPC && l.cfg.Travel.RaidBoss(o.NPCID) {
		return lootRaidGrace
	}
	return lootGrace
}

// groundSeen records ground item id, which the bot did not fight for, in
// sight at now: grace on, groundScan may queue it. A later sighting keeps the
// first. Items leave the record as they leave World.Ground (Event), which
// bounds it by what lies in sight at a constant cost per sighting (#495).
func (l *Loot) groundSeen(id int32, now time.Time, grace time.Duration) {
	q := &l.q
	if p := &l.p.Loot; !p.Pickup || p.Ground == botclient.GroundNone && !q.mates[id] {
		return
	}
	if q.ground == nil {
		q.ground = make(map[int32]time.Time)
	}
	if _, ok := q.ground[id]; !ok {
		q.ground[id] = now.Add(grace)
	}
}

// mateDropped marks the item of drop e as a party mate's, when its dropper is
// one of the bot's party members and the bot picks up at all: a mate's
// deliberate drop is meant to be taken, so groundTakes takes it whatever the
// policy, the bot's Junk excepted (#1275). The mate may be a player, who drops
// a recipe the party needs, or another bot shedding load: the wire tells
// neither, and the pickup caps (Fits) keep the second from becoming a loop,
// as they do for a farmer. The mark lasts while the item lies in sight
// (queue.forget), which bounds it like the ground record.
func (l *Loot) mateDropped(e botclient.DropItem) {
	if !l.p.Loot.Pickup || !view.PartyMate(l.w, e.DropperID) {
		return
	}
	q := &l.q
	if q.mates == nil {
		q.mates = make(map[int32]bool)
	}
	q.mates[e.Item.ObjectID] = true
}

// dist2 is the squared horizontal distance between a and b.
func dist2(a, b botclient.Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
