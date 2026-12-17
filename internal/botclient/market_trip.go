package botclient

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	// workshopBuysGap is how often a workshop plans its own market buys
	// again (planWorkshopWants): the plan runs the targets and up to
	// workshopCrafts shortfalls, too dear for every tick.
	workshopBuysGap = time.Minute
	// demandGap is how often a customer computes its board demand again
	// (publishDemand).
	demandGap = time.Minute
)

// Listing is owner's listing of kind on board copy v, false for none.
func (v *MarketView) Listing(owner int32, kind storeKind) (MarketListing, bool) {
	for _, l := range v.listings {
		if l.owner == owner && l.kind == kind {
			return l, true
		}
	}
	return MarketListing{}, false
}

// listedWants reports whether a sell store listing rows has a row that
// one of wants buys: a template counting toward the want (storeUnits) at
// or under the want's cap for it (offerCap), one of it paid by the adena
// past the want's tier floor (for the project tier, its ProjectShare of
// it). Board rows carry no reference price: the travel map's caps them.
func (b *Brain) listedWants(rows []MarketSellRow, wants []want) bool {
	adena := int64(b.carried(adenaID))
	for _, w := range wants {
		t := w.tier
		if _, ok := b.gearItem(w.Item); ok {
			t = max(t, tierGear)
		}
		left := adena - b.floor(t)
		if w.tier == tierProject {
			left = b.projectShare(left)
		}
		for _, r := range rows {
			if storeUnits(w.Item, r.item) == 0 || r.count < 1 || r.price < 0 {
				continue
			}
			if limit, ok := b.offerCap(w, r.item, 0); ok && int64(r.price) <= limit && int64(r.price) <= left {
				return true
			}
		}
	}
	return false
}

// townListings are the market board's listings of kind (the brain's copy,
// readBoard) in the town the bot stands in (StoreRegistry.town) whose
// owner is out of sight and not the bot: what a visit in that town walks
// to (docs/crafter-market.md 7.1 to 7.3), a sell store for a supply trip
// (startMarket), a buy store for a sale (startSale), a workshop for a
// chain step (startOrder). The caller checks the rows. A listing in
// another town is not: choosing a farther town is backlog (planTown
// unchanged). Nil outside a town or without a board.
func (b *Brain) townListings(now time.Time, kind storeKind) []MarketListing {
	r := b.cfg.Market
	if r == nil {
		return nil
	}
	town, ok := r.Town(b.world.Self.Position(now))
	if !ok {
		return nil
	}
	var out []MarketListing
	for _, l := range b.readBoard(now).listings {
		if l.kind == kind && l.town == town && l.owner != b.world.Self.ObjectID && b.world.Object(l.owner) == nil {
			out = append(out, l)
		}
	}
	return out
}

// walkListed is the next leg of the market visit toward a store the market
// board lists, its owner out of sight: through the walker (goTo, the frame
// pacer) to where the listing stands (walkTo). The listing read is the
// visit's kind: a buy store for a sale (m.buyer), a workshop for an order
// (m.workshop), else a sell store. It reports false, ending the visit,
// once the listing is gone from the board or stands elsewhere, the walk
// there is unreachable, or the bot stood there visitLook with the owner
// still out of sight.
func (b *Brain) walkListed(now time.Time) (Action, bool) {
	m := &b.market
	kind := storeSell
	switch {
	case m.buyer:
		kind = storeBuy
	case m.workshop:
		kind = storeManufacture
	}
	if l, ok := b.readBoard(now).Listing(m.v.obj, kind); !ok || l.at != m.v.at {
		m.v.why = reasonLost
		return Action{}, false
	}
	return b.walkTo(&m.v, now)
}

// boardListings takes the board's sell store listings (the brain's copy)
// into the listing cache, as a peek would read them: a board listing is
// read without a click (docs/crafter-market.md 7.1). Each owner's rows at
// or under their price cap (marketCap) replace its listing; an owner the
// board no longer lists loses its board listing (endListing, the price
// held for ListingTTL). The bot's own store is left out. readBoard calls it
// when the board's version moved.
func (b *Brain) boardListings(now time.Time) {
	p, k := &b.persona.Market, &b.listings
	if p.ListingTTL <= 0 || p.MaxOverReference <= 0 || b.cfg.Travel == nil {
		return
	}
	listed := make(map[int32]bool)
	for _, l := range b.board.listings {
		if l.kind != storeSell || l.owner == b.world.Self.ObjectID {
			continue
		}
		listed[l.owner] = true
		b.endListing(l.owner, now)
		var rows []listingRow
		for _, r := range l.sell {
			if r.count < 1 || r.price <= 0 {
				continue
			}
			if limit, ok := b.marketCap(r.item, 0); ok && int64(r.price) <= limit {
				rows = append(rows, listingRow{item: r.item, enchant: int32(r.enchant), count: r.count, price: int64(r.price)})
			}
		}
		if len(rows) > 0 {
			if k.listings == nil {
				k.listings = make(map[int32]storeListing)
			}
			k.listings[l.owner] = storeListing{rows: rows, read: now, board: true}
		}
	}
	for owner, l := range k.listings {
		if l.board && !listed[owner] {
			b.endListing(owner, now)
		}
	}
	b.priceListings()
}

