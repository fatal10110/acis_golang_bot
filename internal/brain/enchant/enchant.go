package enchant

import (
	"cmp"
	"log/slog"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
)

// Action, Item and Point are botclient's, named here for the signatures.
type (
	Action = botclient.Action
	Item   = botclient.Item
	Point  = botclient.Point
)

// ErrandName is the errand's name, which the kernel's list takes (errandOrder). The status
// does not name it: the errand is counted.
const ErrandName = "enchant"

// replyTimeout is how long the rule waits for each answer: ChooseInventoryItem after the
// scroll's UseItem, EnchantResult after RequestEnchantItem, and the InventoryUpdate that
// shows the new level after a success (the server flushes it from its 333 ms ticker,
// task/inventoryupdates.go, so it may come before EnchantResult or after). A second copy of
// botclient's enchantReplyTimeout, the one the present brain keeps.
const replyTimeout = 5 * time.Second

// step is where the rule's exchange stands.
type step uint8

const (
	stepIdle step = iota
	// stepUsed: the scroll's UseItem went out; ChooseInventoryItem is awaited.
	stepUsed
	// stepChosen: the server selected the scroll; RequestEnchantItem goes out next.
	stepChosen
	// stepRequested: RequestEnchantItem went out; EnchantResult is awaited.
	stepRequested
	// stepSettling: a success came; the InventoryUpdate showing the target past its old
	// level is awaited.
	stepSettling
)

// Hooks are the answers of the features above enchant, which they set in their own wire
// calls; each nil one is that feature off.
type Hooks struct {
	// StoreActive reports whether a private store is opening or open (store's
	// storeState.active): no exchange starts while one is. false when the store is off.
	StoreActive func() bool
}

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: Risk and RetryAfter are read from its Enchant policy
	// when the rule runs.
	Persona *botclient.Persona
	// Cfg holds the travel map the gear templates and the towns are read from (nil: no
	// piece is known and the bot is in no town).
	Cfg *botclient.BrainConfig
	// Combat answers the bot's attackers; nil is the combat off, which has none.
	Combat *combat.Combat
	// Gear ranks the pieces (Worn, PieceScore) and holds the start while a gear UseItem
	// awaits its answer (Until); nil is the gear off: nothing is ranked, so nothing is
	// enchanted.
	Gear  *gear.Gear
	Hooks Hooks
	Log   *slog.Logger
}

// Enchant is the enchant errand of one bot, owned by the brain's goroutine.
type Enchant struct {
	d    Deps
	step step
	// scroll is the scroll template the exchange uses, target the item it enchants, at level
	// when planned.
	scroll, target int32
	level          uint16
	// waitUntil is when the awaited answer is given up on.
	waitUntil time.Time
	// retryAt is when the next exchange may start after one that could not finish.
	retryAt time.Time
	// towns are the travel map's towns, read once.
	towns []Point
}

// New is the enchant errand of the bot d describes.
func New(d Deps) *Enchant { return &Enchant{d: d} }

// Hooks are the hooks of the value, which the features above set in their own wire calls;
// nil on a nil receiver, the feature off, where there is nothing to set.
func (e *Enchant) Hooks() *Hooks {
	if e == nil {
		return nil
	}
	return &e.d.Hooks
}

// on reports whether the errand can run.
func (e *Enchant) on() bool { return e != nil && e.d.World != nil && e.d.Persona != nil }

// Active reports whether an exchange is under way: the scroll used or chosen, the request
// sent or its success settling. The present errandRunning counts it. Off: false.
func (e *Enchant) Active() bool { return e != nil && e.step != stepIdle }

// backOff ends the exchange and enchants nothing for dur.
func (e *Enchant) backOff(now time.Time, dur time.Duration) {
	e.step, e.scroll, e.target, e.level, e.waitUntil = stepIdle, 0, 0, 0, time.Time{}
	e.retryAt = now.Add(dur)
}

// reset ends the exchange with no back-off.
func (e *Enchant) reset() {
	e.step, e.scroll, e.target, e.level, e.waitUntil = stepIdle, 0, 0, 0, time.Time{}
	e.retryAt = time.Time{}
}

