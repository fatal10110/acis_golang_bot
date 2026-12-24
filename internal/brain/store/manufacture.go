package store

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// workshopMaxRows is the most recipes a workshop lists: the server refuses a longer list and keeps
// the manage window (privatestore.MaxManufactureItems, network/recipeshop.go setWorkshopList).
const workshopMaxRows = 20

// manufactureSession is the workshop session's part of the state (docs/crafter-market.md section
// 5.3).
type manufactureSession struct {
	// dwarven is the book page the opening's manage list showed; book are the recipe ids it named,
	// the only ids a list may carry: the server ends the connection over a recipe id it has not
	// loaded.
	dwarven bool
	book    []int32
	// rows are the recipes the list carried, for the market board; cheapest is the MP the
	// cheapest of them costs a craft.
	rows     []botclient.MarketCraftRow
	cheapest int32
	// lastOrder is when the open workshop took its last order, the list's time before any.
	lastOrder time.Time
}

func (ss *Sessions) manufacturePackets() Packets {
	return Packets{
		Manage: ss.manufactureManage,
		Quit:   botwire.EncodeRequestRecipeShopManageQuit,
		Title: func() []byte {
			if t := ss.s.d.Persona.Workshop.Title; t != "" && TitleFits(t) {
				return botwire.EncodeRequestRecipeShopMessageSet(t)
			}
			return nil
		},
		List: func() []byte {
			if rows := ss.workshopRows(); len(rows) > 0 {
				return botwire.EncodeRequestRecipeShopListSet(rows)
			}
			return nil
		},
		Open: []uint8{typeManufacture},
	}
}

// ManufactureWork is the manufacture kind's has-work predicate for the session selector: any
// recipe in the book. Off: false.
func (ss *Sessions) ManufactureWork() bool {
	return ss.on() && view.ManufactureWork(ss.s.d.World)
}

// startManufacture starts a workshop opening the session selector picked: in a town of the store
// registry with room on its workshop place, ready as a store opening is (tradeReady), with a recipe
// in the book and no trade request of its own awaiting an answer.
func (ss *Sessions) startManufacture(now time.Time) (Action, bool) {
	return ss.open(now, Manufacture, ss.ManufactureWork)
}

// manufactureManage is the workshop opening's request (RequestActionUse): the dwarven book page
// (action 37) for a bot with Create Item and a dwarven recipe, else the common page (action 51).
func (ss *Sessions) manufactureManage() []byte {
	w := ss.s.d.World
	if len(w.Recipes.Dwarven) > 0 && view.CraftLevel(w, true) > 0 {
		return botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)
	}
	return botwire.EncodeRequestActionUse(botwire.ActionCommonManufacture)
}

// WorkshopManageList takes the workshop manage list the opening asked for at now: the recipe ids of
// its book page, the only ones the list may carry, and a fresh copy of the market board the list's
// order reads. One arriving after the list went out is the server refusing it (a recipe not on the
// page, a set-up check; network/recipeshop.go setWorkshopList): the opening is taken down. It is
// the handler "workshopManageList". Off: nothing.
func (ss *Sessions) WorkshopManageList(e botclient.RecipeShopManageList, now time.Time) {
	if !ss.on() || e.OwnerID != ss.s.d.World.Self.ObjectID || ss.s.kind != Manufacture {
		return
	}
	switch ss.s.step {
	case askManage:
		c := &ss.craft
		c.dwarven, c.book = e.Dwarven, make([]int32, 0, len(e.Book))
		for _, r := range e.Book {
			c.book = append(c.book, r.RecipeID)
		}
		ss.s.setStep(manage)
		ss.refresh(now)
	case titled, listed:
		ss.s.setStep(quit)
	}
}

