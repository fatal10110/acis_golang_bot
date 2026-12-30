package gear

import (
	"log/slog"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// Item is botclient's, named here for the signatures.
type Item = botclient.Item

// Worn is botclient's: what the bot wears in each gear slot, indexed by
// botclient.GearSlot.
type Worn = botclient.Worn

// Offer is what an exchange list asks for a piece (multisell's exchangeOffer):
// Cost is the adena the row still takes plus the carried crystals' opportunity
// cost, Spend the adena alone.
type Offer struct {
	Cost, Spend int64
}

// MemberInputs are what the clan member's keep hook reads beside the plan's other
// inputs, so its answers need no asking while they and those hold: each answer
// weighs the item against the gear the bot would wear (Upgrade, FallsBack,
// KeepsForSet), which is the plan's work over again (#881). Active is the member
// option playing and false while the hook is being asked, Materials the materials
// the member keeps (the clan crafters' books and the clan warehouse as last seen),
// Valued the carried graded items that pass the valuable test but its gear part,
// by object id: a valuable is not held.
type MemberInputs struct {
	Active    bool
	Materials map[int32]bool
	Valued    map[int32]bool
}

// Hooks are what gear reads from the features above it (docs/new-brain.md section
// 5, the upward pairs of gear), but Warehouse, which is of a package below. Each is
// a fact of the feature that owns it, set by that feature's wire and read when it
// is called, not when gear is wired: a feature above is wired after it. A nil one is that feature off, and its comment gives the
// answer then. A hook that answers a snapshot (Listings, ExchangeRefused,
// Warehouse, MemberInputs) is compared by value in the plan cache, so a change in
// it plans again: a hook asked per template would hide the change.
type Hooks struct {
	// Listings are the market's prices and store-only pieces (market's listing
	// cache): prices is the whole listing cache, the same map as shots'
	// MarketPrices, every listed template and not the gear alone (the plan reads the
	// shots' and materials' prices through the shots package, and a change in one
	// of them plans again): the cheapest live sell listing within the market's cap
	// (or the held price of one gone less than the TTL) per template, items the
	// wearable templates a store lists that no merchant sells, sorted.
	// nil: no market, so no piece has a market price and none is store-only: the
	// plan ranks what merchants sell (Plan is ShopPlan).
	Listings func() (prices map[int32]int64, items []int32)
	// ExchangeOffer is the cheapest priced exchange row that makes gear template
	// id (multisell's exchangeOffer, docs/multisell.md section 3): false, no
	// exchange makes any piece.
	ExchangeOffer func(id int32) (Offer, bool)
	// ViaExchange reports whether gear template id is got at an exchange list
	// (multisell's viaExchange): false.
	ViaExchange func(id int32) bool
	// ExchangeRefused are the exchange rows the bot never plans again (multisell's
	// exchange state): none.
	ExchangeRefused func() map[botclient.MultisellSource]bool
	// Warehouse is the bot's own warehouse as the errand last knew it (the
	// warehouse's private status). The warehouse is a package below gear, so no wire of
	// a feature above sets it: gear's own entry fills it from Warehouse.Private. Off, the
	// zero status, which is unknown: no set piece is stored, and the second set's
	// purchase is held while a set may be stored.
	Warehouse func() botclient.WarehouseStatus
	// OwnHold is the persona's own keep hook's answer for carried item it, never the
	// clan member's hold that wraps it (clan's ownHold), and MemberInputs that
	// hold's inputs (clan's memberInputsOf). They are set together, by the clan
	// member's wire: nil is the persona's hook as it is (Persona.Holds) and no
	// member inputs.
	OwnHold      func(it Item) botclient.Hold
	MemberInputs func() MemberInputs
	// KeptOverShadow is the permanent weapon kept for the worn shadow weapon's
	// expiry once it beats that one, and ShadowToWear the rented shadow weapon the
	// errand wears, or the renewal carried for the expiry of the worn one
	// (multisell's keptOverShadow and shadowToWear, shadow.go); each is asked with
	// what the bot wears and answers the item the errand uses, the zero Item for
	// none. nil: no rental, so none.
	KeptOverShadow func(w *Worn) Item
	ShadowToWear   func(w *Worn) Item
	// MerchantGoal narrows goal to the pieces a merchant sells, a piece got at an
	// exchange list standing for the gear ingredients merchants sell (multisell's
	// merchantGoal, the shop's hook of the same name): nil, goal as it is.
	MerchantGoal func(goal []int32) []int32
	// MultisellTown is the town a trip with no gear goal paid goes to instead: a
	// shadow rental due, then a planned exchange ready (multisell's multisellTown),
	// and whether one is: nil, none.
	MultisellTown func() (botclient.Point, bool)
}

// Deps is what New takes. A nil lower package is that feature off.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the travel map and the spot registry. A brain with no travel map has
	// no gear model, no plan and no set.
	Cfg *botclient.BrainConfig
	// Build is the kernel's build fact; nil is the zero build.
	Build func() facts.Build
	// Spots gives the spot the bot farms (the set model's spot), Shots the shots a
	// weapon can be kept charged with, Pvp the mix table and row table of the PvP
	// side, Shop the gear tier's floor and Meter the use meter's counts (a plan
	// input). Each is nil-safe: nil is that feature off.
	Spots *spots.Spots
	Shots *shots.Shots
	Pvp   *pvp.Pvp
	Shop  *shop.Shop
	Meter *usemeter.Meter
	// Trip prices the any-town trip (the fares and the way back from a town, the
	// town the trip starts at), SupplyTrip is asked whether the town preparation
	// holds the bot and Warehouse is the second set's withdrawal's: each nil-safe,
	// nil is that feature off (no town to go to, no gate, no withdrawal).
	Trip       *trip.Trip
	SupplyTrip *supplytrip.SupplyTrip
	Warehouse  *warehouse.Warehouse
	// Log warns of a take-off the guard holds (warnLoop); nil logs nothing.
	Log   *slog.Logger
	Hooks Hooks
}

