package workshop

import (
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

type (
	// Names of botclient's types, for the signatures.
	Action  = botclient.Action
	Item    = botclient.Item
	Hold    = botclient.Hold
	Point   = botclient.Point
	Row     = botclient.WarehouseRow
	Request = botclient.WarehouseRequest
)

const (
	// stepTimeout bounds how long the town spell's look or stock request waits for its turn in the
	// private request queue before the spell goes on without it (workshopStepTimeout).
	stepTimeout = 5 * time.Minute
	// crafts is how many of the best targets one town spell stocks the materials of
	// (workshopCrafts).
	crafts = 3
	// demandGap is how often a rostered workshop's craft stock is published again (botclient's
	// demandGap, a second copy).
	demandGap = time.Minute
	// inspectTargets and inspectSources cap the inspection's targets and each target's sources
	// (botclient's, second copies).
	inspectTargets = 8
	inspectSources = 3
	// adenaID is adena's template; crafterWeightPercent the weight percent the craft step stays
	// under when it withdraws gear to crystallize (crafting's, a second copy).
	adenaID              int32 = 57
	crafterWeightPercent int64 = 50
	// The skills the craft levels and the crystallizing read.
	skillCrystallize int32 = 248
)

// The messages a learn is refused with that hold for the session (the server's craft/craft.go
// Register): the recipe is in the book, no craft ability for its page, the Create Item level is
// below the recipe's, the page is full. msgCantAlterRecipeBook (a manufacture store is open) and
// msgNoRecipeBookWhileCasting pass.
var learnLasting = []int32{840, 1061, 404, 894}

// Kind is the kind of a store session the workshop picks. The values are the store's own
// (store.Kind), which a test of the kernel holds equal: this package may not import the store.
type Kind uint8

const (
	Sell Kind = iota
	Buy
	Manufacture
)

// Figures are the store's totals the inspection reads: the adena its sell stores (loot and
// products) brought in and its open store's gain, the orders its workshops took and the fees they
// brought in, the units its buy stores took in and the adena those cost.
type Figures struct {
	Sales, Gain, Fees, Spent, Bought int64
	Orders                           int
}

// Hooks are what the workshop reads of the store, which sits above it in the layer order
// (docs/new-brain/store.md): each is set by the kernel from the store's own exports, or by the
// store's wire (store-sessions-port), and read when it is called. A nil one is that feature off,
// and its comment gives the answer then.
type Hooks struct {
	// ProjectRecipe is the recipe of the bot's own open project, 0 for none (the project's
	// Recipe): never deleted. Nil: none.
	ProjectRecipe func() int32
	// Active reports whether a private store is opening or open (the store's Active), Called
	// whether the bot is called away from it (Called) and Products whether the session is the
	// sell store of the workshop's products (Products): false, false and false. Kind is the kind
	// of the session (Kind): Sell.
	Active, Called, Products func() bool
	Kind                     func() Kind
	// Ready reports whether the store may start another session at now: none open or opening, the
	// loot sell store's kind and its next opening reached (the present pickSession's gate): false,
	// so no session is picked. Pick sets the kind of the store's next opening, the sell kind the
	// workshop's products store (storeState.kind, products): nothing.
	Ready func(now time.Time) bool
	Pick  func(k Kind, now time.Time)
	// BuyListable reports whether the buy store lists template t (buyListable): false.
	BuyListable func(t int32) bool
	// BuyNeeds are the base materials the learned targets' chains lack that the buy store buys
	// (buyNeeds), by template: none.
	BuyNeeds func() map[int32]int64
	// Figures are the store's totals (Figures): zero.
	Figures func() Figures
}

// Errand is the private warehouse's errand as the workshop reads it (the warehouse package's
// Warehouse, whose methods are safe on a nil one: the feature off). It is an interface for the
// tests, which script what the errand answered.
type Errand interface {
	// Put queues req as the source's private request, an empty one clearing it.
	Put(s warehouse.Source, req Request)
	// Private is the private warehouse as the errand last knew it.
	Private() botclient.WarehouseStatus
	// Running reports whether a request runs and From the source of the private request that
	// does; Queued whether the source has one waiting for its turn.
	Running() bool
	From() warehouse.Source
	Queued(s warehouse.Source) bool
	// NoPrivate reports whether keeper template npc links no private warehouse, Shunned whether
	// it is left alone at now.
	NoPrivate(npc int32) bool
	Shunned(npc int32, now time.Time) bool
	// StashRows are the carried stacks the bot keeps and does not use, Spare whether stock it
	// keeps only to sell may be banked (the unload, unload.go).
	StashRows() []Row
	Spare(it Item) bool
}

// noErrand is the errand of a brain with the warehouse off: it queues nothing and knows nothing.
type noErrand struct{}

func (noErrand) Put(warehouse.Source, Request)      {}
func (noErrand) StashRows() []Row                   { return nil }
func (noErrand) Spare(Item) bool                    { return false }
func (noErrand) Private() botclient.WarehouseStatus { return botclient.WarehouseStatus{} }
func (noErrand) Running() bool                      { return false }
func (noErrand) From() warehouse.Source             { return warehouse.SourceLook }
func (noErrand) Queued(warehouse.Source) bool       { return false }
func (noErrand) NoPrivate(int32) bool               { return false }
func (noErrand) Shunned(int32, time.Time) bool      { return false }

// errand is the warehouse errand, none with the feature off.
func (w *Workshop) errand() Errand {
	if w.d.Warehouse == nil {
		return noErrand{}
	}
	return w.d.Warehouse
}

// Deps is what New takes. A nil package below is that feature off.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg holds the travel map, the spot registry, the market board and the store registry.
	Cfg *botclient.BrainConfig
	// Rand draws the spells' lengths: nil is the shortest. Now is the brain's clock, read where
	// the keep hook and the gear answer without a time. Log logs the sale call and the learn
	// state: nil logs nothing.
	Rand *rand.Rand
	Now  func() time.Time
	Log  *slog.Logger
	// Walker walks the bot back to where its town spell began before a session.
	Walker *walk.Walker
	// The packages the workshop reads down (each nil-safe).
	Spots     *spots.Spots
	Warehouse Errand
	// Shots says how many shots of a kind the bot keeps; nil, no craft stops
	// and no shot is banked.
	Shots     *shots.Shots
	Crafting  *crafting.Crafting
	Market    *market.Market
	Trade     *trade.Trade
	Multisell *multisell.Multisell
	Gear      *gear.Gear
}

