package multisell

import (
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// Action, Item, Worn and Point are botclient's, named here for the signatures.
type (
	Action = botclient.Action
	Item   = botclient.Item
	Worn   = botclient.Worn
	Point  = botclient.Point
)

const (
	// shopRetry is how soon after a visit that traded the next may start (botclient's
	// shopRetry).
	shopRetry = 5 * time.Minute
	// shadowRest is how long the rental rests after a visit that rented nothing (a
	// refusal, a list that never came, a merchant not there): a supply trip it sent to
	// town does not go again at once (MultisellTown).
	shadowRest = 30 * time.Minute
	// exchangeRest is how long the exchange rests after a visit that traded nothing.
	exchangeRest = 30 * time.Minute
)

// Hooks are what the multisell feature reads from the features above it
// (docs/new-brain.md section 5), set by the feature that owns each in its own wire and
// read when asked. A nil one is that feature off, and its comment gives the answer.
type Hooks struct {
	// MarketPrice is the market's price of template id: the cheapest live sell
	// listing (market's marketPrice). nil, or 0: no price, so a row that takes a piece
	// or a crystal the bot lacks is unpriced (no price, no plan).
	MarketPrice func(id int32) int64
	// FreeCrystals are the carried units of crystal t past what a workshop's learned
	// targets take of it (store's freeCrystals): the units an exchange may take. nil:
	// every carried unit is free.
	FreeCrystals func(t int32) int64
	// CrystalBatch is the workshop's Crystal C batch (crafting's crystalExchange,
	// #982): a dual made to crystallize, an Offer with Batch set, or false for none.
	// nil: none.
	CrystalBatch func() (Offer, bool)
}

// Deps is what New takes. A nil lower package is that feature off.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the travel map the lists, the spawns and the prices are read from, and
	// the party slot.
	Cfg *botclient.BrainConfig
	// Clock is the brain's clock: MultisellTown asks for the rests and the shuns
	// without a now.
	Clock botclient.Clock
	// Build is the kernel's build fact (the class's gear entry); nil is the zero build.
	Build func() facts.Build
	// Visitor picks the NPC and takes the visit on to its page; Recorder records the
	// give-ups; Walker is told of the talk to the NPC.
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	Walker   *walk.Walker
	// Gear weighs and prices what the rental and the exchange wear and buy, Shop is the
	// gear tier's floor. Each is nil-safe: nil is that feature off.
	Gear *gear.Gear
	Shop *shop.Shop
	// Following reports whether the bot was told to follow a commander (orders): such
	// a bot takes no trip for a list's NPC. nil is not told.
	Following func() bool
	// Log carries the lines "exchange: not ready", "exchange: traded" and "shadow:
	// rented"; Metrics counts the blockers. Either nil is none.
	Log     *slog.Logger
	Metrics *botmetrics.Bot
}

// Multisell is the shadow weapon rental (rule "shadow") and the gear exchange (rule
// "exchange") of one bot: two errands that visit an NPC opening a multisell list and
// trade there (docs/multisell.md, D58). It is owned by the brain goroutine. The two
// are separate rules and separate errands, each with its visit, its rests and its
// shunned NPCs; they share what the exchange's keep set and the gear plan read.
type Multisell struct {
	d     Deps
	hooks Hooks
	rent  shadowErrand
	ex    exchangeErrand
	// asking is set while KeepsFallback runs: Planned answers none.
	asking bool
	// held is the object id KeepsFallback last named with a weapon worn, the weapon held
	// still once the slot is empty (HeldBare); 0 for none. It stays while that object is
	// worn itself, so it is held again if it is taken off.
	held int32
}

// New is the multisell feature of the bot d describes.
func New(d Deps) *Multisell {
	return &Multisell{
		d:    d,
		rent: shadowErrand{shunned: make(kit.Holds[int32])},
		ex:   exchangeErrand{shunned: make(kit.Holds[int32])},
	}
}

// Hooks are the hooks of the features above, for them to set. nil on a nil Multisell:
// that feature is off.
func (m *Multisell) Hooks() *Hooks {
	if m == nil {
		return nil
	}
	return &m.hooks
}

// on reports whether the feature holds what it reads: a world, a persona, a
// configuration and a clock.
func (m *Multisell) on() bool {
	return m != nil && m.d.World != nil && m.d.Persona != nil && m.d.Cfg != nil && m.d.Clock != nil
}