// Gear is the gear of one bot: the model it values what it wears with, the plan it
// buys by, and what both are cached from. The brain's goroutine owns it, with the
// world it reads.
type Gear struct {
	d Deps
	// reported is the bot's profile as UserInfo reports it, with the rates it does
	// not carry modeled (botclient.Reported), cut again only when their sources
	// change.
	reported botclient.Reported
	// val is the gear model (valuer), made again when its inputs change.
	val *gearModel
	// refused are the templates the server left unequipped past the errand's timeout
	// twice: never worn, bought or kept again. The errand writes it (Refuse); the
	// beats, the pools, the plan and its cache read it.
	refused map[int32]bool
	// ahead plans one grade above the bot's (grade) while jumpGoal runs, and is false
	// otherwise.
	ahead bool
	// plans counts the gear plans computed (planGear), the expensive part of a
	// decision; the tests read it to keep plans off the hot paths that do not need
	// one (#493), and that a plan whose inputs hold is not computed again (#881).
	plans int
	// plan are the last plans made (planCache), one grade above the bot's (ahead) in
	// plan[1], so jumpGoal's plan and the one priced against it do not displace each
	// other.
	plan [2]planCache
	// planning is set while planGear runs: the keep set it asks (multisell's
	// plannedExchange) reads the last plan kept instead of planning again.
	planning bool
	// memo is what the plan being computed has worked out (planMemo), nil outside
	// freshPlan.
	memo *planMemo
	// spot is the spot the bot values its armor sets against (setSpot), its index
	// plus one; 0 before it farms one.
	spot int
	// spotModel is the gear model valued against that spot's monsters (setValuer),
	// nil before the first, by planSlot like plan; safeModel is the gear model valued
	// against a harmless target (safeValuer), by planSlot.
	spotModel [2]*spotModel
	safeModel [2]*spotModel
	// run is the errand's state (errand.go), towns the travel map's towns, read once
	// (town.go).
	run   errandState
	towns []botclient.Point
}

// New is the gear of the bot in d.World.
func New(d Deps) *Gear {
	return &Gear{d: d, refused: make(map[int32]bool)}
}

// Hooks are the hooks of the value, which the features above set in their own wire
// calls; nil on a nil receiver, the feature off, where there is nothing to set.
func (g *Gear) Hooks() *Hooks {
	if g == nil {
		return nil
	}
	return &g.d.Hooks
}

// on reports whether g has a world and a persona to read.
func (g *Gear) on() bool { return g != nil && g.d.World != nil && g.d.Persona != nil }

// travel is the travel map, nil for none.
func (g *Gear) travel() *botclient.TravelMap {
	if g.d.Cfg == nil {
		return nil
	}
	return g.d.Cfg.Travel
}

// build is the kernel's build fact, the zero build without one.
func (g *Gear) build() facts.Build {
	if g.d.Build == nil {
		return facts.Build{}
	}
	return g.d.Build()
}

// class is the build's gear table entry; the zero GearClass when the table has none
// for the bot's class.
func (g *Gear) class() botclient.GearClass { return view.GearClass(g.build()) }

// gearItem is the wearable template id, if the travel map knows it.
func (g *Gear) gearItem(id int32) (botclient.GearItem, bool) {
	m := g.travel()
	if m == nil {
		return botclient.GearItem{}, false
	}
	gi, ok := m.Gear()[id]
	return gi, ok
}

// hold is the persona's keep hook's answer for carried item it (view.Hold). The hook
// asks other features, which ask gear back in a context of their own (multisell plans no
// exchange while it asks what gear falls back to), so a plan's memo is set aside while the
// hook runs: nothing gear works out for it is read from the memo or kept in it.
func (g *Gear) hold(it Item) botclient.Hold {
	memo := g.memo
	g.memo = nil
	h := view.Hold(g.d.World, g.d.Persona, it)
	g.memo = memo
	return h
}

// ownHold is the persona's own keep hook's answer, never the clan member's hold
// that wraps it (Hooks.OwnHold).
func (g *Gear) ownHold(it Item) botclient.Hold {
	if g.d.Hooks.OwnHold != nil && g.d.Hooks.MemberInputs != nil {
		return g.d.Hooks.OwnHold(it)
	}
	return g.hold(it)
}

// Refuse records template id as one the server left unequipped past the errand's
// timeout twice: never worn, bought or kept again. Off: nothing.
func (g *Gear) Refuse(id int32) {
	if !g.on() {
		return
	}
	g.refused[id] = true
}

// Refused reports whether template id is refused (Refuse). Off: false.
func (g *Gear) Refused(id int32) bool { return g.on() && g.refused[id] }

// Plans is how many gear plans were computed (the expensive part of a decision): a
// plan whose inputs hold is not computed again. Off: 0.
func (g *Gear) Plans() int {
	if !g.on() {
		return 0
	}
	return g.plans
}
