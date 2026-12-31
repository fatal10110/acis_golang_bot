package market

import (
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/sevensigns"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// Types of botclient's, named here for the signatures.
type (
	Action  = botclient.Action
	Point   = botclient.Point
	Item    = botclient.Item
	Request = botclient.WarehouseRequest
)

// Store buying timing and reach (docs/items.md section 8).
const (
	// Arrive is the distance within which the bot needs no walk before it clicks a
	// seller (with an open straight line to it: errand.Visitor.CloseIn): inside the
	// server's interact approach offset (100, plus both collision radii), so the
	// server walks it nowhere. From farther, or with the line closed, CloseIn walks
	// it first to a stand point within the talk range (150), and the click goes out
	// from there, up to that range; the server then walks the bot the rest of the way
	// to the offset, and the purchase needs it within the trade interaction distance
	// (150 in 3D) (network/targeting.go interactApproachOffset, network/trade.go
	// tradeInteractionDistance).
	Arrive = 100
	// ReplyWait is how long the click that opens a store waits for its
	// PrivateStoreListSell, and a purchase for the InventoryUpdate it brings. The
	// server refuses a purchase in silence but for adena, weight and slots
	// (network/privatestore.go buyFromStore), and its InventoryUpdate comes with the
	// next 333 ms inventory tick.
	ReplyWait = 5 * time.Second
	// visitClicks is how many selections and clicks a visit spends before it
	// gives up: a second copy of botclient's visitClicks and the approach's.
	visitClicks = 6
	// maxRows bounds the rows of one purchase or sale request: a second copy of
	// botclient's shopMaxRows.
	maxRows = 80
	// adenaID is adena's template id.
	adenaID int32 = 57
	// subCategoryQuest is the item subcategory of quest items.
	subCategoryQuest = 3
	// The CP potions a CP stock want counts (pvp's CPUnits counts them).
	itemCPPotion int32 = 5591
)

// Hooks are what the market reads from the features above it (docs/new-brain.md
// section 5, the upward pairs of market): the workshop, the project, the clan and the
// customer's demand. Each is a fact, an event or a call of the feature that owns it,
// set by the kernel when that feature is on and read when it is called, not when the
// market is wired. A nil one is that feature off, and its comment gives the answer
// then, which is the present brain's with that feature off. The features below the
// market (the shop, the warehouse, the gear, the multisell, the use meter, the pvp,
// the spots, the supply trip) are Deps.
type Hooks struct {
	// Shelf is the workshop's book against the board's roster (workshop's Shelf), which knows what
	// the workshop may delete from a full page (#1614): nil, the book's own (view.NewShelf), where a
	// full page takes nothing.
	Shelf func() view.Shelf
	// ProjectOpen is the open recipe project's recipe and its product (the
	// project's open record): 0 and 0, no project, so no chain is the project's and
	// the visit's end leaves the project alone.
	ProjectOpen func() (recipe, product int32)
	// ProjectOn reports whether the project's option is on (the project's projectsOn): false.
	// The open project is read ungated (ProjectOpen: its completion, its end and its next
	// request are the book's, whatever the option), but the project's scroll and its chain
	// are kept, withheld from a sale and from the customer chain's withdrawal, only while it
	// plays (projectScroll, projectChain).
	ProjectOn func() bool
	// ProjectWorkshopOrder reports whether the open project's chain is to be ordered
	// at one of the known workshops ws, over the carried stock inv and the stored
	// stock (the project's projectWorkshopOrder): false.
	ProjectWorkshopOrder func(ws []Workshop, inv, stock map[int32]int64) bool
	// ProjectKeepSet is every template the open project keeps (the project's
	// projectKeepSet): none.
	ProjectKeepSet func() map[int32]bool
	// ProjectLacks are the open project's base materials still lacking, those a
	// spawned merchant sells when sold, the others when not (the project's
	// projectLacks): none.
	ProjectLacks func(sold bool) []needs.Row
	// ProjectShare is the most a visit spends on the project tier with left adena
	// past its floor (the project's projectShare): 0.
	ProjectShare func(left int64) int64
	// Unsaved is the gear goal less its pieces of the slot the open project's product
	// fills (the project's unsaved): the goal as it is.
	Unsaved func(goal []int32) []int32
	// ProjectMore is asked as a workshop visit ends for the open project's chain: it
	// reports whether steps are still in the warehouse, and makes the project's next
	// withdrawal due when so (the project's projectSession.more and .due): false, so
	// the owner is left alone for the cooldown.
	ProjectMore func() bool
	// EndProject ends the open project as completed (the project's endProject): the
	// product the order made is its own, nothing is ended.
	EndProject func(why string)
	// WorkshopGear is the targets' candidate products with their weights (the
	// workshop's workshopGear): none, so a workshop plans no buy of its own.
	WorkshopGear func() map[int32]int64

	// The demand hunt's and the customer's reads of the workshop and the project (docs/new-brain/demand.md).

	// ProjectUnits are the open recipe project's drop-only ingredients still to come, by
	// item: the units the plan lacks less those that came since (the project's
	// projectSession.hunt, lacks and carriedAt, as projectPieces reads them): none.
	ProjectUnits func() map[int32]int32
	// HuntScrolls are the recipe targets a workshop hunts the scrolls of (the workshop's
	// huntScrolls) and HuntShortfall the drop-only materials its craft lacks (huntShortfall):
	// none, so a workshop publishes no want.
	HuntScrolls   func() []craftplan.Target
	HuntShortfall func() map[int32]bool
	// WorkshopFinds notes the tracked scrolls a workshop looted itself, called every demand
	// tick (the workshop's workshopFinds): nothing.
	WorkshopFinds func(now time.Time)
}

// Deps is what New takes. A nil package below is that feature off.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map (nil: nothing is bought) and
	// the market board (nil: no board).
	Cfg *botclient.BrainConfig
	// Visitor walks a visit toward a store out of sight and to a stand point beside
	// one in sight, and Recorder records a give-up (errand's). Without a Visitor
	// the market starts no visit.
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	// Stand is the sit/stand toggle that stands the bot up (kit.SitStand's Action):
	// nil sends none.
	Stand func(now time.Time) Action
	// Rand draws the jitter between two orders; nil is the shortest.
	Rand *rand.Rand
	// Metrics counts the peeks and the orders; nil counts none.
	Metrics *botmetrics.Bot
	// The packages the market reads down (each nil-safe).
	Shop       *shop.Shop
	Meter      *usemeter.Meter
	Pvp        *pvp.Pvp
	Gear       *gear.Gear
	Multisell  *multisell.Multisell
	Warehouse  *warehouse.Warehouse
	SupplyTrip *supplytrip.SupplyTrip
	Spots      *spots.Spots
	Shots      *shots.Shots
	// Trade holds the hand-over the customer sale posts and claims (trade.Trade.Hand),
	// Trip the town a supply trip starts from, and Signs the Seven Signs events a spot may be
	// switched on by: each nil is that feature off.
	Trade *trade.Trade
	Trip  *trip.Trip
	Signs *sevensigns.SevenSigns
	// Walker places the bot on the navigation (the order kills' walk); nil is none.
	Walker *walk.Walker
	// Build is the kernel's build fact.
	Build func() facts.Build
	// Now is the brain's clock, read where a keep answers without a time (demandKept); nil
	// is the zero time.
	Now func() time.Time
	// Log is the logger of the demand lines; nil logs nothing.
	Log   *slog.Logger
	Hooks Hooks
}