// step is where a town spell stands.
type step uint8

const (
	// stepLook is the session's first look at the private warehouse.
	stepLook step = iota
	// stepStock is the stock request.
	stepStock
	// stepCraft is the craft step.
	stepCraft
	// stepSessions are the store sessions, one kind at a time until the spell ends.
	stepSessions
)

// keepSets are the keep hook's templates (docs/crafter-market.md section 2): materials every
// material of a learned target's chain, base the base materials among them (what the buy store
// may list, one unit carried), products the learned targets' products.
type keepSets struct {
	materials, base, products map[int32]bool
	// crystals are the units of each sold crystal the learned targets' chains take, one craft
	// each.
	crystals map[int32]int64
}

// keepKey is what the keep sets are computed from: the book and the craft levels.
type keepKey struct {
	book                      uint64
	dwarvenLevel, commonLevel int32
}

// Workshop is the workshop of one bot (rule "workshop"): its rotation and town spell. It is
// owned by the brain goroutine; every time is the injected clock's.
type Workshop struct {
	d     Deps
	hooks Hooks
	// town is set during the town spell; until is when the spell under way ends, zero before the
	// first decision.
	town  bool
	until time.Time
	// step is the town spell's step, anchor where the bot stood when it began (the private
	// requests' Anchor), deadline when a request still queued is given up, queued set once the
	// stock request went in the queue.
	step     step
	anchor   Point
	deadline time.Time
	queued   bool
	// waitsLogged is set once the town spell logged what its targets wait for (logWaits).
	waitsLogged bool
	// offered are the shot templates whose excess the last stock request left carried for the
	// sell sessions instead of banking it (bankShots, #1777).
	offered map[int32]bool
	// backBy is when the walk back to the anchor before the sessions is given up, zero while none
	// runs.
	backBy time.Time
	// keep is the keep hook's sets, computed for planKey.
	keep    keepSets
	planKey keepKey
	planned bool
	// scrolls maps each recipe scroll template to the recipes it teaches (scrollsOf), read on
	// first use.
	scrolls map[int32][]int32
	// refused are the scrolls whose learning the server refused this session: stock to sell
	// (D57 Q5), not learned again.
	refused map[int32]bool
	// forget is the deletion under way (Room): the recipe the scroll teaches and how many others
	// know the one that goes. roomScroll is the scroll a recipe was deleted for, learned first.
	forget     forgetting
	roomScroll int32
	// madeBy lists the recipes by product (madeByProduct).
	madeBy map[int32][]int32
	// kept are the recipes never deleted, as the shelf last read them (keptRecipes), parts the
	// travel map's recipe parts, built on first use.
	kept  keptCache
	parts map[int32]bool
	// dropped are the items a monster drops or spoils (given), built on first use.
	dropped map[int32]bool
	// craftHold is until when the craft breaker holds the craft step.
	craftHold time.Time
	// settled is from when a recipe may be deleted (rosterSettle), set by Start.
	settled time.Time
	// againBase is the carried units of each chain material as the craft step planned, lowered
	// on falls (trackAgain), againSeen set once taken, agains how many re-runs of the craft step
	// started a make loop in this spell (craftAgain).
	againBase map[int32]int64
	againSeen bool
	agains    int
	// sessions picks the kind of the town spell's next store session.
	sessions Sessions
	// holds is the persona's keep hook as Wire found it.
	holds func(*botclient.World, Item) Hold
	// productSeen is when the town spell first saw each carried D-grade gear product, by object
	// id, aged the ones carried ProductAge since (StampProducts); bought the objects the buy
	// store's gear rows bought and the shop errand's crystal gear (MarkBought). Both are
	// crystallized (crafting's Released).
	productSeen  map[int32]time.Time
	aged, bought map[int32]bool
	// roster is the roster entry last published (publishRoster), rostered set while the board
	// holds it.
	roster   botclient.RosterEntry
	rostered bool
	// passed is the scrolls the roster entry names as taken by no recipe of its shelf (#1614).
	passed passedCache
	// stock is the craft stock last published, next published at stockNext.
	stock     []botclient.StockCount
	stockNext time.Time
	// The finds the workshop made itself (Finds): the scrolls held at the last tick, whether that
	// baseline is taken, whether the private warehouse's contents were known then, and until when
	// a hand-over of its own claim excuses a rise.
	held      map[int32]int32
	seen      bool
	whKnown   bool
	handUntil time.Time
	// towns are the travel map's towns, read once.
	towns []Point
}

