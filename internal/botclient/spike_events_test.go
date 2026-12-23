package botclient

// The spike of the kernel's event lists (docs/composition.md, NB3 and item 8 of
// the gate; #1149): Brain.handle written again as two ordered lists of handler
// names for each event kind, one run before World.Apply and one after, both
// built from one template; a record the kernel owns for one event; and
// castRefused as a derived event, run where it is emitted.
//
// It proves a form, not a package boundary. It is a copy of handle as of main
// 49ae544 and is not kept in step with it. What it showed is on #1147.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// spikeEnv puts the driver on the spike: "on" runs the lists as declared, and
// "<event type>:<a>,<b>" runs them with the handlers a and b of that kind's
// lists exchanged.
const spikeEnv = "BOTCLIENT_SPIKE"

// handleEvents is the driver's queue arm: Brain.handle, or the spike.
func handleEvents(b *Brain, batch []Event, now time.Time) error {
	if mode := os.Getenv(spikeEnv); mode != "" {
		return newSpike(b, mode).handle(batch, now)
	}
	return b.handle(batch, now)
}

// spikeRecord is what the kernel owns for one event: the event and the values
// that pass between its handlers.
type spikeRecord struct {
	ev  Event
	now time.Time
	// inParty and member are the party before World.Apply.
	inParty, member bool
	penalty         penaltyMark
	pvpAt           time.Time
	// gk is that the gatekeeper's trip was on when a teleport landed.
	gk bool
	// end is the session's end: no handler and no event runs after it.
	end error
}

type spikeHandler func(*spike, *spikeRecord)

// spikeKind is the lists of the event types in of: the kind's own handlers, by
// the slot of the template each fills.
type spikeKind struct {
	of []Event
	// Before World.Apply.
	early, dying, marked []string
	// After it.
	applied, fought, ended, arm []string
}

// The template. The handlers named here run on every kind.

func (k spikeKind) before() []string {
	return slices.Concat([]string{"meter", "walk", "holdParty"}, k.early,
		[]string{"enteredDead"}, k.dying,
		[]string{"deathMark"}, k.marked)
}

func (k spikeKind) after() []string {
	return slices.Concat([]string{"trail", "penaltyLog"}, k.applied,
		[]string{"pvp", "fightMeter"}, k.fought,
		[]string{"partyEnd"}, k.ended,
		[]string{"reweighSpot", "stay"}, k.arm,
		[]string{"tail"})
}