// Sent moves the exchange on with the packet that went out at now (the sent hook
// enchSent): the planned scroll's UseItem, then RequestEnchantItem. Off: nothing.
func (e *Enchant) Sent(a Action, now time.Time) {
	if e == nil {
		return
	}
	switch {
	case e.step == stepIdle && e.scroll != 0 && a.Kind() == botclient.ActUseItem && a.Item() == e.scroll:
		e.step, e.waitUntil = stepUsed, now.Add(replyTimeout)
	case e.step == stepChosen && a.Kind() == botclient.ActEnchant:
		e.step, e.waitUntil = stepRequested, now.Add(replyTimeout)
	}
}

// Chosen takes the ChooseInventoryItem the scroll's UseItem asked for (the handler
// enchantChosen). Off: nothing.
func (e *Enchant) Chosen(ev botclient.ChooseInventoryItem) {
	if e != nil && e.step == stepUsed && ev.ScrollItemID == e.scroll {
		e.step, e.waitUntil = stepChosen, time.Time{}
	}
}

// Result takes the EnchantResult of the request (the handler enchantResult): a success
// waits for the inventory to show the new level, anything else ends the exchange for
// RetryAfter. Off: nothing.
func (e *Enchant) Result(ev botclient.EnchantResult, now time.Time) {
	if !e.on() {
		return
	}
	if e.step == stepChosen && ev.Code == botclient.EnchantCancelled {
		// A move, bypass, trade or warehouse of a higher rule cancelled the selection
		// (network/movement.go cancelActiveEnchant): a request now would go unanswered. A
		// cancel while stepUsed belongs to an older selection.
		e.backOff(now, e.d.Persona.Enchant.RetryAfter)
		return
	}
	if e.step != stepRequested {
		return
	}
	if ev.Code != botclient.EnchantSuccess {
		e.backOff(now, e.d.Persona.Enchant.RetryAfter)
		return
	}
	e.step, e.waitUntil = stepSettling, now.Add(replyTimeout)
}

// enchantAction enchants it with the selected scroll.
func enchantAction(it Item) Action {
	var a Action
	a.SetKind(botclient.ActEnchant)
	a.SetPayload(botwire.EncodeRequestEnchantItem(it.ObjectID))
	a.SetItem(it.TemplateID)
	return a
}

// Rule is rule "enchant": the bot enchants the gear it wears with the enchant scrolls it
// carries (docs/items.md section 10), in town (InTown), out of combat, standing, with no
// attacker, no private store and no trade open, the weapon first, then the armor piece
// whose next level adds the most score (plan), each only while below the safe level unless
// Risk is set. One exchange at a time: the scroll's UseItem, then ChooseInventoryItem;
// RequestEnchantItem, then EnchantResult; after a success the InventoryUpdate showing the
// new level, so the next plan reads it. Each answer is waited for replyTimeout; a silence
// or a result other than a success ends the exchange for RetryAfter.
// Pacing: UseItem and RequestEnchantItem have no server flood protector
// (network/client_dispatch.go); the rule sends one of them per answer it waits for, the
// frame pacer bounds the frames, and RetryAfter spaces the exchanges that could not
// finish. Off: no match.
func (e *Enchant) Rule(now time.Time) (Action, bool) {
	if !e.on() {
		return Action{}, false
	}
	retry := e.d.Persona.Enchant.RetryAfter
	switch e.step {
	case stepUsed, stepRequested:
		if now.Before(e.waitUntil) {
			return Action{}, true
		}
		e.backOff(now, retry)
		return Action{}, false
	case stepChosen:
		// The server holds the scroll selected until a request comes (it refuses a logout
		// meanwhile, network/exitguard.go): send it while the target is the one planned, at
		// the level planned. With the target gone, send it anyway: the server cancels the
		// selection and answers EnchantResult(2) (enchant/service.go EnchantItem, Cancel).
		// With the level changed, send nothing, since the scroll would go past the plan; a
		// later move cancels the selection.
		it, ok := e.d.World.Inventory.Items[e.target]
		if !ok {
			return enchantAction(Item{ObjectID: e.target}), true
		}
		if it.Enchant != e.level {
			e.backOff(now, retry)
			return Action{}, false
		}
		return enchantAction(it), true
	case stepSettling:
		if it, ok := e.d.World.Inventory.Items[e.target]; ok && it.Enchant == e.level {
			if now.Before(e.waitUntil) {
				return Action{}, true
			}
			e.backOff(now, retry)
			return Action{}, false
		}
		// The inventory shows the new level (or the piece gone): the next plan reads it.
		e.reset()
	}
	if now.Before(e.retryAt) || !e.free(now) {
		return Action{}, false
	}
	scroll, target, ok := e.plan()
	if !ok {
		return Action{}, false
	}
	e.scroll, e.target, e.level = scroll.TemplateID, target.ObjectID, target.Enchant
	return useItemAction(scroll), true
}