// workshopBuys are a workshop's own buys (tierWorkshop, D54), planned at
// planWorkshopWants: lacks are its crafts' shortfall the market errand
// buys, ore its shot crafts' shortfall a spawned merchant sells, which the
// shop errand buys (workshopOre), and carriedAt what it carried of each
// then; scrolls its recipe targets' scrolls. It is owned by the brain
// goroutine.
type workshopBuys struct {
	next      time.Time
	lacks     []datapack.Ingredient
	ore       []datapack.Ingredient
	carriedAt map[int32]int32
	scrolls   []want
}

// planWorkshopWants plans a workshop's own market buys at now, once per
// workshopBuysGap (docs/crafter-market.md section 4): the base materials
// the best workshopCrafts learned targets (craftplan.Targets on the board's
// demand, workshopGear) lack from what it carries and stores, each chain
// checked against the stock the ones before it leave (as workshopStock);
// beside those, one craft of each learned shot target (workshopShot) whose
// crystal the stock holds, its ore a spawned merchant sells for the shop
// errand (ore), so no ore is bought for a crystal the workshop lacks and no
// crystal is bought for a shot; and the scroll of each target not learned
// that it neither carries nor stores and whose book page has room, at most
// at the target's capped value (recipeWorth). Nothing before the private
// warehouse was looked at.
func (b *Brain) planWorkshopWants(now time.Time) {
	c := &b.ws.buys
	if !b.workshops() || now.Before(c.next) {
		return
	}
	*c = workshopBuys{next: now.Add(workshopBuysGap)}
	st := &b.wh.private
	if !st.Known {
		return
	}
	carried := b.craftStock()
	stock := make(map[int32]int64)
	for _, r := range st.Contents {
		stock[r.TemplateID] += int64(r.Count)
	}
	in := b.workshopInput(carried, stock)
	left := in
	left.Inventory, left.Stock = maps.Clone(carried), maps.Clone(stock)
	lacks, ore := make(map[int32]int32), make(map[int32]int32)
	planned := make(map[bool]int) // scrolls planned per book page, by dwarven
	crafts := 0
	for _, t := range craftplan.Targets(in, b.workshopGear()) {
		if !t.Learned {
			if w := b.scrollWant(t, stock, planned); w.Count > 0 && !slices.ContainsFunc(c.scrolls, func(o want) bool { return o.Item == w.Item }) {
				c.scrolls = append(c.scrolls, w)
				planned[b.cfg.Travel.recipes[t.Recipe].Dwarven]++
			}
			continue
		}
		shot := b.workshopShot(t.Product)
		if crafts == workshopCrafts && !shot {
			continue
		}
		need, ok := craftplan.Shortfall(left, craftplan.DefaultConfig(), t.Recipe, 1)
		if !ok || need.Exhausted || b.shotWithoutCrystal(t.Product, need.Lacks) {
			continue
		}
		if !shot {
			crafts++
		}
		for _, g := range need.Takes {
			id, n := g.ItemID, int64(g.Count)
			from := min(n, left.Inventory[id])
			left.Inventory[id] -= from
			left.Stock[id] = max(0, left.Stock[id]-(n-from))
		}
		for _, g := range need.Lacks {
			switch {
			case g.ItemID == adenaID:
			case shot && b.cfg.Travel.spawnedSold[g.ItemID]:
				ore[g.ItemID] += g.Count
			default:
				lacks[g.ItemID] += g.Count
			}
		}
	}
	c.carriedAt = make(map[int32]int32, len(lacks)+len(ore))
	for _, id := range slices.Sorted(maps.Keys(lacks)) {
		c.lacks = append(c.lacks, datapack.Ingredient{ItemID: id, Count: lacks[id]})
		c.carriedAt[id] = b.carried(id)
	}
	for _, id := range slices.Sorted(maps.Keys(ore)) {
		c.ore = append(c.ore, datapack.Ingredient{ItemID: id, Count: ore[id]})
		c.carriedAt[id] = b.carried(id)
	}
}