// spikeKinds are the kinds with handlers of their own. Any other event type
// runs the template alone.
var spikeKinds = []spikeKind{
	{of: []Event{LeaveWorld{}, ServerClose{}, ConnLost{}}, arm: []string{"sessionEnd"}},
	{of: []Event{ActionFailed{}}, arm: []string{"actionFailed"}},
	{
		of:     []Event{SystemMessage{}},
		early:  []string{"partyLead", "handover", "fare", "craftGive"},
		fought: []string{"leader"},
		ended:  []string{"invite", "room"},
		arm: []string{
			"spoil", "corpse", "castOutcome",
			"raiseProposed", "warehouse", "recipe", "craft", "crystallize", "dyeRefused", "lootRefused",
			"servitorRefused", "order", "workshopOrder", "signsMessage", "shadowMessage", "exchangeMessage",
		},
	},
	{of: []Event{ExAutoSoulShot{}}, arm: []string{"shotEnabled"}},
	{of: []Event{MyTargetSelected{}}, arm: []string{"targetSelected"}},
	{of: []Event{TargetUnselected{}}, arm: []string{"targetUnselected"}},
	{of: []Event{AutoAttackStop{}}, arm: []string{"attackStopped"}},
	{of: []Event{MoveToPawn{}}, arm: []string{"threat"}},
	{of: []Event{ChangeWaitType{}}, arm: []string{"waitType"}},
	{
		of:     []Event{TeleportToLocation{}},
		dying:  []string{"partyTrip"},
		fought: []string{"leader"},
		arm: []string{
			"loot", "selfMoved", "warpLanding", "gatekeeperFlag", "arenaWarp", "siegeWarp", "tripWarp",
			"shopWarp", "shadowWarp", "exchangeWarp", "supplyWarp",
		},
	},
	{of: []Event{UserInfo{}}, arm: []string{"userInfo"}},
	{of: []Event{Revive{}}, arm: []string{"revived"}},
	{of: []Event{Attack{}}, arm: []string{"earn", "swingLanded", "leaderHit", "mateHit", "loot"}},
	{of: []Event{MagicSkillUse{}}, arm: []string{
		"earn", "standCaster", "onceCast", "servitorBuffStarted", "castCool", "castAnswered", "inSight", "castLanded",
		"spoil", "corpse", "leaderHit", "mateHit", "loot",
	}},
	{of: []Event{MagicSkillCanceled{}}, arm: []string{"servitorBuffCanceled"}},
	{of: []Event{DropItem{}, SpawnItem{}, GetItem{}}, arm: []string{"loot"}},
	{
		of:     []Event{Die{}},
		dying:  []string{"karma"},
		marked: []string{"recordDeath"},
		arm: []string{
			"earn", "disengage", "reopen", "forgetOnce", "forgetSide", "servitorDied",
			"corpse", "spoil", "spotDied", "storeClose",
		},
	},
	{
		of:    []Event{DeleteObject{}},
		dying: []string{"karma"},
		arm:   []string{"earn", "loot", "forgetTries", "forgetSpoil", "corpse", "reopen", "forgetOnce", "forgetSide"},
	},
	{of: []Event{NpcHtmlMessage{}}, arm: []string{
		"train", "tripPage", "newbiePage", "signsPage", "shadowPage", "exchangePage", "classPage",
		"olympiadPage", "dyePage", "shop", "warehouse",
	}},
	{of: []Event{AcquireSkillList{}, AcquireSkillInfo{}, AcquireSkillDone{}}, arm: []string{"train"}},
	{of: []Event{CreatureSay{}}, arm: []string{"heard"}},
	{of: []Event{BuyList{}, SellList{}, ItemList{}, InventoryUpdate{}}, arm: []string{
		"inspect", "listGear", "shadowSeen", "signsInventory", "shadowInventory", "exchangeInventory",
		"buyInventory", "changeGear", "dyeSettled", "shop", "market", "order", "warehouse",
	}},
	{of: []Event{WarehouseDepositList{}, WarehouseWithdrawList{}}, arm: []string{"warehouse"}},
	{of: []Event{RecipeBookItemList{}}, arm: []string{"recipe"}},
	{of: []Event{RecipeItemMakeInfo{}}, arm: []string{"craft"}},
	{of: []Event{HennaEquipList{}}, arm: []string{"dyeList"}},
	{of: []Event{MultiSellList{}}, arm: []string{"signsList", "shadowList", "exchangeList"}},
	{of: []Event{HennaInfo{}}, arm: []string{"dyeAnswered"}},
	{of: []Event{ChooseInventoryItem{}}, arm: []string{"enchantChosen"}},
	{of: []Event{EnchantResult{}}, arm: []string{"enchantResult"}},
	{of: []Event{PrivateStoreManageListSell{}}, arm: []string{"storeManageList"}},
	{of: []Event{RecipeShopManageList{}}, arm: []string{"workshopManageList"}},
	{of: []Event{PrivateStoreManageListBuy{}}, arm: []string{"buyManageList"}},
	{of: []Event{PrivateStoreListSell{}}, arm: []string{"market", "listing"}},
	{of: []Event{PrivateStoreListBuy{}}, arm: []string{"market"}},
	{of: []Event{RecipeShopSellList{}, RecipeShopItemInfo{}}, arm: []string{"order"}},
	{of: []Event{DoorInfo{}, DoorStatusUpdate{}}, early: []string{"doors"}},
	{of: []Event{JoinParty{}}, early: []string{"partyLead"}},
	{of: []Event{SendTradeDone{}}, early: []string{"valuableSale", "handover", "fare", "craftGive"}},
	{of: []Event{PartySpelled{}}, marked: []string{"buffLapse"}},
	{of: []Event{PetInfo{}}, applied: []string{"pet"}},
	{of: []Event{CharInfo{}}, fought: []string{"leader"}},
	{of: []Event{PartySmallWindowAll{}}, fought: []string{"leader", "slotParty", "spotJoin"}},
	{of: []Event{PartySmallWindowAdd{}}, fought: []string{"leader", "slotParty"}},
	{of: []Event{PartySmallWindowDelete{}}, early: []string{"partyLead"}, fought: []string{"leader", "slotParty"}},
	{
		of:     []Event{PartySmallWindowDeleteAll{}},
		early:  []string{"partyLead"},
		fought: []string{"leader", "slotParty"},
		ended:  []string{"partyClaim"},
	},
	{of: []Event{TradeStart{}}, ended: []string{"invite"}},
	{of: []Event{PartyMatchList{}, PartyMatchDetail{}, ExClosePartyRoom{}}, ended: []string{"room"}},
}