// Market is the market of one bot: the visit at another player's store or workshop,
// the listing cache of the sell stores it read, the customer chain and the workshop's
// buys. The brain's goroutine owns it; the handlers, the rule and the ticks are called
// from that goroutine only.
type Market struct {
	d Deps
	// v is the visit under way (visit.go); cooled are the owners visited, by object
	// id, until when they are left alone (MarketPolicy.Cooldown).
	v      visit
	cooled kit.Holds[int32]
	// book is the listing cache (listing.go) and board the brain's copy of the
	// market board (board.go); nextPeek is when the bot may peek again
	// (MarketPolicy.PeekGap).
	book     listings
	board    botclient.MarketView
	nextPeek time.Time
	// chain is the customer's workshop chain (chain.go), buys the workshop's own buys
	// (workshop.go).
	chain chain
	buys  workshopBuys
	// book of the datapack's recipes, built once (recipeBook).
	recipes []int32
	// pub is what the customer last published to the board's demand (demand.go), hunt the
	// demand hunt's state (demandhunt.go), pdem what the bot last reported for the demand
	// parties (demandparty.go) and ownKeeps is set while saleItems asks Keeps for what the
	// bot keeps for its own use (customersale.go).
	pub   publishedDemand
	hunt  demandHunt
	pdem  partyDemand
	items itemVisit
	// posted is the customer sale posted last, unclaimed the items whose sales to customers
	// alone expired unclaimed (saleunclaimed.go).
	posted    postedSale
	unclaimed map[int32]unclaimed
	ownKeeps  bool
	scrolls   map[int32][]int32
	// inters are the scrolls of the ungraded intermediates (intermediates), the process's table.
	inters map[int32]bool
}

