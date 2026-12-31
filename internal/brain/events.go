package brain

// The event lists (docs/new-brain.md section 4; docs/composition.md NB3): for
// each event kind two ordered lists of handler names, one run before
// World.Apply and one after it, all in this file, as the rule order is. The
// order of a name in a list is a contract (docs/brain-orders.md); a feature
// supplies the handler a name stands for, and a name no feature of the
// persona supplies is absent from the list the kernel runs.
//
// Every kind's two lists start from one template of seven slots. A kind
// fills a slot with entries of its own, so a kind added later holds all
// seven and a kind with no entry below runs the template alone.

import (
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// kindLists is the lists of the event kinds in of: each slot of the template
// holds the entries the kinds have of their own.
//
// The template's names are the handlers that run on every kind. Before
// World.Apply they are the meter, the walker's own expiry (walk), the party
// captured (holdParty), enteredDead, the death penalty's mark (deathMark);
// after it the trail, the penalty's log, the PvP reaction (pvp), the fight
// meter, the party's end, the spot's weight (reweighSpot) and the stay. The
// thirteenth is the tail, which reads what the record holds once the arm has
// run: the kernel runs it after the lists and the arms (events in run.go), so
// it is no name here.
//
// A template entry that also works on one kind is split: its every-kind part
// is the template name, and its part for the kind an entry of that kind's
// list, at the slot the template name has (meterInventory for the meter,
// walkAnswer for walk, deathLog for deathMark).
type kindLists struct {
	of []botclient.Event
	// Before World.Apply: the slot after the captures, the one after
	// enteredDead, and the one after the death penalty's mark.
	early, dying, marked []string
	// After it: the slot after the trail and the penalty's log, the one after
	// the PvP reaction and the fight meter, the one after the party's end, and
	// the arm, which follows the spot's weight and the stay.
	applied, fought, ended, arm []string
}

func (k kindLists) before() []string {
	return slices.Concat([]string{"meter", "walk", "holdParty"}, k.early,
		[]string{"enteredDead"}, k.dying,
		[]string{"deathMark"}, k.marked)
}

func (k kindLists) after() []string {
	return slices.Concat([]string{"trail", "penaltyLog"}, k.applied,
		[]string{"pvp", "fightMeter"}, k.fought,
		[]string{"partyEnd"}, k.ended,
		[]string{"reweighSpot", "stay"}, k.arm)
}

// inventoryArm is the arm the four inventory kinds share: a handler on it
// declares all four and reads which one it has.
var inventoryArm = []string{
	"inspect", "listGear", "shadowSeen", "signsInventory", "shadowInventory", "exchangeInventory",
	"buyInventory", "noteShopGear", "changeGear", "dyeSettled", "shop", "market", "order", "warehouse",
}

// eventKinds are the kinds with entries of their own, in the order of
// Brain.handle (internal/botclient/brain.go) as docs/brain-orders.md fixes it.
// Any other event type runs the template alone. A kind the arms of run.go own
// (LeaveWorld, ServerClose, ConnLost, the landing a UserInfo ends) has none.
var eventKinds = []kindLists{
	{of: []botclient.Event{botclient.ActionFailed{}}, arm: []string{"engaged", "lootFailed"}},
	{
		of:     []botclient.Event{botclient.SystemMessage{}},
		early:  []string{"walkAnswer", "partyLead", "handover", "fare", "craftGive"},
		fought: []string{"leader"},
		ended:  []string{"invite", "room"},
		arm: []string{
			// Spoil and corpse before castOutcome, which emits castRefused:
			// a refusal of Sweeper counts only while its cast is in flight,
			// and castRefused ends the cast in flight on 109.
			"spoil", "corpse", "castOutcome",
			"raiseProposed", "shop", "warehouse", "recipe", "craft", "crystallize", "dyeRefused", "lootRefused",
			"servitorRefused", "order", "workshopOrder", "signsMessage", "shadowMessage", "exchangeMessage",
		},
	},
	{of: []botclient.Event{botclient.ExAutoSoulShot{}}, arm: []string{"shotEnabled"}},
	{of: []botclient.Event{botclient.MyTargetSelected{}}, arm: []string{"engaged", "once"}},
	{of: []botclient.Event{botclient.TargetUnselected{}}, arm: []string{"engaged", "once"}},
	{of: []botclient.Event{botclient.AutoAttackStop{}}, arm: []string{"engaged"}},
	{of: []botclient.Event{botclient.MoveToPawn{}}, arm: []string{"threat"}},
	{of: []botclient.Event{botclient.ChangeWaitType{}}, arm: []string{"toggled", "stoodAt"}},
	{of: []botclient.Event{botclient.MoveToLocation{}, botclient.StopMove{}}, early: []string{"walkAnswer"}},
	{
		of:     []botclient.Event{botclient.TeleportToLocation{}},
		early:  []string{"walkAnswer"},
		dying:  []string{"partyTrip"},
		fought: []string{"leader"},
		arm:    []string{"loot", "ownWarp"},
	},
	{of: []botclient.Event{botclient.Revive{}}, arm: []string{"revived"}},
	{of: []botclient.Event{botclient.Attack{}}, arm: []string{"earn", "swingLanded", "leaderHit", "mateHit", "loot"}},
	{of: []botclient.Event{botclient.MagicSkillUse{}}, arm: []string{"earn", "ownCast", "leaderHit", "mateHit", "loot"}},
	{of: []botclient.Event{botclient.MagicSkillCanceled{}}, arm: []string{"servitorBuffCanceled", "raisedCut"}},
	{of: []botclient.Event{botclient.DropItem{}, botclient.SpawnItem{}, botclient.GetItem{}}, arm: []string{"loot"}},
	{
		of:     []botclient.Event{botclient.Die{}},
		dying:  []string{"karma"},
		marked: []string{"deathLog", "recordDeath", "stayDeath"},
		arm: []string{
			// Corpse before spoil, which forgets the spoil marks of the dead.
			"earn", "engaged", "opened", "forgetOnce", "forgetSide", "servitorDied",
			"corpse", "spoil", "spotDied", "storeClose",
		},
	},
	{
		of:    []botclient.Event{botclient.DeleteObject{}},
		dying: []string{"karma"},
		arm:   []string{"earn", "loot", "tries", "forgetSpoil", "corpse", "opened", "forgetOnce", "forgetSide"},
	},
	{of: []botclient.Event{botclient.NpcHtmlMessage{}}, early: []string{"walkAnswer"}, arm: []string{
		"train", "tripPage", "newbiePage", "signsPage", "shadowPage", "exchangePage", "classPage",
		"olympiadPage", "dyePage", "shop", "warehouse",
	}},
	{of: []botclient.Event{botclient.AcquireSkillList{}, botclient.AcquireSkillInfo{}, botclient.AcquireSkillDone{}}, arm: []string{"train"}},
	{of: []botclient.Event{botclient.CreatureSay{}}, arm: []string{"heard"}},
	{of: []botclient.Event{botclient.BuyList{}, botclient.SellList{}, botclient.ItemList{}}, arm: inventoryArm},
	{of: []botclient.Event{botclient.InventoryUpdate{}}, early: []string{"meterInventory"}, arm: inventoryArm},
	{of: []botclient.Event{botclient.WarehouseDepositList{}, botclient.WarehouseWithdrawList{}}, arm: []string{"warehouse"}},
	{of: []botclient.Event{botclient.RecipeBookItemList{}}, arm: []string{"recipe"}},
	{of: []botclient.Event{botclient.RecipeItemMakeInfo{}}, arm: []string{"craft"}},
	{of: []botclient.Event{botclient.HennaEquipList{}}, arm: []string{"dyeList"}},
	{of: []botclient.Event{botclient.MultiSellList{}}, arm: []string{"signsList", "shadowList", "exchangeList"}},
	{of: []botclient.Event{botclient.HennaInfo{}}, arm: []string{"dyeAnswered"}},
	{of: []botclient.Event{botclient.ChooseInventoryItem{}}, arm: []string{"enchantChosen"}},
	{of: []botclient.Event{botclient.EnchantResult{}}, arm: []string{"enchantResult"}},
	{of: []botclient.Event{botclient.PrivateStoreManageListSell{}}, arm: []string{"storeManageList"}},
	{of: []botclient.Event{botclient.RecipeShopManageList{}}, arm: []string{"workshopManageList"}},
	{of: []botclient.Event{botclient.PrivateStoreManageListBuy{}}, arm: []string{"buyManageList"}},
	{of: []botclient.Event{botclient.PrivateStoreListSell{}}, arm: []string{"market", "listing"}},
	{of: []botclient.Event{botclient.PrivateStoreListBuy{}}, arm: []string{"market"}},
	{of: []botclient.Event{botclient.RecipeShopSellList{}, botclient.RecipeShopItemInfo{}}, arm: []string{"order"}},
	{of: []botclient.Event{botclient.JoinParty{}}, early: []string{"partyLead"}},
	{of: []botclient.Event{botclient.SendTradeDone{}}, early: []string{"valuableSale", "handover", "fare", "craftGive"}},
	{of: []botclient.Event{botclient.PartySpelled{}}, marked: []string{"buffLapse"}},
	{of: []botclient.Event{botclient.PetInfo{}}, applied: []string{"pet"}},
	{of: []botclient.Event{botclient.CharInfo{}}, fought: []string{"leader"}},
	{of: []botclient.Event{botclient.PartySmallWindowAll{}}, fought: []string{"leader", "slotParty", "spotJoin"}},
	{of: []botclient.Event{botclient.PartySmallWindowAdd{}}, fought: []string{"leader", "slotParty"}},
	{of: []botclient.Event{botclient.PartySmallWindowDelete{}}, early: []string{"partyLead"}, fought: []string{"leader", "slotParty"}},
	{
		of:     []botclient.Event{botclient.PartySmallWindowDeleteAll{}},
		early:  []string{"partyLead"},
		fought: []string{"leader", "slotParty"},
		ended:  []string{"partyClaim"},
	},
	{of: []botclient.Event{botclient.TradeStart{}}, ended: []string{"invite"}},
	{of: []botclient.Event{botclient.PartyMatchList{}, botclient.PartyMatchDetail{}, botclient.ExClosePartyRoom{}}, ended: []string{"room"}},
}

// derivedList is the list of a derived event (the types of facts/events.go).
// A derived event takes no template: it runs only its own list, at the point
// a handler of the event that caused it emits it (emit), inside that
// event's list.
type derivedList struct {
	of    any
	names []string
}

var derivedKinds = []derivedList{
	// castOutcome emits it from the SystemMessage list, between its
	// handlers: it works out the refusal of the cast in flight and its list
	// runs at once.
	{of: facts.CastRefused{}, names: []string{"castRefused"}},
	// combat's ownCast emits it for the bot's own MagicSkillUse. standCaster
	// and onceCast come before castAt's clear: the cast's end reads what they
	// wrote.
	{of: facts.OwnCastAnswered{}, names: []string{
		"standCaster", "onceCast", "servitorBuffStarted", "castCool", "castAt", "unseen", "castLanded",
		"spoil", "corpse",
	}},
	// walk's ownWarp emits it for the bot's own TeleportToLocation: the
	// anchor and the spot's pause hold for a correction in place too, the rest
	// only behind a loading screen (OwnWarp.Fast), each handler reading it.
	// The gatekeeper flag is read before tripWarp ends the trip.
	{of: facts.OwnWarp{}, names: []string{
		"anchor", "stayPause", "spotArrived", "gatekeeperFlag", "trainWarp", "arenaWarp", "siegeWarp", "supplyWarp",
		"tripWarp", "shopWarp", "shadowWarp", "exchangeWarp", "dyesWarp",
		"raisedWarp",
	}},
	// spots emits it when a spot is claimed after a landing: the trip's onward
	// count ends.
	{of: facts.SpotClaimed{}, names: []string{"onwardEnd"}},
	// supplytrip emits it on a supply trip's arrival in town; the features that
	// start their town work take it (they are not written yet: the names are absent
	// until then): the half-speed stash, the recipe project, the customer chain, the
	// second armor set's fetch and the hand-over.
	{of: facts.TownArrived{}, names: []string{"stashArrival", "projectArrival", "chainArrival", "gearArrival", "handoverArrival"}},
	// the warehouse emits one of these from its rule when a private request of the
	// source ended at a keeper with no private link (the keeper is marked): the
	// source asks again for the next one (names absent until the features are
	// written).
	{of: facts.ProjectUnlinked{}, names: []string{"projectUnlinked"}},
	{of: facts.ChainUnlinked{}, names: []string{"chainUnlinked"}},
	{of: facts.SetFetchUnlinked{}, names: []string{"gearUnlinked"}},
	// the shop emits it from its inventory handler when a spellbook a trainer asked
	// for arrived; training's handler takes it.
	{of: facts.BookBought{}, names: []string{"booksBought"}},
	// classchange emits it when the bot's class changed under its visit: the
	// trainer's visit is due at once (training's trainClassChanged; a name no
	// feature registered is dropped).
	{of: facts.ClassChanged{}, names: []string{"trainClassChanged"}},
	// orders emits it; the kernel's own handler takes it.
	{of: facts.LogoutOrdered{}, names: []string{"logoutOrdered"}},
}

// anyHandler is a registered handler: the event or the derived value it
// reads is the one its declared kinds name.
type anyHandler func(ev any, now time.Time)

// eventHandler is what a feature registers under a name, and the kinds it
// declares it reads.
type eventHandler struct {
	fn anyHandler
	// every is a handler of the template: it runs on every kind and declares
	// no kind of its own.
	every bool
	reads map[reflect.Type]struct{}
}

// eventLists holds the handlers the features registered and the lists the
// kernel resolved from the names: the brain's goroutine reads and writes it
// only.
type eventLists struct {
	handlers map[string]eventHandler
	// before and after are the resolved lists of the kinds eventKinds names;
	// plainBefore and plainAfter the template alone, for any other kind.
	before, after           map[reflect.Type][]handler
	plainBefore, plainAfter []handler
	// derived are the lists of the derived events.
	derived map[reflect.Type][]anyHandler
}

func (l *eventLists) add(name string, h eventHandler) {
	if name == "" || h.fn == nil {
		panic("brain: a handler needs a name and a function")
	}
	if _, dup := l.handlers[name]; dup {
		panic(fmt.Sprintf("brain: handler %q is registered twice", name))
	}
	if l.handlers == nil {
		l.handlers = map[string]eventHandler{}
	}
	l.handlers[name] = h
}

// handle registers fn under name, a name some event list or derived list
// holds, with the kinds it reads: each a value of an event type or of a
// derived event type. The name sits in the list of every one of those kinds
// and of no other (a test holds the lists to it). It panics at construction
// for a name used twice.
func (b *Brain) handle(name string, fn anyHandler, reads ...any) {
	b.gated("the handler " + name)
	set := make(map[reflect.Type]struct{}, len(reads))
	for _, r := range reads {
		set[reflect.TypeOf(r)] = struct{}{}
	}
	b.lists.add(name, eventHandler{fn: fn, reads: set})
}

// handleEvery registers a handler of the template, which runs on every kind.
func (b *Brain) handleEvery(name string, fn handler) {
	b.gated("the handler " + name)
	b.lists.add(name, eventHandler{fn: func(ev any, now time.Time) { fn(ev.(botclient.Event), now) }, every: true})
}

// handleKind registers fn under name as a handler of the one kind E, event
// or derived.
func handleKind[E any](b *Brain, name string, fn func(E, time.Time)) {
	b.handle(name, func(ev any, now time.Time) { fn(ev.(E), now) }, *new(E))
}

// listEvents resolves the lists of eventKinds and derivedKinds against the
// handlers the features registered, drops the names none registered (a
// feature that is off), and installs them as the brain's before and after
// seams. The kernel's own handlers join the features' first.
func (b *Brain) listEvents() {
	handleKind(b, "logoutOrdered", b.logoutOrdered)
	b.lists.resolve(eventKinds, derivedKinds)
	b.before, b.after = b.lists.beforeOf, b.lists.afterOf
}

// resolve builds the resolved lists of kinds and of derived from the
// registered handlers.
func (l *eventLists) resolve(kinds []kindLists, derived []derivedList) {
	l.before, l.after = map[reflect.Type][]handler{}, map[reflect.Type][]handler{}
	l.derived = map[reflect.Type][]anyHandler{}
	for _, k := range kinds {
		before, after := l.eventList(k.before()), l.eventList(k.after())
		for _, ev := range k.of {
			t := reflect.TypeOf(ev)
			if _, dup := l.before[t]; dup {
				panic(fmt.Sprintf("brain: %T has two entries in the event lists", ev))
			}
			l.before[t], l.after[t] = before, after
		}
	}
	l.plainBefore, l.plainAfter = l.eventList(kindLists{}.before()), l.eventList(kindLists{}.after())
	for _, d := range derived {
		t := reflect.TypeOf(d.of)
		if _, dup := l.derived[t]; dup {
			panic(fmt.Sprintf("brain: %T has two derived lists", d.of))
		}
		var hs []anyHandler
		for _, name := range d.names {
			if h, ok := l.handlers[name]; ok {
				hs = append(hs, h.fn)
			}
		}
		l.derived[t] = hs
	}
}

// eventList is the handlers names stand for, in order, without the names no
// feature registered.
func (l *eventLists) eventList(names []string) []handler {
	var hs []handler
	for _, name := range names {
		if h, ok := l.handlers[name]; ok {
			fn := h.fn
			hs = append(hs, func(ev botclient.Event, now time.Time) { fn(ev, now) })
		}
	}
	return hs
}

// beforeOf and afterOf are the seams of run.go: the list of ev's kind.
func (l *eventLists) beforeOf(ev botclient.Event) []handler { return l.of(l.before, l.plainBefore, ev) }

func (l *eventLists) afterOf(ev botclient.Event) []handler { return l.of(l.after, l.plainAfter, ev) }

func (l *eventLists) of(lists map[reflect.Type][]handler, plain []handler, ev botclient.Event) []handler {
	if hs, ok := lists[reflect.TypeOf(ev)]; ok {
		return hs
	}
	return plain
}