// spikeCastRefused is the derived event: the server refused the cast in flight
// with message.
type spikeCastRefused struct{ message int32 }

func (spikeCastRefused) IsEvent() {}

// spikeDerived are the lists of the derived events. A derived event takes no
// template: the template's handlers run on the event that caused it.
var spikeDerived = map[reflect.Type][]string{
	reflect.TypeFor[spikeCastRefused](): {"castRefused"},
}

// spike is the kernel over one brain.
type spike struct {
	b        *Brain
	mode     string
	handlers map[string]spikeHandler
	kinds    map[reflect.Type]spikeKind
}

func newSpike(b *Brain, mode string) *spike {
	k := &spike{b: b, mode: mode, handlers: spikeHandlers, kinds: map[reflect.Type]spikeKind{}}
	for _, kind := range spikeKinds {
		for _, ev := range kind.of {
			k.kinds[reflect.TypeOf(ev)] = kind
		}
	}
	return k
}

func (k *spike) handle(batch []Event, now time.Time) error {
	for _, ev := range batch {
		if e, ok := ev.(DecodeSkipped); ok {
			// Not an event of the world: no template.
			k.b.skipped(e.key, e.length, 1, "world", e.err)
			continue
		}
		kind := k.kinds[reflect.TypeOf(ev)]
		r := &spikeRecord{ev: ev, now: now}
		k.run(k.exchanged(ev, kind.before()), r)
		k.b.world.Apply(ev, now)
		k.run(k.exchanged(ev, kind.after()), r)
		if r.end != nil {
			return r.end
		}
	}
	return nil
}

func (k *spike) run(names []string, r *spikeRecord) {
	for _, name := range names {
		if r.end != nil {
			return
		}
		k.handlers[name](k, r)
	}
}

// emit runs the derived event's list here, inside the list that emits it.
func (k *spike) emit(ev Event, now time.Time) {
	k.run(spikeDerived[reflect.TypeOf(ev)], &spikeRecord{ev: ev, now: now})
}

// exchanged is names with the two handlers of the mode exchanged, when the mode
// names ev's type.
func (k *spike) exchanged(ev Event, names []string) []string {
	kind, pair, ok := strings.Cut(k.mode, ":")
	if !ok || kind != reflect.TypeOf(ev).Name() {
		return names
	}
	a, b, _ := strings.Cut(pair, ",")
	if i, j := slices.Index(names, a), slices.Index(names, b); i >= 0 && j >= 0 {
		names[i], names[j] = names[j], names[i]
	}
	return names
}

func (k *spike) self() int32 { return k.b.world.Self.ObjectID }

// ownCast is the event when it is the bot's own cast.
func (k *spike) ownCast(r *spikeRecord) (MagicSkillUse, bool) {
	e, ok := r.ev.(MagicSkillUse)
	return e, ok && e.CasterID == k.self()
}

// ownTeleport is the event when it moves the bot.
func (k *spike) ownTeleport(r *spikeRecord) (TeleportToLocation, bool) {
	e, ok := r.ev.(TeleportToLocation)
	return e, ok && e.ObjectID == k.self()
}

// ownWarp says the event moves the bot behind a loading screen.
func (k *spike) ownWarp(r *spikeRecord) bool {
	e, ok := k.ownTeleport(r)
	return ok && !e.Fast
}