// New is the workshop of the bot d describes.
func New(d Deps) *Workshop { return &Workshop{d: d} }

// Hooks are the hooks of the value, which the store sets in its own wire calls; nil on a nil
// receiver, the feature off, where there is nothing to set.
func (w *Workshop) Hooks() *Hooks {
	if w == nil {
		return nil
	}
	return &w.hooks
}

// on reports whether the value can run.
func (w *Workshop) on() bool {
	return w != nil && w.d.World != nil && w.d.Persona != nil && w.d.Cfg != nil
}

// workshops reports whether the brain plays the workshop: its persona has the feature and town
// spells, and the travel map is there (view.Workshops).
func (w *Workshop) workshops() bool {
	return w.on() && view.Workshops(w.d.Persona, w.d.Cfg.Travel)
}

func (w *Workshop) now() time.Time {
	if w.d.Now == nil {
		return time.Time{}
	}
	return w.d.Now()
}

// spell is a random spell between lo and hi: lo with no rng wired.
func (w *Workshop) spell(lo, hi time.Duration) time.Duration {
	if w.d.Rand == nil {
		return lo
	}
	return view.Spell(w.d.Rand, lo, hi)
}

func (w *Workshop) info(msg string, args ...any) {
	if w.d.Log != nil {
		w.d.Log.Info(msg, args...)
	}
}

// Wire wraps the persona's keep hook (Holds) with the workshop's (workshopHold), after the
// persona's own and the clan member's: the gear errand wears neither a piece bought to
// crystallize (bought) nor an ingredient of the Crystal C batch (#982), except the batch
// sword held to fall back to once no weapon is worn (multisell's HeldBare, #1707). The
// persona is the brain's own copy, so the wrap never stacks across sessions. Off: nothing.
func (w *Workshop) Wire() {
	if !w.on() || w.d.Persona.Workshop.TownMax <= 0 {
		return
	}
	p := w.d.Persona
	w.holds = p.Holds
	p.Holds = func(world *botclient.World, it Item) Hold {
		h := w.keptHold(world, it)
		h.Keep = h.Keep || w.crystalLoot(it)
		h.NoWear = h.NoWear || w.bought[it.ObjectID] || w.d.Crafting.BatchGear(it.TemplateID) && !w.d.Multisell.HeldBare(it)
		return h
	}
}

// Start takes the craft breaker's hold the Bot kept across sessions (#233): a new session
// holds the craft step too. It starts the wait for the roster (rosterSettle).
func (w *Workshop) Start(now time.Time) {
	if !w.on() {
		return
	}
	w.settled = now.Add(rosterSettle)
	if l := w.d.Cfg.Link(); l != nil {
		w.craftHold = l.WorkshopHold()
	}
}

// Sessions is the session selector the store's kinds register their has-work predicates with
// (Sessions.Register). Nil on a nil Workshop, which every method of it answers as a selector with
// nothing registered.
func (w *Workshop) Sessions() *Sessions {
	if w == nil {
		return nil
	}
	return &w.sessions
}

