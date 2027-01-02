package store

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// SessionReads are what the buy, products and manufacture stores and the released valuables read
// of the packages below the store (docs/new-brain/storesessions.md): each a closure the entry
// fills from the package that owns the answer, so the sessions are tested with stubs. A nil one
// answers as that package off, as written on it.
type SessionReads struct {
	// Gear is the workshop's candidate products (workshop.Gear), Keep its keep sets
	// (workshop.Keep): none. Scroll gives the recipes a recipe scroll teaches and whether t is
	// one (workshop.Scroll), ScrollRefused whether the server refused to learn it
	// (workshop.ScrollRefused): none; false. SpareScroll reports whether the recipe book has no
	// use for scroll t (workshop.SpareScroll): false.
	Gear func() map[int32]int64
	Keep func() crafting.WorkshopKeep
	// ShotBound is how many of shot t the workshop keeps to hunt with (workshop.ShotBound),
	// false for a template it does not bound: no cut, the carried stack is listed whole.
	ShotBound     func(t int32) (int32, bool)
	Scroll        func(t int32) ([]int32, bool)
	ScrollRefused func(t int32) bool
	SpareScroll   func(t int32) bool
	// StampProducts stamps the carried products' ages (workshop.StampProducts), MarkBought
	// marks object id bought to crystallize (workshop.MarkBought), and TownDeadline cuts a
	// session's deadline to the end of the town spell (workshop.TownDeadline): nothing, nothing,
	// the deadline as it is.
	StampProducts func(now time.Time)
	MarkBought    func(id int32)
	TownDeadline  func(d time.Time) time.Time
	// Released reports whether carried item it is gear the workshop keeps to crystallize
	// (crafting.Released), CrystalDShort whether Crystal D is short (crafting.CrystalDShort),
	// BuyGear whether the buy store lists template t as gear to crystallize at price
	// (crafting.BuyGear) and GearWork whether it has such gear within budget (crafting.GearWork):
	// false.
	Released      func(it botclient.Item) bool
	CrystalDShort func() bool
	BuyGear       func(t, price int32) bool
	GearWork      func(budget int64) bool
	// Board is the brain's copy of the market board at now (market.Board): an empty one.
	Board func(now time.Time) *botclient.MarketView
	// PlannedCrystals are the Crystal D and C the planned exchange takes (multisell.Planned):
	// none.
	PlannedCrystals func() ([2]int64, bool)
	// Private is the private warehouse as the errand last knew it (warehouse.Private): unknown.
	Private func() botclient.WarehouseStatus
	// Floor is the adena the chain tier's purchases never spend (shop.Floor): 0.
	Floor func() int64
	// OwnTradeRequest reports whether the bot's own trade request awaits its answer at now
	// (valuables.OwnTradeRequest): false.
	OwnTradeRequest func(now time.Time) bool
	// ByScore are the ledger's entries keep keeps, the highest score first
	// (valuables.ByScore), and ValuableFloor the least price of one unit of entry k
	// (valuables.Floor): none, 0.
	ByScore       func(keep func(*botclient.ValuableEntry) bool) []botclient.ValuableKey
	ValuableFloor func(k botclient.ValuableKey) int64
	// AddSold counts adena of valuable sales in the valuables budget (valuables.AddSold): nothing.
	AddSold func(n int64)
}

// Sessions are the buy, products and manufacture stores of the workshop and the released
// valuables' rows of the sell store (the present store_buy.go, store_manufacture.go, the products
// half of store_sell.go and valuableStoreRows): the work the store's Hooks call. It is owned by the
// brain's goroutine, as the store is, and holds the state of the session under way, which the
// store's end clears (Ended). Every exported method is safe on a nil Sessions or a store that is off.
type Sessions struct {
	s *Store
	r SessionReads

	buy   buySession
	craft manufactureSession
	// productMarkup is the products store's markup in percent, drawn at its session's first list.
	productMarkup int
	// board is the brain's copy of the market board the workshop's list and the products' asked
	// shot read; the market refreshes it, in place.
	board *botclient.MarketView
}

// NewSessions is the sessions of store s.
func NewSessions(s *Store, r SessionReads) *Sessions { return &Sessions{s: s, r: r} }

func (ss *Sessions) on() bool { return ss != nil && ss.s.on() }

// workshops reports whether the bot plays the workshop: a persona that names it and a travel map
// with recipes (the present workshops()).
func (ss *Sessions) workshops() bool {
	return view.Workshops(ss.s.d.Persona, ss.s.d.Cfg.Travel)
}

func (ss *Sessions) keep() crafting.WorkshopKeep {
	if f := ss.r.Keep; f != nil {
		return f()
	}
	return crafting.WorkshopKeep{}
}