// spikeHandlers are the handlers the lists name. A handler runs only for the
// kinds that list it, or for every kind when the template does.
var spikeHandlers = map[string]spikeHandler{
	// The template's.
	"meter": func(k *spike, r *spikeRecord) { k.b.meterEvent(r.ev, r.now) },
	"walk":  func(k *spike, r *spikeRecord) { k.b.observeWalk(r.ev, r.now) },
	"holdParty": func(k *spike, r *spikeRecord) {
		r.inParty = k.b.world.Party.In()
		r.member = r.inParty && k.b.world.Party.LeaderID != k.self()
	},
	// The hooks read the mark from the brain, so it stays a field there; it
	// is a value of one event and would be the record's.
	"enteredDead": func(k *spike, r *spikeRecord) { k.b.enteredDie = k.b.enteredDeadEvent(r.ev) },
	"deathMark":   func(k *spike, r *spikeRecord) { r.penalty = k.b.deathLog(r.ev, r.now) },
	"trail": func(k *spike, r *spikeRecord) {
		if !k.b.world.Self.Dead {
			k.b.trail.observe(&k.b.world.Self, r.now)
		}
	},
	"penaltyLog":  func(k *spike, r *spikeRecord) { k.b.penaltyLog(r.penalty) },
	"pvp":         func(k *spike, r *spikeRecord) { r.pvpAt = k.b.pvpEvent(r.ev, r.now) },
	"fightMeter":  func(k *spike, r *spikeRecord) { k.b.meter.fighting = k.b.world.Self.InCombat },
	"partyEnd":    func(k *spike, r *spikeRecord) { k.b.partyEndEvent(r.inParty, r.member, r.now) },
	"reweighSpot": func(k *spike, r *spikeRecord) { k.b.reweighSpot() },
	"stay":        func(k *spike, r *spikeRecord) { k.b.stayEvent(r.ev, r.now) },
	"tail": func(k *spike, r *spikeRecord) {
		b := k.b
		switch {
		case !r.pvpAt.IsZero():
			if b.reactAt.IsZero() || r.pvpAt.Before(b.reactAt) {
				b.reactAt = r.pvpAt
			}
		case b.reactAt.IsZero() && salient(r.ev, k.self()):
			b.reactAt = r.now.Add(b.reactDelay())
		}
	},

	// Before World.Apply.
	"doors": func(k *spike, r *spikeRecord) {
		if k.b.doors != nil {
			k.b.doors.Observe(r.ev)
		}
	},
	"partyLead":    func(k *spike, r *spikeRecord) { k.b.partyLeadEvent(r.ev, r.now) },
	"valuableSale": func(k *spike, r *spikeRecord) { k.b.valuableSaleEvent(r.ev) },
	"handover":     func(k *spike, r *spikeRecord) { k.b.handoverEvent(r.ev, r.now) },
	"fare":         func(k *spike, r *spikeRecord) { k.b.fareEvent(r.ev) },
	"craftGive":    func(k *spike, r *spikeRecord) { k.b.craftGiveEvent(r.ev, r.now) },
	"karma":        func(k *spike, r *spikeRecord) { k.b.karmaEvent(r.ev, r.now) },
	"partyTrip":    func(k *spike, r *spikeRecord) { k.b.partyTripEvent(r.ev, r.now) },
	"recordDeath":  func(k *spike, r *spikeRecord) { k.b.recordDeath(r.ev, r.now) },
	"buffLapse":    func(k *spike, r *spikeRecord) { k.b.buffLapseEvent(r.ev, r.now) },

	// After it, between the template's.
	"pet":        func(k *spike, r *spikeRecord) { k.b.petEvent(r.ev) },
	"leader":     func(k *spike, r *spikeRecord) { k.b.leaderEvent(r.ev, r.now) },
	"slotParty":  func(k *spike, r *spikeRecord) { k.b.slotPartyEvent(r.ev, r.now) },
	"spotJoin":   func(k *spike, r *spikeRecord) { k.b.spotJoinEvent(r.ev, r.inParty) },
	"partyClaim": func(k *spike, r *spikeRecord) { k.b.partyClaimEvent(r.ev) },
	"invite":     func(k *spike, r *spikeRecord) { k.b.inviteEvent(r.ev) },
	"room":       func(k *spike, r *spikeRecord) { k.b.roomEvent(r.ev, r.now) },
	"earn":       func(k *spike, r *spikeRecord) { k.b.earnEvent(r.ev, r.now) },

	// The two features of the spike, one handler each for all their kinds.
	"spoil":  func(k *spike, r *spikeRecord) { k.b.spoilEvent(r.ev, r.now) },
	"corpse": func(k *spike, r *spikeRecord) { k.b.corpseEvent(r.ev, r.now) },
	"forgetSpoil": func(k *spike, r *spikeRecord) {
		delete(k.b.spoils, r.ev.(DeleteObject).ObjectID)
	},

	// The derived event: the fact is worked out once, and its list runs here.
	"castOutcome": func(k *spike, r *spikeRecord) {
		e := r.ev.(SystemMessage)
		if !k.b.castPending(r.now) {
			return
		}
		switch e.ID {
		case msgCannotBeUsed, msgNotEnoughHP, msgNotEnoughMP, msgInvalidTarget, msgCantSeeTarget:
			k.emit(spikeCastRefused{e.ID}, r.now)
		}
	},
	"castRefused": func(k *spike, r *spikeRecord) {
		k.b.castRefused(r.ev.(spikeCastRefused).message, r.now)
	},

	// The arms.
	"sessionEnd": func(k *spike, r *spikeRecord) {
		switch e := r.ev.(type) {
		case LeaveWorld:
			switch {
			case k.b.logout.commanded:
				r.end = ErrCommandedLogout
			case k.b.logout.requested:
				r.end = errLoggedOut
			default:
				r.end = ErrLeftWorld
			}
		case ServerClose:
			r.end = ErrServerClose
		case ConnLost:
			r.end = fmt.Errorf("%w: %w", ErrConnLost, e.err)
		}
	},
	"actionFailed": func(k *spike, r *spikeRecord) {
		k.b.engaged = 0
		k.b.lootFailed(r.now)
		if l := &k.b.logout; l.pending && !l.refused {
			l.refused = true
			if grace := r.now.Add(LogoutRefusalGrace); grace.Before(l.deadline) {
				l.deadline = grace
			}
		}
	},
	"raiseProposed": func(k *spike, r *spikeRecord) { k.b.raiseProposed(r.ev.(SystemMessage).ID, r.now) },
	"warehouse":     func(k *spike, r *spikeRecord) { k.b.warehouseEvent(r.ev, r.now) },
	"recipe":        func(k *spike, r *spikeRecord) { k.b.recipeEvent(r.ev, r.now) },
	"craft":         func(k *spike, r *spikeRecord) { k.b.craftEvent(r.ev, r.now) },
	"crystallize":   func(k *spike, r *spikeRecord) { k.b.crystallizeEvent(r.ev.(SystemMessage).ID, r.now) },
	"dyeRefused":    func(k *spike, r *spikeRecord) { k.b.dyeRefused(r.ev.(SystemMessage).ID, r.now) },
	"lootRefused":   func(k *spike, r *spikeRecord) { k.b.lootRefused(r.ev.(SystemMessage).ID, r.now) },
	"servitorRefused": func(k *spike, r *spikeRecord) {
		k.b.servitorRefused(r.ev.(SystemMessage).ID, r.now)
	},
	"order":           func(k *spike, r *spikeRecord) { k.b.orderEvent(r.ev, r.now) },
	"workshopOrder":   func(k *spike, r *spikeRecord) { k.b.workshopOrder(r.ev.(SystemMessage), r.now) },
	"signsMessage":    func(k *spike, r *spikeRecord) { k.b.signsMessage(r.ev.(SystemMessage).ID) },
	"shadowMessage":   func(k *spike, r *spikeRecord) { k.b.shadowMessage(r.ev.(SystemMessage).ID) },
	"exchangeMessage": func(k *spike, r *spikeRecord) { k.b.exchangeMessage(r.ev.(SystemMessage).ID) },
	"shotEnabled": func(k *spike, r *spikeRecord) {
		if e := r.ev.(ExAutoSoulShot); e.Enabled {
			delete(k.b.shotOff, e.TemplateID)
		}
	},
	"targetSelected": func(k *spike, r *spikeRecord) {
		e := r.ev.(MyTargetSelected)
		if e.ObjectID != k.b.engaged {
			k.b.engaged = 0
		}
		if e.ObjectID != k.self() && e.ObjectID != k.b.once.target {
			k.b.once = onceRecord{}
		}
	},
	"targetUnselected": func(k *spike, r *spikeRecord) {
		if r.ev.(TargetUnselected).ObjectID == k.self() {
			k.b.engaged = 0
			k.b.once = onceRecord{}
		}
	},
	"attackStopped": func(k *spike, r *spikeRecord) {
		if r.ev.(AutoAttackStop).ObjectID == k.self() {
			k.b.engaged = 0
		}
	},
	"threat": func(k *spike, r *spikeRecord) {
		if e := r.ev.(MoveToPawn); e.TargetID == k.self() {
			k.b.storeThreat(e.ObjectID)
		}
	},
	"waitType": func(k *spike, r *spikeRecord) {
		if e := r.ev.(ChangeWaitType); e.ObjectID == k.self() {
			k.b.toggledAt = time.Time{}
			if e.Type == WaitStanding {
				k.b.store.stoodAt = r.now
			}
		}
	},
	"loot": func(k *spike, r *spikeRecord) { k.b.lootEvent(r.ev, r.now) },
	"selfMoved": func(k *spike, r *spikeRecord) {
		if e, ok := k.ownTeleport(r); ok {
			k.b.anchor = e.Pos
			k.b.appearing = k.b.appearing || !e.Fast
			k.b.stayPause(r.now)
			k.b.spot.arrived = false
		}
	},
	"warpLanding": func(k *spike, r *spikeRecord) {
		if k.ownWarp(r) {
			k.b.landingUntil = time.Time{}
		}
	},
	"gatekeeperFlag": func(k *spike, r *spikeRecord) {
		r.gk = k.b.trip.v.active() && k.b.trip.step == tripGone
	},
	"arenaWarp": func(k *spike, r *spikeRecord) {
		if k.ownWarp(r) {
			k.b.arenaTeleported(r.now, r.gk)
		}
	},
	"siegeWarp": func(k *spike, r *spikeRecord) {
		if k.ownWarp(r) {
			k.b.siegeTeleported()
		}
	},
	"tripWarp": func(k *spike, r *spikeRecord) {
		if k.ownWarp(r) {
			k.b.tripTeleported(r.now)
		}
	},
	"shopWarp": func(k *spike, r *spikeRecord) {
		if k.ownWarp(r) {
			k.b.shop.teleported(r.now, k.b.supplyTrip.active())
		}
	},
	"shadowWarp": func(k *spike, r *spikeRecord) {
		if k.ownWarp(r) {
			k.b.shadowTeleported()
		}
	},
	"exchangeWarp": func(k *spike, r *spikeRecord) {
		if k.ownWarp(r) {
			k.b.exchangeTeleported()
		}
	},
	"supplyWarp": func(k *spike, r *spikeRecord) {
		if k.ownWarp(r) && k.b.supplyTeleported(r.now, r.gk) {
			k.b.townArrival()
		}
	},
	"userInfo": func(k *spike, r *spikeRecord) {
		if !k.b.landingUntil.IsZero() {
			k.b.landingUntil, k.b.nextTick = time.Time{}, r.now
		}
	},
	"revived": func(k *spike, r *spikeRecord) {
		if r.ev.(Revive).ObjectID == k.self() {
			k.b.restartedAt = time.Time{}
			k.b.armPrep()
		}
	},
	"swingLanded": func(k *spike, r *spikeRecord) {
		if e := r.ev.(Attack); e.AttackerID == k.self() {
			for _, h := range e.Hits {
				k.b.landed(h.TargetID, r.now)
			}
		}
	},
	"leaderHit": func(k *spike, r *spikeRecord) {
		switch e := r.ev.(type) {
		case Attack:
			if len(e.Hits) > 0 {
				k.b.leaderHit(e.AttackerID, e.Hits[0].TargetID, r.now)
			}
		case MagicSkillUse:
			k.b.leaderHit(e.CasterID, e.TargetID, r.now)
		}
	},
	"mateHit": func(k *spike, r *spikeRecord) {
		switch e := r.ev.(type) {
		case Attack:
			for _, h := range e.Hits {
				k.b.mateHit(e.AttackerID, h.TargetID, r.now)
			}
		case MagicSkillUse:
			k.b.mateHit(e.CasterID, e.TargetID, r.now)
		}
	},
	"standCaster": func(k *spike, r *spikeRecord) {
		if e, ok := k.ownCast(r); ok {
			k.b.standCaster(e)
		}
	},
	"onceCast": func(k *spike, r *spikeRecord) {
		if e, ok := k.ownCast(r); ok {
			k.b.onceCast(e, r.now)
		}
	},
	"servitorBuffStarted": func(k *spike, r *spikeRecord) {
		if e, ok := k.ownCast(r); ok {
			k.b.servitorBuffStarted(e, r.now)
		}
	},
	"castCool": func(k *spike, r *spikeRecord) {
		if e, ok := k.ownCast(r); ok {
			k.b.castCool(e, r.now)
		}
	},
	"castAnswered": func(k *spike, r *spikeRecord) {
		if _, ok := k.ownCast(r); ok {
			k.b.castAt = time.Time{}
		}
	},
	"inSight": func(k *spike, r *spikeRecord) {
		if e, ok := k.ownCast(r); ok && e.TargetID == k.b.unseen.id {
			k.b.unseen = unseenState{}
		}
	},
	"castLanded": func(k *spike, r *spikeRecord) {
		if e, ok := k.ownCast(r); ok {
			k.b.landed(e.TargetID, r.now.Add(e.HitTime))
		}
	},
	"servitorBuffCanceled": func(k *spike, r *spikeRecord) {
		k.b.servitorBuffCanceled(r.ev.(MagicSkillCanceled), r.now)
	},
	"disengage": func(k *spike, r *spikeRecord) {
		if r.ev.(Die).ObjectID == k.b.engaged {
			k.b.engaged = 0
		}
	},
	"reopen": func(k *spike, r *spikeRecord) {
		if spikeGone(r.ev) == k.b.opened {
			k.b.opened = 0
		}
	},
	"forgetOnce":   func(k *spike, r *spikeRecord) { k.b.forgetOnce(spikeGone(r.ev)) },
	"forgetSide":   func(k *spike, r *spikeRecord) { k.b.forgetSide(spikeGone(r.ev)) },
	"forgetTries":  func(k *spike, r *spikeRecord) { delete(k.b.tries, spikeGone(r.ev)) },
	"servitorDied": func(k *spike, r *spikeRecord) { k.b.servitorDied(r.ev.(Die).ObjectID, r.now) },
	"spotDied": func(k *spike, r *spikeRecord) {
		if r.ev.(Die).ObjectID == k.self() {
			k.b.diedAtSpot(r.now)
		}
	},
	"storeClose": func(k *spike, r *spikeRecord) {
		if r.ev.(Die).ObjectID == k.self() && k.b.store.active() {
			k.b.closeStore(r.now)
		}
	},
	"train":        func(k *spike, r *spikeRecord) { k.b.trainEvent(r.ev, r.now) },
	"tripPage":     func(k *spike, r *spikeRecord) { k.b.tripPage(r.ev.(NpcHtmlMessage), r.now) },
	"newbiePage":   func(k *spike, r *spikeRecord) { k.b.newbiePage(r.ev.(NpcHtmlMessage)) },
	"signsPage":    func(k *spike, r *spikeRecord) { k.b.signsPage(r.ev.(NpcHtmlMessage)) },
	"shadowPage":   func(k *spike, r *spikeRecord) { k.b.shadowPage(r.ev.(NpcHtmlMessage)) },
	"exchangePage": func(k *spike, r *spikeRecord) { k.b.exchangePage(r.ev.(NpcHtmlMessage)) },
	"classPage":    func(k *spike, r *spikeRecord) { k.b.classPage(r.ev.(NpcHtmlMessage)) },
	"olympiadPage": func(k *spike, r *spikeRecord) { k.b.olympiadPage(r.ev.(NpcHtmlMessage), r.now) },
	"dyePage":      func(k *spike, r *spikeRecord) { k.b.dyePage(r.ev.(NpcHtmlMessage)) },
	"shop":         func(k *spike, r *spikeRecord) { k.b.shopEvent(r.ev) },
	"heard":        func(k *spike, r *spikeRecord) { k.b.heard(r.ev.(CreatureSay), r.now) },
	"inspect": func(k *spike, r *spikeRecord) {
		if _, ok := r.ev.(ItemList); ok {
			k.b.answerInspect(r.now, false)
		}
	},
	"listGear": func(k *spike, r *spikeRecord) {
		if _, ok := r.ev.(ItemList); ok {
			k.b.noteShopGear()
		}
	},
	"shadowSeen": func(k *spike, r *spikeRecord) { k.b.shadowSeen(r.ev, r.now) },
	"signsInventory": func(k *spike, r *spikeRecord) {
		if u, ok := r.ev.(InventoryUpdate); ok {
			k.b.signsInventory(u)
		}
	},
	"shadowInventory": func(k *spike, r *spikeRecord) {
		if u, ok := r.ev.(InventoryUpdate); ok {
			k.b.shadowInventory(u)
		}
	},
	"exchangeInventory": func(k *spike, r *spikeRecord) {
		if u, ok := r.ev.(InventoryUpdate); ok {
			k.b.exchangeInventory(u)
		}
	},
	"buyInventory": func(k *spike, r *spikeRecord) {
		if _, ok := r.ev.(InventoryUpdate); ok {
			k.b.buyInventory()
		}
	},
	"changeGear": func(k *spike, r *spikeRecord) {
		if _, ok := r.ev.(InventoryUpdate); ok {
			k.b.noteShopGear()
		}
	},
	"dyeSettled":         func(k *spike, r *spikeRecord) { k.b.dyeSettled() },
	"market":             func(k *spike, r *spikeRecord) { k.b.marketEvent(r.ev) },
	"dyeList":            func(k *spike, r *spikeRecord) { k.b.dyeList(r.ev.(HennaEquipList)) },
	"signsList":          func(k *spike, r *spikeRecord) { k.b.signsList(r.ev.(MultiSellList)) },
	"shadowList":         func(k *spike, r *spikeRecord) { k.b.shadowList(r.ev.(MultiSellList)) },
	"exchangeList":       func(k *spike, r *spikeRecord) { k.b.exchangeListPage(r.ev.(MultiSellList)) },
	"dyeAnswered":        func(k *spike, r *spikeRecord) { k.b.dyeAnswered() },
	"enchantChosen":      func(k *spike, r *spikeRecord) { k.b.enchantChosen(r.ev.(ChooseInventoryItem)) },
	"enchantResult":      func(k *spike, r *spikeRecord) { k.b.enchantResult(r.ev.(EnchantResult), r.now) },
	"storeManageList":    func(k *spike, r *spikeRecord) { k.b.storeManageList(r.ev.(PrivateStoreManageListSell)) },
	"workshopManageList": func(k *spike, r *spikeRecord) { k.b.workshopManageList(r.ev.(RecipeShopManageList), r.now) },
	"buyManageList":      func(k *spike, r *spikeRecord) { k.b.buyManageList(r.ev.(PrivateStoreManageListBuy)) },
	"listing":            func(k *spike, r *spikeRecord) { k.b.readListing(r.ev.(PrivateStoreListSell), r.now) },
}