// free reports whether the bot may start an enchant: in town, out of combat, standing,
// with no attacker, no private store, no trade open and no gear UseItem awaiting its
// answer.
func (e *Enchant) free(now time.Time) bool {
	s := &e.d.World.Self
	return !s.InCombat && !s.Sitting && s.HP > 0 && len(e.d.Combat.Attackers(now)) == 0 && !e.storeActive() &&
		!e.d.World.Trade.Open() && !now.Before(e.d.Gear.Until()) && e.InTown(now)
}

// storeActive reports whether a private store is opening or open.
func (e *Enchant) storeActive() bool {
	return e.d.Hooks.StoreActive != nil && e.d.Hooks.StoreActive()
}

// useItemAction uses it: the scroll's UseItem. It leaves Object unset, so the gear's own
// sent hook, which marks the UseItem of a worn piece by its object, does not take it.
func useItemAction(it Item) Action {
	var a Action
	a.SetKind(botclient.ActUseItem)
	a.SetPayload(botwire.EncodeUseItem(it.ObjectID))
	a.SetItem(it.TemplateID)
	return a
}

// capOf is the level the bot enchants worn item it up to, excluded: the safe level of its
// body part, or no cap with Risk.
func (e *Enchant) capOf(it Item) int {
	switch {
	case e.d.Persona.Enchant.Risk:
		return 1 << 16
	case it.BodySlot == botclient.PartFullArmor:
		return botclient.EnchantSafeMaxFull
	}
	return botclient.EnchantSafeMax
}

// plan is the next enchant: a scroll the bot carries and the worn piece it goes on, of the
// scroll's grade and kind, below its cap (capOf). The weapon goes first, then the armor
// piece (shield and jewelry included) whose next level adds the most score
// (Gear.PieceScore: the model's value gain of the enchant gain, else StatWeights), the body
// piece first on a tie. Plain and crystal scrolls go before blessed ones, each by template
// id. With no gear (nil Gear, no travel map) there is no piece to rank.
func (e *Enchant) plan() (scroll, target Item, ok bool) {
	if e.d.Cfg == nil || e.d.Cfg.Travel == nil {
		return Item{}, Item{}, false
	}
	items := e.d.Cfg.Travel.Gear()
	w := e.d.Gear.Worn()
	type cand struct {
		it     Item
		weapon bool
		grade  int32
		gain   float64
		slot   botclient.GearSlot
	}
	var targets []cand
	for _, it := range e.d.World.Inventory.Items {
		if !it.Equipped || !botclient.Enchantable(it.TemplateID) || int(it.Enchant) >= e.capOf(it) {
			continue
		}
		g, known := items[it.TemplateID]
		if !known || g.Grade() <= 0 {
			continue
		}
		next := it
		next.Enchant++
		s := botclient.SlotOf(it.BodySlot)
		gain := e.d.Gear.PieceScore(&w, &g, next) - e.d.Gear.PieceScore(&w, &g, it)
		targets = append(targets, cand{it: it, weapon: s == botclient.SlotWeapon, grade: g.Grade(), gain: gain, slot: s})
	}
	slices.SortFunc(targets, func(x, y cand) int {
		return cmp.Or(-cmpBool(x.weapon, y.weapon), -cmp.Compare(x.gain, y.gain), cmp.Compare(x.slot, y.slot), cmp.Compare(x.it.ObjectID, y.it.ObjectID))
	})
	var scrolls []Item
	for _, it := range e.d.World.Inventory.Items {
		if _, _, is := botclient.EnchantScroll(it.TemplateID); is && it.Count > 0 {
			scrolls = append(scrolls, it)
		}
	}
	slices.SortFunc(scrolls, func(x, y Item) int {
		return cmp.Or(cmpBool(botclient.EnchantBlessed(x.TemplateID), botclient.EnchantBlessed(y.TemplateID)),
			cmp.Compare(x.TemplateID, y.TemplateID), cmp.Compare(x.ObjectID, y.ObjectID))
	})
	for _, t := range targets {
		for _, sc := range scrolls {
			if weapon, grade, _ := botclient.EnchantScroll(sc.TemplateID); weapon == t.weapon && grade == t.grade {
				return sc, t.it, true
			}
		}
	}
	return Item{}, Item{}, false
}

// cmpBool orders false before true.
func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}