// runs reports whether a rule can run: it walks to an NPC and talks to it, which takes
// the visitor, the walker and the recorder.
func (m *Multisell) runs() bool {
	return m.on() && m.d.Visitor != nil && m.d.Walker != nil && m.d.Recorder != nil
}

// travel is the travel map, nil for none.
func (m *Multisell) travel() *botclient.TravelMap { return m.d.Cfg.Travel }

// class is the bot's class's gear entry.
func (m *Multisell) class() botclient.GearClass {
	if m.d.Build == nil {
		return botclient.GearClass{}
	}
	return view.GearClass(m.d.Build())
}

// carried is how many units of template id the bot carries.
func (m *Multisell) carried(id int32) int32 { return view.Carried(m.d.World, id) }

// left is the adena the bot carries past the gear tier's floor.
func (m *Multisell) left() int64 {
	return int64(m.carried(adenaID)) - m.d.Shop.Floor(needs.TierGear)
}

// marketPrice is the market's price of template id, 0 for none.
func (m *Multisell) marketPrice(id int32) int64 {
	if m.hooks.MarketPrice == nil {
		return 0
	}
	return m.hooks.MarketPrice(id)
}

// freeCrystals are the carried units of crystal t an exchange may take.
func (m *Multisell) freeCrystals(t int32) int64 {
	if m.hooks.FreeCrystals == nil {
		return view.CarriedLoose(m.d.World, t)
	}
	return m.hooks.FreeCrystals(t)
}

// worn is what the bot wears now (gear's).
func (m *Multisell) worn() Worn { return m.d.Gear.Worn() }

// giveUp records that errand e's visit stopped at st, and why.
func (m *Multisell) giveUp(e errand.ID, st errand.Step, why errand.Reason) {
	m.d.Recorder.GiveUp(e, st, why)
}

// talkAction is a click that talks to the NPC id selected, from from: a copy of
// errand's and sevensigns's.
func talkAction(id int32, from Point) Action {
	var a Action
	a.SetKind(botclient.ActTalk)
	a.SetPayload(botwire.EncodeAction(id, from))
	a.SetObject(id)
	return a
}

// talk talks to the visit's NPC again once the trip lost the list in silence
// (Talk): neither page links the list, and the server accepts the bypass only as a
// link of the last page it sent. The talk also keeps the NPC the server's last
// selected one, whose list a MultiSellChoose must match. It reports false for an NPC
// lost, which the caller gives up on.
func (m *Multisell) talk(v *errand.Visit, now time.Time) (Action, bool) {
	w := m.d.World
	o := w.Object(v.Obj())
	if o == nil || o.Dead || w.Target != v.Obj() {
		return Action{}, false
	}
	m.d.Walker.Talking(o.Position(now), now)
	return talkAction(v.Obj(), w.Self.Position(now)), true
}

// errandOf is a visit as an errand of the kernel's list (errand.Errand): it holds the
// bot in a town and in its leader's, and an invitation met during it is met on an
// errand. The present brain's onErrand and townErrandUp miss both visits (its
// townVisits lists them, as Visits does): a declared difference,
// docs/new-brain/multisell.md.
type errandOf struct {
	name string
	v    *errand.Visit
	drop func()
}

func (e errandOf) Name() string { return e.name }

func (e errandOf) Active() bool { return e.v.Active() }

// Town is true: the visit is to an NPC in town, like the gear errand.
func (e errandOf) Town() bool { return true }

func (e errandOf) Visits() []*errand.Visit {
	if !e.v.Active() {
		return nil
	}
	return []*errand.Visit{e.v}
}

// Drop ends the visit as a teleport does: its NPC is not shunned and no rest follows.
func (e errandOf) Drop() { e.drop() }

// ShadowErrand is the rental's visit as an errand of the kernel's list. nil for a nil
// Multisell.
func (m *Multisell) ShadowErrand() errand.Errand {
	if m == nil {
		return nil
	}
	return errandOf{name: "shadow", v: &m.rent.v, drop: m.ShadowTeleported}
}

// ExchangeErrand is the exchange's visit as an errand of the kernel's list. nil for a
// nil Multisell.
func (m *Multisell) ExchangeErrand() errand.Errand {
	if m == nil {
		return nil
	}
	return errandOf{name: "exchange", v: &m.ex.v, drop: m.ExchangeTeleported}
}