func (ss *Sessions) ownTradeRequest(now time.Time) bool {
	f := ss.r.OwnTradeRequest
	return f != nil && f(now)
}

// adena is the adena the bot carries.
func (ss *Sessions) adena() int64 {
	if it, ok := ss.s.d.World.Inventory.ByTemplate(adenaID); ok {
		return int64(it.Count)
	}
	return 0
}

// refresh keeps the market board's copy at now.
func (ss *Sessions) refresh(now time.Time) {
	if f := ss.r.Board; f != nil {
		ss.board = f(now)
	}
}

// emptyBoard is what a board read before any refresh answers.
var emptyBoard botclient.MarketView

func (ss *Sessions) boardView() *botclient.MarketView {
	if ss.board == nil {
		return &emptyBoard
	}
	return ss.board
}

// Start is the opening of a session the town spell picked, by its kind (Hooks.Start): the buy
// store, the workshop and the sell store of its products. No decision for the loot sell store's
// kind. Off: none.
func (ss *Sessions) Start(now time.Time) (Action, bool) {
	if !ss.on() {
		return Action{}, false
	}
	switch s := ss.s; {
	case s.kind == Buy:
		return ss.startBuy(now)
	case s.kind == Manufacture:
		return ss.startManufacture(now)
	case s.products:
		return ss.startProducts(now)
	}
	return Action{}, false
}

// open opens a picked session of the store at now when it is ready as a store opening is, with
// work and no trade request of its own awaiting an answer; a bot not ready, or with no place,
// drops the pick and the town spell picks again.
func (ss *Sessions) open(now time.Time, k Kind, work func() bool) (Action, bool) {
	s := ss.s
	if now.Before(s.nextAt) || !s.tradeReady(now) || !work() || ss.ownTradeRequest(now) {
		s.drop()
		return Action{}, false
	}
	a, ok := s.Open(now, k)
	if !ok {
		s.drop()
	}
	return a, ok
}

// Packets is what the session of kind k sends (Hooks.Packets): the buy store's, the workshop's,
// and the title and list of the sell store of the products.
func (ss *Sessions) Packets(k Kind, products bool) Packets {
	if !ss.on() {
		return Packets{}
	}
	switch {
	case k == Buy:
		return ss.buyPackets()
	case k == Manufacture:
		return ss.manufacturePackets()
	case products:
		return ss.productPackets()
	}
	return Packets{}
}

// Ended clears the session's state when the store's session ends (Hooks.Ended): the buy store's
// rows and candidates, the workshop's book and rows, and the products' markup. The totals of the
// life stay in the store.
func (ss *Sessions) Ended() {
	if !ss.on() {
		return
	}
	ss.buy, ss.craft, ss.productMarkup = buySession{}, manufactureSession{}, 0
}

// Counted counts what a closed or listed session of kind k did (Hooks.Counted): the units the
// buy store took in and what they cost, or the fees the workshop brought in. A session not
// listed yet counts nothing.
func (ss *Sessions) Counted(k Kind) {
	if !ss.on() {
		return
	}
	switch k {
	case Buy:
		ss.countBought()
	case Manufacture:
		if ss.s.Counting() {
			ss.s.fees += ss.s.Gain()
		}
	}
}

// Listed tells the workshop's list went out at now (Hooks.Listed): its idle clock starts.
func (ss *Sessions) Listed(now time.Time) {
	if ss.on() {
		ss.craft.lastOrder = now
	}
}

// Deadline is the deadline d of a session of the workshop's kinds, cut to the end of the town
// spell it opens in (Hooks.Deadline).
func (ss *Sessions) Deadline(d time.Time) time.Time {
	if !ss.on() || ss.r.TownDeadline == nil {
		return d
	}
	return ss.r.TownDeadline(d)
}

// Publish adds to the listing of the open store what the workshop's kinds hold (Hooks.Publish):
// the Create Item level of every workshop's listing (a scroll sale reads it), a workshop's recipes
// with the level of its book page and its max MP, and a buy store's rows.
func (ss *Sessions) Publish(l *Listing) {
	if !ss.on() {
		return
	}
	if ss.workshops() {
		l.SetCreateItem(view.CraftLevel(ss.s.d.World, true))
	}
	switch ss.s.kind {
	case Manufacture:
		l.SetKind(botclient.StoreKindManufacture)
		l.SetCraft(ss.craft.rows)
		l.SetCreateItem(view.CraftLevel(ss.s.d.World, ss.craft.dwarven))
		l.SetMaxMP(ss.s.d.World.Self.MaxMP)
	case Buy:
		l.SetKind(botclient.StoreKindBuy)
		l.SetBuy(ss.buyMarketRows())
	}
}