// scrollWant is the market want of recipe target t's scroll, its count 0
// when the workshop carries or stores it, its book page has no room left
// past the recipes on it and the scrolls already planned for it (planned,
// by dwarven page), or the target's capped value is none.
func (b *Brain) scrollWant(t craftplan.Target, stock map[int32]int64, planned map[bool]int) want {
	most := b.recipeWorth(t)
	if most <= 0 || t.Scroll == 0 || stock[t.Scroll] > 0 {
		return want{}
	}
	if _, ok := b.world.Inventory.ByTemplate(t.Scroll); ok {
		return want{}
	}
	dwarven, common := b.bookRoom()
	book := &b.world.Recipes
	if r := b.cfg.Travel.recipes[t.Recipe]; r.Dwarven && len(book.Dwarven)+planned[true] >= int(dwarven) || !r.Dwarven && len(book.Common)+planned[false] >= int(common) {
		return want{}
	}
	return want{buyRow: buyRow{Item: t.Scroll, Count: 1}, tier: tierWorkshop, most: most}
}

// recipeWorth is the planner's capped value of recipe target t's scroll:
// the target's value (craftplan.Target.Value) up to
// SpotPolicy.RecipeValueMax.
func (b *Brain) recipeWorth(t craftplan.Target) int64 {
	return min(t.Value, b.persona.Spots.RecipeValueMax)
}

// workshopOre are the shop errand's workshop tier rows (planWorkshopWants):
// the shot crafts' ore a spawned merchant sells, each less what the bot
// carries of it over what it carried then. The merchant's base price bounds
// what a row costs; the workshop's own adena above the tier's floor pays,
// never the clan's (D19).
func (b *Brain) workshopOre() []buyRow {
	c := &b.ws.buys
	var out []buyRow
	for _, g := range c.ore {
		if n := g.Count - max(b.carried(g.ItemID)-c.carriedAt[g.ItemID], 0); n > 0 {
			out = append(out, buyRow{Item: g.ItemID, Count: n})
		}
	}
	return out
}

// workshopWants are the workshop tier's wants (planWorkshopWants): each
// lack less what the bot carries of it over what it carried then, and the
// recipe scrolls it still does not carry.
func (b *Brain) workshopWants() []want {
	c := &b.ws.buys
	var out []want
	for _, g := range c.lacks {
		if n := g.Count - max(b.carried(g.ItemID)-c.carriedAt[g.ItemID], 0); n > 0 {
			out = append(out, want{buyRow: buyRow{Item: g.ItemID, Count: n}, tier: tierWorkshop})
		}
	}
	for _, w := range c.scrolls {
		if _, ok := b.world.Inventory.ByTemplate(w.Item); !ok {
			out = append(out, w)
		}
	}
	return out
}

// customerDemand is what a customer last published to the board's demand
// (publishDemand), its next-grade pieces, its project's ingredients and its
// source pieces. It is owned by the brain goroutine.
type customerDemand struct {
	next     time.Time
	sent     []DemandPiece
	grade    []GradePiece
	projects []WantPiece
	sources  []WantPiece
}

// publishDemand publishes, at now, a bot's recipe project's drop-only
// ingredients (projectPieces), and a customer's gear goal pieces to the
// market board's demand (docs/crafter-market.md section 6), its
// next-grade pieces (gradePieces, DH3) and its ledger source pieces
// (sourcePieces, DH8), each computed once per demandGap and sent only when
// they changed. A workshop is no customer. The board
// drops them when the bot stops (StoreRegistry.leave).
func (b *Brain) publishDemand(now time.Time) {
	r, d, self := b.cfg.Market, &b.demand, b.world.Self.ObjectID
	if r == nil || self == 0 || now.Before(d.next) {
		return
	}
	d.next = now.Add(demandGap)
	if p := b.projectPieces(); !slices.Equal(p, d.projects) {
		r.SetProjects(self, p)
		d.projects = p
	}
	if b.workshops() {
		return
	}
	if g := b.gradePieces(); !slices.Equal(g, d.grade) {
		r.SetNextGrade(self, g)
		d.grade = g
	}
	if s := b.sourcePieces(); !slices.Equal(s, d.sources) {
		r.SetSources(self, s)
		d.sources = s
	}
	pieces := b.demandPieces()
	if slices.Equal(pieces, d.sent) {
		return
	}
	r.SetDemand(self, pieces)
	d.sent = pieces
}

