package botclient

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// workshopMaxRows is the most recipes a workshop lists: the server refuses
// a longer list and keeps the manage window (privatestore.MaxManufactureItems,
// network/recipeshop.go setWorkshopList).
const workshopMaxRows = 20

// manufactureSession is the workshop session's part of the store state
// (docs/crafter-market.md section 5.3). It is owned by the brain goroutine.
type manufactureSession struct {
	// dwarven is the book page the opening's manage list showed; book are
	// the recipe ids it named, the only ids a list may carry: the server
	// ends the connection over a recipe id it has not loaded.
	dwarven bool
	book    []int32
	// rows are the recipes the list carried, for the market board; cheapest
	// is the MP the cheapest of them costs a craft.
	rows     []marketCraftRow
	cheapest int32
	// lastOrder is when the open workshop took its last order, the list's
	// time before any.
	lastOrder time.Time
	// orders and fees are what the bot's workshops took in over its life:
	// the orders counted (made or failed) and the adena they brought in.
	orders int
	fees   int64
}

// end clears the session, keeping the life totals.
func (m *manufactureSession) end() {
	*m = manufactureSession{orders: m.orders, fees: m.fees}
}

// manufactureWork is the manufacture kind's has-work predicate for the
// session selector: any recipe in the book.
func (b *Brain) manufactureWork() bool {
	book := &b.world.Recipes
	return len(book.Dwarven)+len(book.Common) > 0
}

// pickSession picks the town spell's next store session at now
// (sessionSelector) when none runs, none is picked and the store may open
// again: the kind it picks is the store's next opening, which rule "store"
// starts; the sell kind is a sell store of the workshop's products
// (storeState.products).
func (b *Brain) pickSession(now time.Time) {
	st := &b.store
	if st.active() || b.world.Self.StoreType != 0 || st.kind != storeSell || st.products || now.Before(st.nextAt) || b.handoverHolds(now) {
		return
	}
	if k, ok := b.ws.sessions.next(); ok {
		st.kind, st.products = k, k == storeSell
	}
}

// startManufacture starts a workshop opening the session selector picked:
// in a town of the store registry with room on its workshop place, ready as
// a store opening is (tradeReady), with a recipe in the book and no trade
// request of its own awaiting an answer. A bot not ready, or with no place,
// drops the pick; the town spell picks again.
func (b *Brain) startManufacture(now time.Time) (Action, bool) {
	st := &b.store
	if now.Before(st.nextAt) || !b.tradeReady(now) || !b.manufactureWork() || b.ownTradeRequest(now) {
		st.kind = storeSell
		b.releaseStore()
		return Action{}, false
	}
	a, ok := b.openStore(now, storeManufacture)
	if !ok {
		st.kind = storeSell
	}
	return a, ok
}

// manufactureManage is the workshop opening's request (RequestActionUse):
// the dwarven book page (action 37) for a bot with Create Item and a
// dwarven recipe, else the common page (action 51).
func (b *Brain) manufactureManage() []byte {
	if len(b.world.Recipes.Dwarven) > 0 && b.world.Skills[skillCreateItem].Level > 0 {
		return storeKinds[storeManufacture].manage()
	}
	return botwire.EncodeRequestActionUse(botwire.ActionCommonManufacture)
}

// workshopManageList takes the workshop manage list the opening asked for
// at now: the recipe ids of its book page, the only ones the list may
// carry, and a fresh copy of the market board the list's order reads. One
// arriving after the list went out is the server refusing it (a recipe not
// on the page, a set-up check; network/recipeshop.go setWorkshopList): the
// opening is taken down.
func (b *Brain) workshopManageList(e RecipeShopManageList, now time.Time) {
	st := &b.store
	if e.OwnerID != b.world.Self.ObjectID || st.kind != storeManufacture {
		return
	}
	switch st.step {
	case storeAskManage:
		st.craft.dwarven, st.craft.book = e.Dwarven, make([]int32, 0, len(e.Book))
		for _, r := range e.Book {
			st.craft.book = append(st.craft.book, r.RecipeID)
		}
		st.step = storeManage
		b.readBoard(now)
	case storeTitled, storeListed:
		st.step = storeQuit
	}
}

