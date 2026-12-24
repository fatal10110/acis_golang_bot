package crafting

import (
	"math"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The workshop's Crystal D supply past its loot (#948, docs/crafter-market.md section 4,
// "Crystal D"): no spawned merchant sells Crystal D, so beside the looted D-grade gear it
// keeps to crystallize (crystalLoot) the workshop crystallizes the D-grade gear products it
// crafted that stayed unsold for WorkshopPolicy.ProductAge, and its buy store buys the
// D-grade gear fighters replace while its chains lack Crystal D, to crystallize it too; and
// its shop errand buys D-grade gear a spawned merchant sells (CrystalGearWants, #981) to
// crystallize as well.
//
// The port of crystal_supply.go of the present brain, with what it reads of the workshop and
// the store through Hooks.Workshop (docs/new-brain/crafting.md, "The crystal supply"): every
// function here answers as a bot with no workshop while those hooks are off. What stays out
// is the workshop's and the store's own state: stampProducts (the products' first sight, the
// aged marks) and noteBought (the buy store's gear rows) write the workshop's marks, so
// they are those lanes', which ask DGear.

// crystalD and crystalC are the Crystal: D-Grade and C-Grade templates.
const (
	crystalD = botclient.CrystalD
	crystalC = botclient.CrystalC
)

// keep is the workshop's keep sets as the hook answers them: the zero value with no hook.
func (c *Crafting) keep() WorkshopKeep {
	if h := c.hooks.Workshop.Keep; h != nil {
		return h()
	}
	return WorkshopKeep{}
}

// workshops reports whether the brain plays the workshop and the supply may run.
func (c *Crafting) workshops() bool {
	return c.on() && c.d.Cfg != nil && c.d.Cfg.Travel != nil && c.hooks.Workshop.On != nil && c.hooks.Workshop.On()
}

// private is the bot's own warehouse as the errand last knew it.
func (c *Crafting) private() Status {
	if c.d.Private == nil {
		return Status{}
	}
	return c.d.Private()
}

// loot, worth and unwanted are the workshop's tests of a gear item, false off.
func (c *Crafting) loot(it botclient.Item) bool {
	h := c.hooks.Workshop.Loot
	return h != nil && h(it)
}

func (c *Crafting) worth(it botclient.Item) bool {
	h := c.hooks.Workshop.Worth
	return h != nil && h(it)
}

func (c *Crafting) unwanted(it botclient.Item) bool {
	h := c.hooks.Workshop.Unwanted
	return h != nil && h(it)
}

// floor is the workshop tier's reserve floor, 0 with no shop.
func (c *Crafting) floor() int64 {
	if c.d.Floor == nil {
		return 0
	}
	return c.d.Floor()
}

// DGear reports whether template t is D-grade gear the workshop's Crystallize level
// crystallizes at a gain (WorthCrystallizing, Crystal D its yield). Off: false.
func (c *Crafting) DGear(t int32) bool {
	if !c.on() || c.d.Cfg == nil || c.d.Cfg.Travel == nil {
		return false
	}
	y, ok := c.d.Cfg.Travel.WorthCrystallizing(t, c.d.World.Skills[skillCrystallize].Level)
	return ok && y.Crystal() == crystalD
}

// Released reports whether carried item it is D-grade gear (DGear) the workshop's keep hook no
// longer keeps as a product but keeps to crystallize (the loot test: no customer asks for it
// on the board): a product the sell store left unsold for ProductAge (aged), or a piece its
// buy store or the shop errand bought to crystallize (bought). The craft step crystallizes it
// (unwanted gear); the sell store never lists it. Off: false.
func (c *Crafting) Released(it botclient.Item) bool {
	if !c.workshops() {
		return false
	}
	h := &c.hooks.Workshop
	if h.Aged == nil || h.Bought == nil || !h.Aged(it.ObjectID) && !h.Bought(it.ObjectID) {
		return false
	}
	return c.DGear(it.TemplateID) && c.loot(it)
}

// crystalHeld is how many units of crystal t the workshop holds: carried unequipped and in its
// private warehouse.
func (c *Crafting) crystalHeld(t int32) int64 {
	have := view.CarriedLoose(c.d.World, t)
	for _, r := range c.private().Contents {
		if r.TemplateID == t {
			have += int64(r.Count)
		}
	}
	return have
}

// CrystalDShort reports whether the workshop holds less Crystal D, carried and in its private
// warehouse, than one craft of each learned target's chain takes (the keep sets): the buy
// store then lists D-grade gear to crystallize (GearWork). A Soulshot D chain takes one per
// craft, and one crystallized piece gives 18 to several hundred. Off: false.
func (c *Crafting) CrystalDShort() bool {
	if !c.workshops() {
		return false
	}
	need := c.keep().Crystals[crystalD]
	return need > 0 && c.crystalHeld(crystalD) < need
}

// BuyGear reports whether the buy store lists template t at price as D-grade gear to
// crystallize while Crystal D is short: D-grade gear worth crystallizing (DGear) the keep hook
// would keep to crystallize (no customer asks for it), no chain's material, listable by the
// store (Hooks.Workshop.BuyListable), at a price over the merchant's buy-back (the fighters'
// sale errand sells their junk to no store paying less) and under what its crystals are worth
// by reference price, so the workshop never pays more than it gets. Off: false.
func (c *Crafting) BuyGear(t, price int32) bool {
	if !c.workshops() {
		return false
	}
	m, h := c.d.Cfg.Travel, c.hooks.Workshop.BuyListable
	if !c.DGear(t) || !c.loot(botclient.Item{TemplateID: t}) || c.keep().Materials[t] || h == nil || !h(t) {
		return false
	}
	y := m.Crystals()[t]
	return botclient.OverBuyBack(price, m.Prices()[t]) && int64(price) < int64(y.Count())*int64(m.Prices()[y.Crystal()])
}

// GearWork reports whether the buy store has D-grade gear to list while Crystal D is short: a
// template the bot holds (worn or carried) it would buy (BuyGear) at BuyMarkupMax, one unit of
// which budget covers. An enchanted piece lists no row (the server's CanPassBuy needs the
// template's first instance at the row's enchant, and a row is +0), so it is no work. Off:
// false.
func (c *Crafting) GearWork(budget int64) bool {
	if !c.workshops() || !c.CrystalDShort() {
		return false
	}
	markup := int64(c.d.Persona.Workshop.BuyMarkupMax)
	for _, it := range c.d.World.Inventory.Items {
		if it.Enchant != 0 {
			continue
		}
		// The buy store's price at the top of its markup (buyPrice), at least 1.
		p := int32(min(max(int64(c.d.Cfg.Travel.Prices()[it.TemplateID])*markup/100, 1), math.MaxInt32))
		if budget >= int64(p) && c.BuyGear(it.TemplateID, p) {
			return true
		}
	}
	return false
}

// crystalDLack is how many Crystal D the workshop lacks (#981): one craft of each learned
// target's chain and the planned exchange's (the Crystal C batch of list 1001,
// CrystalExchange), less what it holds and what the craft step's crystallizing of the D-grade
// gear it carries or stores to crystallize gives.
func (c *Crafting) crystalDLack() int64 {
	need := c.keep().Crystals[crystalD]
	if c.d.Planned != nil {
		if o, ok := c.d.Planned(); ok {
			need += o.Crystals[0]
		}
	}
	if need <= 0 {
		return 0
	}
	need -= c.crystalHeld(crystalD)
	due := func(it botclient.Item) {
		if y := c.d.Cfg.Travel.Crystals()[it.TemplateID]; y.Crystal() == crystalD && !it.Equipped && c.unwanted(it) {
			need -= int64(y.Count()) * int64(it.Count)
		}
	}
	for _, it := range c.d.World.Inventory.Items {
		due(it)
	}
	for _, r := range c.private().Contents {
		due(botclient.Item{TemplateID: r.TemplateID, Count: r.Count})
	}
	return max(need, 0)
}

// CrystalGearWants is the shop errand's workshop tier row of D-grade gear a spawned merchant
// sells, for the craft step to crystallize while the workshop lacks Crystal D (#981,
// docs/crafter-market.md section 4): the piece cheapest per crystal at the merchants' cheapest
// base price, the smallest of equal ones (fewest crystals), then the lowest template; enough of
// it for the lack, rounded up to a whole piece, no more than the adena past the workshop tier's
// floor buys (the workshop's own adena, never the clan's, D19). Only gear the workshop
// crystallizes at a gain (DGear) that its keep hook would keep to crystallize (no customer
// asks for it, no planned exchange takes it) and no chain's material. It needs the Crystallize
// skill; the craft step crystallizes the bought pieces (NoteShopGear marks them bought), which
// the gear errand never wears. Off: none.
func (c *Crafting) CrystalGearWants() []botwire.BuyRow {
	if !c.workshops() || c.d.Cfg.Travel.Recipes() == nil || c.d.World.Skills[skillCrystallize].Level < 1 {
		return nil
	}
	m := c.d.Cfg.Travel
	lack := c.crystalDLack()
	left := int64(view.Carried(c.d.World, adenaID)) - c.floor()
	if lack <= 0 || left <= 0 {
		return nil
	}
	k := c.keep()
	var best int32
	var bp, bc int64 // best's price and crystals
	for t, sold := range m.SpawnedSold() {
		p := int64(m.Cheapest()[t])
		if !sold || p <= 0 || p > left || !c.DGear(t) {
			continue
		}
		cr := int64(m.Crystals()[t].Count())
		if best != 0 && !cheaperPerCrystal(t, p, cr, best, bp, bc) {
			continue
		}
		if k.Materials[t] || !c.loot(botclient.Item{TemplateID: t, Count: 1}) {
			continue
		}
		best, bp, bc = t, p, cr
	}
	if best == 0 {
		return nil
	}
	n := min((lack+bc-1)/bc, left/bp)
	return []botwire.BuyRow{{Item: best, Count: int32(min(n, math.MaxInt32))}}
}

// cheaperPerCrystal reports whether D-grade gear t at price p for cr crystals ranks before best
// at bp for bc (CrystalGearWants): cheaper per crystal, then fewer crystals (the smaller
// piece), then the lower id.
func cheaperPerCrystal(t int32, p, cr int64, best int32, bp, bc int64) bool {
	d := p*bc - bp*cr
	return d < 0 || d == 0 && (cr < bc || cr == bc && t < best)
}

// crystalDCost is what a Crystal D costs the workshop as p adena for cr crystals: the D-grade
// gear spawned merchants sell cheapest per crystal at their cheapest base price (DGear,
// cheaperPerCrystal), about 605 a crystal; without one, Crystal D's reference price.
func (c *Crafting) crystalDCost() (p, cr int64) {
	m := c.d.Cfg.Travel
	var best int32
	for t, sold := range m.SpawnedSold() {
		tp, tc := int64(m.Cheapest()[t]), int64(m.Crystals()[t].Count())
		if sold && tp > 0 && c.DGear(t) && (best == 0 || cheaperPerCrystal(t, tp, tc, best, p, cr)) {
			best, p, cr = t, tp, tc
		}
	}
	if best == 0 {
		return int64(m.Prices()[crystalD]), 1
	}
	return p, cr
}

// shopGearBuy is the shop errand's last buy of CrystalGearWants' gear: its templates and the
// objects the bot carried when it sent the request, so the pieces it got are told from the
// ones it had (NoteShopGear). The brain's goroutine owns it.
type shopGearBuy struct {
	items []int32
	held  map[int32]bool
}

// NoteBuy notes a shop errand's purchase of rows before it goes out (shop's Hooks.NoteBuy):
// when a row is CrystalGearWants' gear, the carried objects then. Off: nothing.
func (c *Crafting) NoteBuy(rows []botwire.BuyRow) {
	if !c.workshops() {
		return
	}
	c.shopGear = shopGearBuy{}
	gear := c.CrystalGearWants()
	for _, r := range rows {
		if slices.ContainsFunc(gear, func(g botwire.BuyRow) bool { return g.Item == r.Item }) {
			c.shopGear.items = append(c.shopGear.items, r.Item)
		}
	}
	if len(c.shopGear.items) == 0 {
		return
	}
	c.shopGear.held = make(map[int32]bool, len(c.d.World.Inventory.Items))
	for id := range c.d.World.Inventory.Items {
		c.shopGear.held[id] = true
	}
}

// NoteShopGear marks bought, on an ItemList (the server's answer to the buy) or an
// InventoryUpdate, the carried objects of the shop errand's CrystalGearWants purchase (NoteBuy)
// the bot did not carry when it sent it (Hooks.Workshop.MarkBought): the craft step
// crystallizes them (Released) even when their template is a product, and the gear errand
// never wears them. The note ends once it marked some. Its inventory events are the
// workshop's to handle: the brain's handler noteShopGear (the inventory arm) calls it. Off: nothing.
func (c *Crafting) NoteShopGear() {
	if !c.workshops() {
		return
	}
	g, mark := &c.shopGear, c.hooks.Workshop.MarkBought
	if mark == nil || len(g.items) == 0 {
		return
	}
	marked := false
	for id, it := range c.d.World.Inventory.Items {
		if g.held[id] || !slices.Contains(g.items, it.TemplateID) {
			continue
		}
		mark(id)
		marked = true
	}
	if marked {
		*g = shopGearBuy{}
	}
}
