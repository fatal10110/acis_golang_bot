package loot

import (
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// Action, GroundItem and Item are botclient's, named here for the signatures.
type (
	Action     = botclient.Action
	GroundItem = botclient.GroundItem
	Item       = botclient.Item
)

// Loot timing. lootRetry and dropRetry bound how often the bot repeats a
// pickup click or a drop request the server left unanswered; the frame
// bucket and the drop gate bound them as well.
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
	// (TravelMap.RaidBoss): the server locks those for 300 s
	// (raidLootProtection, data/manager/killrewards.go). The wire names
	// neither, so the dropper's template tells them; an item that came into
	// sight (SpawnItem) has no dropper and waits lootGrace.
	lootRaidGrace = 300 * time.Second
	// lootMisses is how many ground items in a row the bot gives up after
	// clicking them for Loot.Timeout before it leaves the ground alone (#528).
	lootMisses = 3
	// longSkips is how many queued items one nextLoot skips before it logs the
	// decision as a long one (#1717): a pile a bot can take nothing of.
	longSkips = 1000
	// lootPause is how long it then leaves ground items alone, unless one of
	// its pickups succeeds first; its own kills' drops it still takes.
	lootPause = 2 * time.Minute
	// pickupLock is how long the server holds a picker after its pickup
	// (pickupParalyzeLock, network/pickup.go lockPickupParalysis): a click it
	// gets meanwhile it answers with ActionFailed and runs once the lock ends
	// (deferOrFailPickup, network/targeting.go).
	pickupLock = 200 * time.Millisecond
)

// Constants of botclient the loot shares; each is a second copy of the
// unexported original, named in its comment.
const (
	// pickupStand is how far from an item a pick-up stand point may lie:
	// inside the server's 36-unit pick-up range (network/dispatch.go), so the
	// pick-up from there needs no walk (loot.go).
	pickupStand = 30
	// storeStandSettle is how long the server holds a pickup behind a
	// stand-up from a sit (network/targeting.go inPostureTransition: 2.5 s;
	// store.go).
	storeStandSettle = 3 * time.Second
	// partyLootFindersKeepers is the party loot rule under which the picker
	// keeps what it picks up (party.go on the server).
	partyLootFindersKeepers = 0
	// adenaID is adena's template id (botclient's adenaID).
	adenaID int32 = 57
	// scrollOfEscape is the Scroll of Escape's template id (usemeter.go).
	scrollOfEscape int32 = 736
	// subCategoryQuest is the item subcategory of quest items
	// (item.SubCategoryQuest on the server; trade.go).
	subCategoryQuest = 3
	// msgSlotsFull is the SystemMessage of a pickup refused for want of a slot
	// (warehouse.go).
	msgSlotsFull int32 = 129
)