// ForceWorkshop makes the next session a workshop one (Sessions.ForceWorkshop; trade's
// Hooks.ForceWorkshop). Off: nothing.
func (w *Workshop) ForceWorkshop() { w.Sessions().ForceWorkshop() }

// WorkshopSessions reports whether the bot is a workshop in its town spell's sessions step
// (trade's Hooks.WorkshopSessions). Off: false.
func (w *Workshop) WorkshopSessions() bool {
	return w.workshops() && w.town && w.step == stepSessions
}

// ScrollRefused reports whether the server refused to learn recipe scroll t this session (trade's
// Hooks.ScrollRefused). Off: false.
func (w *Workshop) ScrollRefused(t int32) bool { return w != nil && w.refused[t] }

// Learnable reports whether the workshop could register recipe id now, with a place on its page or
// one it can make (view.Shelf.MakesRoom; trade's Hooks.Learnable). Off: false.
func (w *Workshop) Learnable(id int32) bool {
	if !w.workshops() || w.d.Cfg.Travel.Recipes() == nil {
		return false
	}
	return view.Learnable(w.d.World, w.d.Cfg.Travel.Recipes(), id) || !w.d.World.Recipes.Has(id) && w.Shelf().MakesRoom(id)
}

// StampProducts is stampProducts: it notes at now when the town spell first saw each carried
// D-grade gear product (crafting's DGear, a learned target's product), and marks aged the ones
// seen ProductAge or more before now; ProductAge 0 ages none. The craft step and the sell
// session's start stamp, so a product crafted in a spell's craft step counts from that spell's
// sell session, the first that offers it. An object no longer carried leaves the notes, as does
// a bought piece no longer carried. The notes are the brain's and start again on a new game
// session. Off: nothing.
func (w *Workshop) StampProducts(now time.Time) {
	if !w.workshops() || w.d.Cfg.Travel.Recipes() == nil {
		return
	}
	age := w.d.Persona.Workshop.ProductAge
	k := w.keepSets(now)
	seen := make(map[int32]time.Time)
	aged := make(map[int32]bool)
	for id, it := range w.d.World.Inventory.Items {
		if it.Equipped || !k.products[it.TemplateID] || !w.d.Crafting.DGear(it.TemplateID) {
			continue
		}
		first, ok := w.productSeen[id]
		if !ok {
			first = now
		}
		seen[id] = first
		if age > 0 && !now.Before(first.Add(age)) {
			aged[id] = true
		}
	}
	w.productSeen, w.aged = seen, aged
	for id := range w.bought {
		if _, ok := w.d.World.Inventory.Items[id]; !ok {
			delete(w.bought, id)
		}
	}
	w.d.Crafting.ClearShopGear()
}

// MarkBought marks carried object id bought to crystallize: the craft step crystallizes it
// (crafting's Released) even when its template is a product, and the gear errand never wears it.
// The buy store's gear rows (noteBought) and the shop errand's crystal gear (NoteShopGear) mark.
// Off: nothing.
func (w *Workshop) MarkBought(id int32) {
	if !w.on() {
		return
	}
	if w.bought == nil {
		w.bought = make(map[int32]bool)
	}
	w.bought[id] = true
}

// Aged reports whether object id is a D-grade product left unsold for ProductAge. Off: false.
func (w *Workshop) Aged(id int32) bool { return w != nil && w.aged[id] }

// Bought reports whether object id was bought to crystallize. Off: false.
func (w *Workshop) Bought(id int32) bool { return w != nil && w.bought[id] }

// Reads are the workshop's facts the crafting's crystal supply reads (Hooks.Workshop): every
// field answers as a bot with no workshop while the workshop is off.
func (w *Workshop) Reads() crafting.WorkshopReads {
	return crafting.WorkshopReads{
		On: w.workshops, Keep: w.Keep, Loot: w.crystalLoot, Worth: w.crystalWorth, Unwanted: w.unwantedGear,
		Aged: w.Aged, Bought: w.Bought, MarkBought: w.MarkBought,
		BuyListable: func(t int32) bool { return w != nil && w.hooks.BuyListable != nil && w.hooks.BuyListable(t) },
	}
}

// Keep is the keep sets crafting's supply reads: the materials, the products and the crystals of
// the learned targets' chains. Off: none.
func (w *Workshop) Keep() crafting.WorkshopKeep {
	if !w.workshops() {
		return crafting.WorkshopKeep{}
	}
	k := w.keepSets(w.now())
	return crafting.WorkshopKeep{Materials: k.materials, Products: k.products, Crystals: k.crystals}
}