// workshopRows is the workshop's list (docs/crafter-market.md section 5.3): at most
// workshopMaxRows of the recipes the manage list named that the travel map knows, in order the
// recipes paired with a hand-over this bot claimed, the learned targets' recipes and their
// intermediates, the recipes the board's demand names, then the rest by product value; each at its
// fee (workshopFee). It keeps the rows for the market board.
func (ss *Sessions) workshopRows() []botwire.WorkshopOffer {
	d := ss.s.d
	m, c := d.Cfg.Travel, &ss.craft
	named := make(map[int32]bool, len(c.book))
	for _, id := range c.book {
		if _, ok := m.Recipes()[id]; ok {
			named[id] = true
		}
	}
	var order []int32
	add := func(id int32) {
		if named[id] {
			order, named[id] = append(order, id), false
		}
	}
	self, board := d.World.Self.ObjectID, ss.boardView()
	for _, h := range board.Handovers() {
		if h.Crafter() == self {
			add(h.Recipe())
		}
	}
	in := view.WorkshopInput(d.World, d.Persona, m, map[int32]int64{}, map[int32]int64{})
	var gear map[int32]int64
	if ss.r.Gear != nil {
		gear = ss.r.Gear()
	}
	for _, t := range craftplan.Targets(in, gear) {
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
	for _, dm := range board.Demand() {
		add(dm.Recipe())
		for _, id := range c.book {
			if m.Recipes()[id].Product.ItemID == dm.Item() {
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
	slices.SortStableFunc(rest, func(x, y int32) int { return cmp.Compare(ss.productValue(y), ss.productValue(x)) })
	for _, id := range rest {
		add(id)
	}
	order = order[:min(len(order), workshopMaxRows)]
	rows := make([]botwire.WorkshopOffer, 0, len(order))
	c.rows, c.cheapest = c.rows[:0], 0
	for i, id := range order {
		r, fee := m.Recipes()[id], ss.workshopFee(id)
		rows = append(rows, botwire.WorkshopOffer{RecipeID: id, Cost: fee})
		var row botclient.MarketCraftRow
		row.SetRecipe(id)
		row.SetProduct(r.Product.ItemID)
		row.SetFee(fee)
		c.rows = append(c.rows, row)
		if i == 0 || r.MPCost < c.cheapest {
			c.cheapest = r.MPCost
		}
	}
	return rows
}

// productValue is the reference value of what one craft of recipe id makes: its product's
// reference price times the yield, 0 for none known.
func (ss *Sessions) productValue(id int32) int64 {
	m := ss.s.d.Cfg.Travel
	p := m.Recipes()[id].Product
	return int64(m.Prices()[p.ItemID]) * int64(max(p.Count, 1))
}

// workshopFee is the workshop's fee for recipe id (docs/crafter-market.md section 4): FeePercent
// percent of its product value, at least FeeMin, at most the largest int32 the list carries; FeeMin
// for a product with no reference price.
func (ss *Sessions) workshopFee(id int32) int32 {
	p := &ss.s.d.Persona.Workshop
	fee := max(ss.productValue(id)*int64(p.FeePercent)/100, int64(p.FeeMin))
	return int32(min(fee, math.MaxInt32))
}

// WorkshopOrder counts an order the open workshop took at now from the crafter's system message of
// it (network/recipe.go sendCraftNotices): made for a customer (one unit or several) or failed. The
// workshop sends nothing per order; its fee shows in the adena counted at the close. It is the
// handler "workshopOrder". Off: nothing.
func (ss *Sessions) WorkshopOrder(e botclient.SystemMessage, now time.Time) {
	if !ss.on() || ss.s.kind != Manufacture || !ss.s.Counting() {
		return
	}
	switch e.ID {
	case botclient.MsgS2CreatedForS1ForS3Adena, botclient.MsgS2S3SCreatedForS1ForS4Adena, botclient.MsgCreationOfS2ForS1AtS3AdenaFail:
		ss.s.orders++
		ss.craft.lastOrder = now
	}
}

// Idle reports whether the open workshop idles at now: no order for WorkshopPolicy.MPIdle with MP
// under the cheapest listed recipe's cost, which no customer can order (Hooks.Idle). Off: false.
func (ss *Sessions) Idle(now time.Time) bool {
	if !ss.on() {
		return false
	}
	idle := ss.s.d.Persona.Workshop.MPIdle
	return ss.s.kind == Manufacture && ss.s.step == open && idle > 0 &&
		ss.s.d.World.Self.MP < ss.craft.cheapest && now.Sub(ss.craft.lastOrder) >= idle
}