// Hooks are what loot reads from features above it (docs/new-brain.md section
// 5, the upward pairs of loot). Each is a fact of the feature that owns it,
// set by the kernel when that feature is on, and read when it is called, not
// when loot is wired: a feature above loot is wired after it. A nil one is the
// feature off, and its comment gives the answer then.
type Hooks struct {
	// Keeps reports whether the bot keeps carried item it rather than sell it
	// (shop's keepsItem: adena, Shop.Keep, its supplies, shots and keep set,
	// what the persona's keep hook holds, the party's and the project's
	// materials). nil: the keep that needs no shop, which is adena,
	// Shop.Keep, Potions, Shots, the Restock items, the Scroll of Escape and
	// the supplies of the use meter, the shots shots keeps, shadow items,
	// the PvP cures and the Recovery scroll of the band, the consumables of
	// the build (the arrows of the wielded bow, the reagents of the kit's
	// known skills, a summon's life among them, and the build's buff potion),
	// and what Persona.Holds keeps. Out of it, for the shop's tables: enchant
	// scrolls, spellbooks, dyes, the projects' and the party's materials. The
	// shop's answer is a superset of it.
	Keeps func(it Item) bool
	// BeatsWorn reports whether ground template id is a piece that beats what
	// the bot wears and whose jewelry slot its bag does not fill already
	// (gear's beats and bagFills): false, so GroundFit takes what the bot
	// keeps and no gear.
	BeatsWorn func(id int32) bool
	// WearsNext reports whether the gear errand wears carried item it next
	// (gear's wearsNext): false, so the overweight recovery may drop it.
	WearsNext func(it Item) bool
	// FallsBack reports whether carried item it is a weapon gear falls back to,
	// at a worn shadow weapon's expiry or the carried shots running out (gear's
	// FallsBack): false, so the overweight recovery may drop it.
	FallsBack func(it Item) bool
	// Valuable reports whether carried item it is a valuable the bot never
	// drops or sells (valuables' valuable): false.
	Valuable func(it Item) bool
	// KeepsForSet reports whether carried item it is a piece of the set the
	// bot buys towards or of its second set (gear's keepsForSet): the
	// overweight recovery drops such a piece last. false: none is.
	KeepsForSet func(it Item) bool
	// KeeperTakes reports whether the party's keeper takes ground item it,
	// which the bot did not fight for: every crafting item of a workshop's
	// keeper, every item of an order a receiver takes (party): false.
	KeeperTakes func(it GroundItem) bool
	// ProjectWants reports whether template id is a drop-only ingredient of the
	// bot's open recipe project (project's Hunt): it takes such an item before
	// the rest of a corpse and keeps a place for it in a nearly full bag. nil:
	// no project wants one.
	ProjectWants func(id int32) bool
	// DemandWants reports whether template id is an item the market asks for
	// and the bot hunts (market's LootWants, refreshed by the demand tick): same
	// as ProjectWants. nil: the market asks for none.
	DemandWants func(id int32) bool
	// KeptForKeeper reports whether the bot leaves ground item id for its
	// keeper at now (party): false, nothing is left.
	KeptForKeeper func(id int32, now time.Time) bool
	// KeepForKeeper records that the queue's head id, a drop of a creature the
	// bot fought if own, is set aside for the keeper: the loot takes it out of
	// the queue itself, and the party gives it back through Requeue (party):
	// nothing, and nothing is ever set aside.
	KeepForKeeper func(id int32, own bool)
	// KeeperFits reports whether the bot may pick up ground item id: anything
	// but a keeper's item that it has no room for (party's keeperFits, which
	// gives that item up to the party): true.
	KeeperFits func(id int32, now time.Time) bool
	// RequeueKept is called before the queue is read: the party puts the
	// items set aside that the bot no longer leaves back with Requeue
	// (party's requeueKept): nothing.
	RequeueKept func(now time.Time)
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map, the shared ground
	// claims and the link the pile line's time is kept in.
	Cfg *botclient.BrainConfig
	// Log takes the diagnostics.
	Log *slog.Logger
	// Metrics takes the loot counters (count.go); nil counts nothing.
	Metrics *botmetrics.Bot
	// Walker walks to the stand point of an item and tells whether a click
	// reaches it; Stand stands the bot up.
	Walker *walk.Walker
	Stand  *kit.SitStand
	// Combat names the attackers that hold the loot and the creatures the bot
	// may fight; nil is combat off, no attacker and no fight.
	Combat *combat.Combat
	// Pvp names the owner of a summon; nil is pvp off, no summon is owned.
	Pvp *pvp.Pvp
	// Build is the kernel's build fact; nil is the zero build, no kit.
	Build func() facts.Build
	// Servitor prices the life of a summon the kit casts (Servitor.Life); nil
	// is servitor off: a summon's reagents are not kept.
	Servitor *servitor.Servitor
	// Meter is the use meter, whose supplies the ground items leave room
	// for; Shots keeps the shots. nil is that feature off.
	Meter *usemeter.Meter
	Shots *shots.Shots
	// Allow reports whether the drop gate lets a frame of a's kind go at now
	// (the kernel's pacer): the overweight recovery asks it before it takes
	// the turn.
	Allow func(a botclient.Action, now time.Time) bool
	// StoodAt is when the bot last stood up from a sit, the zero time for
	// never (the kernel records it).
	StoodAt func() time.Time
	// React arms the reaction delay a queued drop waits out before the pickup
	// follows the kill, when none is armed.
	React func(now time.Time)
	Hooks Hooks
}