// spikeGone is the object a Die or a DeleteObject takes away.
func spikeGone(ev Event) int32 {
	switch e := ev.(type) {
	case Die:
		return e.ObjectID
	case DeleteObject:
		return e.ObjectID
	}
	return 0
}

// TestSpikeListNames holds the lists to their handlers: every name has one, no
// handler goes unlisted, and no event type has two entries.
func TestSpikeListNames(t *testing.T) {
	listed := map[string]bool{}
	types := map[reflect.Type]bool{}
	for _, kind := range spikeKinds {
		for _, name := range slices.Concat(kind.before(), kind.after()) {
			listed[name] = true
		}
		for _, ev := range kind.of {
			if types[reflect.TypeOf(ev)] {
				t.Errorf("%T has two entries", ev)
			}
			types[reflect.TypeOf(ev)] = true
		}
	}
	for _, names := range spikeDerived {
		for _, name := range names {
			listed[name] = true
		}
	}
	for name := range listed {
		if spikeHandlers[name] == nil {
			t.Errorf("listed %q has no handler", name)
		}
	}
	for name := range spikeHandlers {
		if !listed[name] {
			t.Errorf("handler %q is in no list", name)
		}
	}
}

// TestSpikeOrderSpecs runs the order specs that name the spoil and the corpse,
// unchanged, on the spike: each passes on the lists as declared and fails with
// its pair exchanged in them, so the lists are what runs and they carry the
// order. The driver is chosen by the environment, so each run is a process of
// its own.
func TestSpikeOrderSpecs(t *testing.T) {
	tests := []struct {
		spec, pair string
	}{
		{spec: "TestSpecOrderSpoilBeforeCastRefused", pair: "SystemMessage:spoil,castOutcome"},
		{spec: "TestSpecOrderCorpseBeforeCastRefused", pair: "SystemMessage:corpse,castOutcome"},
		{spec: "TestSpecOrderCorpseBeforeSpoilOnDie", pair: "Die:corpse,spoil"},
	}
	run := func(t *testing.T, spec, mode string) (string, error) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^"+spec+"$", "-test.v", "-test.count=1", "-test.timeout=5m")
		cmd.Env = append(os.Environ(), spikeEnv+"="+mode)
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		return out.String(), err
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			if out, err := run(t, tt.spec, "on"); err != nil || !strings.Contains(out, "--- PASS: "+tt.spec) {
				t.Errorf("on the spike: %v\n%s", err, out)
			}
			if out, err := run(t, tt.spec, tt.pair); err == nil || !strings.Contains(out, "--- FAIL: "+tt.spec) {
				t.Errorf("with %s exchanged: the spec did not fail (%v)\n%s", tt.pair, err, out)
			}
		})
	}
}