// gradePieces are a customer's next-grade pieces (DH3,
// docs/demand-hunts.md), by their own selector, not the gear plan's: at the
// grade above its Expertise's, within GearPolicy.MaxGrade, the pieces of
// one armor set of its class's armor kind and one weapon of its class's
// first weapon type (else the one it wields) whose source is a drop, a
// spoil or a craft (ledgerIndex.gradeGoal). Each is at its reference price
// as most, and pays it bounded by the adena past its gear tier's floor.
// Only the ledger reads them: today's readers of the demand pieces
// (workshopGear, the crystallize and buy-gear skips, askedShot, the
// manufacture rows) never see them.
func (b *Brain) gradePieces() []GradePiece {
	r, m := b.cfg.Market, b.cfg.Travel
	next := b.world.Skills[expertiseSkill].Level + 1
	if r == nil || m == nil || next > b.persona.Gear.MaxGrade || int(next) > len(expertiseLevels) {
		return nil
	}
	cls := b.gearClass()
	weapon := ""
	if len(cls.Weapons) > 0 {
		weapon = cls.Weapons[0]
	} else if g, ok := b.gearItem(b.worn()[slotWeapon].TemplateID); ok {
		weapon = g.kind
	}
	left := max(int64(b.carried(adenaID))-b.floor(tierGear), 0)
	var out []GradePiece
	for _, id := range r.index.GradeGoal(next, cls.Armor, cls.Shield, weapon) {
		most := int64(m.prices[id])
		out = append(out, GradePiece{item: id, most: most, pays: min(most, left)})
	}
	return out
}

// projectPieces are the open recipe project's drop-only ingredients the
// bot still lacks (projectSession.hunt), by item (DH3): the units not come
// since the plan, at the reference price bounded by the adena past the
// project tier's floor, 0 with none.
func (b *Brain) projectPieces() []WantPiece {
	s, m := &b.proj, b.cfg.Travel
	if len(s.hunt) == 0 || m == nil {
		return nil
	}
	left := max(int64(b.carried(adenaID))-b.floor(tierProject), 0)
	units := make(map[int32]int32)
	for _, g := range s.lacks {
		if s.hunt[g.ItemID] {
			units[g.ItemID] += g.Count
		}
	}
	var out []WantPiece
	for _, id := range slices.Sorted(maps.Keys(units)) {
		if n := units[id] - max(b.carried(id)-s.carriedAt[id], 0); n > 0 {
			out = append(out, WantPiece{item: id, units: n, price: min(int64(m.prices[id]), left)})
		}
	}
	return out
}

// demandPieces are the gear goal's pieces (gearGoal) as board demand: the
// most the bot pays for each (marketCap), the recipe that makes it
// (recipeFor) and one unit, then the shots the workshops craft for its
// weapons (demandShots) the same way, one craft's batch of them a unit
// (the recipe's product count). A piece with no cap is left out: no store
// sells it to the bot. Each pays its most bounded by the adena past the gear
// tier's floor (DH6), as gradePieces; a piece at pays 0 stays.
func (b *Brain) demandPieces() []DemandPiece {
	goal, _ := b.gearGoal()
	shots := b.demandShots(goal)
	left := max(int64(b.carried(adenaID))-b.floor(tierGear), 0)
	var out []DemandPiece
	for _, id := range slices.Concat(goal, shots) {
		most, ok := b.marketCap(id, 0)
		if !ok || most <= 0 {
			continue
		}
		p := DemandPiece{item: id, most: most, pays: min(most, left), recipe: b.recipeFor(id), units: 1}
		if slices.Contains(shots, id) && p.recipe != 0 {
			p.units = max(b.cfg.Travel.recipes[p.recipe].Product.Count, 1)
		}
		out = append(out, p)
	}
	return out
}

// demandShots are the shot templates the bot asks the workshops for
// (#948), lowest first: per weapon it wields or wears next (shotWeapons)
// and per weapon of its gear goal, the shots it charges (shotsFor) that a
// workshop crafts (workshopShot: no spawned merchant sells them) and a
// recipe makes. Each such customer adds one to the shot's demand weight
// (workshopGear), so the workshops value its recipe by the fighters that
// need it, not by one craft's 156 shots: the scroll's worth in the hunt
// and on the market (recipeWorth) grows with them.
func (b *Brain) demandShots(goal []int32) []int32 {
	ws := b.shotWeapons()
	for _, id := range goal {
		if w, ok := b.cfg.Travel.weapons[id]; ok {
			ws = append(ws, w)
		}
	}
	var out []int32
	for _, w := range ws {
		for _, id := range b.shotsFor(w) {
			if !slices.Contains(out, id) && b.workshopShot(id) && b.recipeFor(id) != 0 {
				out = append(out, id)
			}
		}
	}
	slices.Sort(out)
	return out
}

// recipeFor is the recipe making product: the lowest level one, then the
// lowest id; 0 for none.
func (b *Brain) recipeFor(product int32) int32 {
	var low *datapack.Recipe
	for _, r := range b.cfg.Travel.recipes {
		if r.Product.ItemID == product && (low == nil || r.Level < low.Level || r.Level == low.Level && r.ID < low.ID) {
			low = &r
		}
	}
	if low == nil {
		return 0
	}
	return low.ID
}