// Loot is the loot of one bot: the queue of ground items it means to pick up,
// the records of the creatures it fought and the items it saw, the weight
// recovery's state and the pile line's.
type Loot struct {
	w        *botclient.World
	p        *botclient.Persona
	cfg      *botclient.BrainConfig
	log      *slog.Logger
	metrics  *botmetrics.Bot
	walker   *walk.Walker
	stand    *kit.SitStand
	combat   *combat.Combat
	pvp      *pvp.Pvp
	meter    *usemeter.Meter
	shots    *shots.Shots
	buildFn  func() facts.Build
	servitor *servitor.Servitor
	allow    func(a botclient.Action, now time.Time) bool
	stood    func() time.Time
	react    func(now time.Time)
	hooks    Hooks

	q queue
	// visit is the bot's visit to a ground pile (visit.go).
	visit pileVisit
	// counts are the items the loot counted, by object id, bounded by what lies
	// in sight (count.go); sess is the session's tally of them; scrolls is the
	// process's table of recipe scrolls (recipeindex), read on first use (isScroll).
	counts  map[int32]counted
	sess    tally
	scrolls map[int32][]int32
	// shedding is set from the immobile weight band until the load is under
	// the half-speed band again (shedStep).
	shedding bool
	// piled is when the bot last wrote the pile line, in this session or an
	// earlier one (botLink.groundLogged); zero before the first.
	piled time.Time
}

// New is the loot of the bot in d.World.
func New(d Deps) *Loot {
	l := &Loot{
		w: d.World, p: d.Persona, cfg: d.Cfg, log: d.Log, metrics: d.Metrics, walker: d.Walker, stand: d.Stand, combat: d.Combat,
		pvp: d.Pvp, meter: d.Meter, shots: d.Shots, buildFn: d.Build, servitor: d.Servitor, allow: d.Allow, stood: d.StoodAt, react: d.React, hooks: d.Hooks,
	}
	if lk := d.Cfg.Link(); lk != nil {
		l.piled = lk.GroundLogged()
	}
	return l
}

// Hooks are the facts of the features above, which each of them sets for its
// own fields when the kernel wires it. nil on a nil receiver, the feature off,
// where there is nothing to set.
func (l *Loot) Hooks() *Hooks {
	if l == nil {
		return nil
	}
	return &l.hooks
}

// queue is the bot's loot: the ground items it means to pick up and the
// creatures whose drops it takes. The brain goroutine owns it.
type queue struct {
	// items are the queued ground item ids, oldest first.
	items []int32
	// started and clicked are the first and the last click on items[0],
	// zero before the first.
	started, clicked time.Time
	// pending is whether the server's answer to the last click on items[0]
	// is still due: no other action went out since, and no ActionFailed
	// answered it (Failed).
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
	stand    botclient.Point
	standFor int32
	// ground are the ground items in sight the bot did not fight for, not
	// queued yet, and when each may be (lootGrace).
	ground map[int32]time.Time
	// mates are the ground items in sight a party mate dropped (Event), which
	// groundTakes takes whatever the policy (#1275); told is why the bot left
	// each of them alone, logged once (leftMateDrop).
	mates map[int32]bool
	told  map[int32]string
	// claimed is the item the bot holds a GroundClaims claim on, 0 for none.
	claimed int32
	// passed are the items given up for another bot's claim (passOver), by
	// object id, each true for a drop of a creature the bot fought (own).
	passed map[int32]bool
	// aside are the wanted items given up while an aggressive monster stood on
	// the way (setAside), by object id, each true for a drop of a creature the
	// bot fought (own): requeueAside queues them again once the way is clear.
	aside map[int32]bool
	// own are the queued drops of creatures the bot fought (Event), as
	// against the ground items groundScan queues.
	own map[int32]bool
	// misses counts the ground items given up in a row after clicks that
	// picked nothing up; from lootMisses, ground pickups pause until
	// pauseUntil or the bot's next pickup (#528).
	misses     int
	pauseUntil time.Time
	// full is how many items the bot held when the server refused a pickup
	// for want of a slot (Refused), 0 for none (slotsFit).
	full int
	// picked is when the bot last saw its own pickup (GetItem), which starts
	// the server's pickup lock (Failed).
	picked time.Time
	// lastBlow is when the bot last exchanged a blow with a creature it may
	// fight (fought): a wanted head's time runs from it (next).
	lastBlow time.Time
	// expired are the items next retired for running out of time since the
	// loot last counted them (nextLoot).
	expired []int32
}