// workshopRows is the workshop's list (docs/crafter-market.md section
// 5.3): at most workshopMaxRows of the recipes the manage list named that
// the travel map knows, in order the recipes paired with a hand-over this
// bot claimed, the learned targets' recipes and their intermediates, the
// recipes the board's demand names, then the rest by product value; each
// at its fee (workshopFee). It keeps the rows for the market board.
func (b *Brain) workshopRows() []botwire.WorkshopOffer {
	m, c := b.cfg.Travel, &b.store.craft
	named := make(map[int32]bool, len(c.book))
	for _, id := range c.book {
		if _, ok := m.recipes[id]; ok {
			named[id] = true
		}
	}
	var order []int32
	add := func(id int32) {
		if named[id] {
			order, named[id] = append(order, id), false
		}
	}
	self := b.world.Self.ObjectID
	for _, h := range b.board.handovers {
		if h.crafter == self {
			add(h.recipe)
		}
	}
	in := b.workshopInput(map[int32]int64{}, map[int32]int64{})
	for _, t := range craftplan.Targets(in, b.workshopGear()) {
		if !t.Learned {
			continue
		}
		add(t.Recipe)
		if need, ok := craftplan.Shortfall(in, craftplan.DefaultConfig(), t.Recipe, 1); ok {
			for _, s := range need.Steps {
				add(s.Recipe)
			}
		}
	}
	for _, d := range b.board.demand {
		add(d.recipe)
		for _, id := range c.book {
			if m.recipes[id].Product.ItemID == d.item {
				add(id)
			}
		}
	}
	var rest []int32
	for _, id := range c.book {
		if named[id] {
			rest = append(rest, id)
		}
	}
	slices.SortStableFunc(rest, func(x, y int32) int { return cmp.Compare(b.productValue(y), b.productValue(x)) })
	for _, id := range rest {
		add(id)
	}
	order = order[:min(len(order), workshopMaxRows)]
	rows := make([]botwire.WorkshopOffer, 0, len(order))
	c.rows, c.cheapest = c.rows[:0], 0
	for i, id := range order {
		r, fee := m.recipes[id], b.workshopFee(id)
		rows = append(rows, botwire.WorkshopOffer{RecipeID: id, Cost: fee})
		c.rows = append(c.rows, marketCraftRow{recipe: id, product: r.Product.ItemID, fee: fee})
		if i == 0 || r.MPCost < c.cheapest {
			c.cheapest = r.MPCost
		}
	}
	return rows
}

// productValue is the reference value of what one craft of recipe id
// makes: its product's reference price times the yield, 0 for none known.
func (b *Brain) productValue(id int32) int64 {
	p := b.cfg.Travel.recipes[id].Product
	return int64(b.cfg.Travel.prices[p.ItemID]) * int64(max(p.Count, 1))
}

// workshopFee is the workshop's fee for recipe id (docs/crafter-market.md
// section 4): FeePercent percent of its product value, at least FeeMin, at
// most the largest int32 the list carries; FeeMin for a product with no
// reference price.
func (b *Brain) workshopFee(id int32) int32 {
	p := &b.persona.Workshop
	fee := max(b.productValue(id)*int64(p.FeePercent)/100, int64(p.FeeMin))
	return int32(min(fee, math.MaxInt32))
}

// workshopOrder counts an order the open workshop took at now from the
// crafter's system message of it (network/recipe.go sendCraftNotices):
// made for a customer (one unit or several) or failed. The workshop sends
// nothing per order; its fee shows in the adena counted at the close.
func (b *Brain) workshopOrder(e SystemMessage, now time.Time) {
	st := &b.store
	if st.kind != storeManufacture || st.step != storeOpen && st.step != storeListed {
		return
	}
	switch e.ID {
	case msgS2CreatedForS1ForS3Adena, msgS2S3SCreatedForS1ForS4Adena, msgCreationOfS2ForS1AtS3AdenaFail:
		st.craft.orders++
		st.craft.lastOrder = now
	}
}

// workshopIdle reports whether the open workshop idles at now: no order
// for WorkshopPolicy.MPIdle with MP under the cheapest listed recipe's cost,
// which no customer can order.
func (b *Brain) workshopIdle(now time.Time) bool {
	st, idle := &b.store, b.persona.Workshop.MPIdle
	return st.kind == storeManufacture && st.step == storeOpen && idle > 0 &&
		b.world.Self.MP < st.craft.cheapest && now.Sub(st.craft.lastOrder) >= idle
}

// workshopDeadline is a workshop session's deadline d, at the latest the
// end of the town spell it opens in: the hunting spell starts then.
func (b *Brain) workshopDeadline(d time.Time) time.Time {
	c := &b.ws
	if c.town && !c.until.IsZero() && (d.IsZero() || c.until.Before(d)) {
		return c.until
	}
	return d
}

// craftLevel is the level of the craft of the workshop's book page: Create
// Item for the dwarven page, Common Craft for the common one.
func (b *Brain) craftLevel(dwarven bool) int32 {
	if dwarven {
		return b.world.Skills[skillCreateItem].Level
	}
	return b.world.Skills[skillCommonCraft].Level
}