// New returns the market of a bot.
func New(d Deps) *Market { return &Market{d: d, cooled: kit.Holds[int32]{}} }

// Hooks are the hooks of the value, which the features above set in their own wire
// calls; nil on a nil receiver, the feature off, where there is nothing to set.
func (m *Market) Hooks() *Hooks {
	if m == nil {
		return nil
	}
	return &m.d.Hooks
}

// on reports whether m has a world and a persona to read.
func (m *Market) on() bool { return m != nil && m.d.World != nil && m.d.Persona != nil }

// policy is the persona's market policy.
func (m *Market) policy() *botclient.MarketPolicy { return &m.d.Persona.Market }

// travel is the travel map, nil for none.
func (m *Market) travel() *botclient.TravelMap {
	if m.d.Cfg == nil {
		return nil
	}
	return m.d.Cfg.Travel
}

// carried is how many of item template the bot carries, every stack counted.
func (m *Market) carried(item int32) int32 {
	var n int32
	for _, it := range m.d.World.Inventory.Items {
		if it.TemplateID == item {
			n += it.Count
		}
	}
	return n
}

// reserve is the adena a visit leaves (the shop's reserve): 0 with the shop off.
func (m *Market) reserve() int64 { return m.d.Shop.Reserve() }

// giveUp records that the market errand stopped at step, and why.
func (m *Market) giveUp(step errand.Step, why errand.Reason) {
	m.d.Recorder.GiveUp(errand.Market, step, why)
}

// between is a duration drawn from lo to hi: lo with no Rand.
func (m *Market) between(lo, hi time.Duration) time.Duration {
	if m.d.Rand == nil {
		return lo
	}
	return lo + time.Duration(m.d.Rand.Int64N(int64(max(hi-lo, 0))+1))
}

// project is the open recipe project's recipe and product, 0 and 0 for none.
func (m *Market) project() (recipe, product int32) {
	if m.d.Hooks.ProjectOpen == nil {
		return 0, 0
	}
	return m.d.Hooks.ProjectOpen()
}

// projectLacks, projectShare and unsaved are the project's answers, off as the
// Hooks say.
func (m *Market) projectLacks(sold bool) []needs.Row {
	if m.d.Hooks.ProjectLacks == nil {
		return nil
	}
	return m.d.Hooks.ProjectLacks(sold)
}

func (m *Market) projectShare(left int64) int64 {
	if m.d.Hooks.ProjectShare == nil {
		return 0
	}
	return m.d.Hooks.ProjectShare(left)
}

func (m *Market) unsaved(goal []int32) []int32 {
	if m.d.Hooks.Unsaved == nil {
		return goal
	}
	return m.d.Hooks.Unsaved(goal)
}

// workshopGear is the workshop's candidate products: none with the workshop off.
func (m *Market) workshopGear() map[int32]int64 {
	if m.d.Hooks.WorkshopGear == nil {
		return nil
	}
	return m.d.Hooks.WorkshopGear()
}

// craftConfig is the planner's default configuration.
func craftConfig() craftplan.Config { return craftplan.DefaultConfig() }

// dist2 is the squared horizontal distance between a and b.
func dist2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