// next drops the head items that left the ground or ran out of time and
// returns the first one left, 0 for none. One that ran out of time was
// clicked and never picked up (missed).
//
// A head the loot wants more than the rest (wanted) is fought away from: its
// time counts from the last blow of the fight it waited out when that came
// after the first click (clockFrom), so a fight does not cost the bot the
// scroll it was on its way to.
func (q *queue) next(ground map[int32]GroundItem, timeout time.Duration, now time.Time, clockFrom func(id int32) time.Time) int32 {
	for len(q.items) > 0 {
		id := q.items[0]
		_, ok := ground[id]
		if ok && (q.started.IsZero() || now.Sub(clockFrom(id)) < timeout) {
			return id
		}
		if ok {
			q.missed(id, now)
			q.expired = append(q.expired, id)
		}
		q.items = q.items[1:]
		delete(q.own, id)
		q.started, q.clicked, q.pending = time.Time{}, time.Time{}, false
	}
	return 0
}

// skip takes the item at the head of the queue out of it.
func (q *queue) skip() {
	if len(q.items) > 0 {
		delete(q.own, q.items[0])
		q.items = q.items[1:]
	}
	q.started, q.clicked, q.standFor, q.pending = time.Time{}, time.Time{}, 0, false
}

// forget drops what the queue holds of ground item id, which left the ground.
func (q *queue) forget(id int32) {
	delete(q.ground, id)
	delete(q.mates, id)
	delete(q.told, id)
	delete(q.aside, id)
}

// groundPaused reports whether the bot leaves queued item id alone at now: a
// ground item, not its own kill's drop, while a loot stall pauses ground
// pickups (lootMisses).
func (q *queue) groundPaused(id int32, now time.Time) bool {
	return !q.own[id] && now.Before(q.pauseUntil)
}

// missed records the head item, clicked and given up at now without a pickup:
// lootMisses ground items in a row pause ground pickups.
func (q *queue) missed(id int32, now time.Time) {
	if q.own[id] {
		return
	}
	if q.misses++; q.misses >= lootMisses {
		q.misses, q.pauseUntil = 0, now.Add(lootPause)
	}
}

// Sent records a pickup or a drop that went out at now. Any other action
// leaves no click's answer pending: an ActionFailed after it may answer it (a
// refused cast or item use, Failed). It reads a frame of every kind.
func (l *Loot) Sent(a botclient.Action, now time.Time) {
	if l == nil {
		return
	}
	q := &l.q
	q.pending = false
	switch a.Kind() {
	case botclient.ActPickup:
		if len(q.items) > 0 && q.items[0] == a.Object() {
			if q.started.IsZero() {
				q.started = now
			}
			q.clicked, q.pending = now, true
			l.pileClick()
		}
	case botclient.ActDrop:
		if q.dropped == nil {
			q.dropped = make(map[int32]time.Time)
		}
		maps.DeleteFunc(q.dropped, func(_ int32, t time.Time) bool { return now.Sub(t) >= dropRetry })
		q.dropped[a.Object()] = now
	}
}

// Own reports whether queued item id is a drop of a creature the bot fought,
// as against a ground item the policy took. Off: no.
func (l *Loot) Own(id int32) bool { return l != nil && l.q.own[id] }

// Requeue queues item id again, a drop of a creature the bot fought if own,
// unless it is queued: the party's keeper puts back an item it set aside
// (Hooks.KeepForKeeper). Off: nothing.
func (l *Loot) Requeue(id int32, own bool) {
	if l == nil {
		return
	}
	q := &l.q
	if own {
		if q.own == nil {
			q.own = make(map[int32]bool)
		}
		q.own[id] = true
	}
	if !slices.Contains(q.items, id) {
		l.enqueue(l.w.Ground[id], id)
	}
}
