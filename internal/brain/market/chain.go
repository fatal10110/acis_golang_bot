package market

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	// chainReplan is how often the chain is planned again without a cause (a workshop's
	// list read, an order's outcome).
	chainReplan = 30 * time.Second
	// orderCheckGap is how often a workshop in sight is checked for a step the bot can
	// order (startOrder).
	orderCheckGap = 5 * time.Second
)

// chain is the customer's workshop chain (docs/crafter-market.md section 7.3, D52): the
// gear goal piece a known workshop crafts and no store offers within its cap, planned
// with craftplan over what the bot carries and stores. The brain's goroutine owns it.
type chain struct {
	// recipe makes product, a gear goal piece; 0 for no chain.
	recipe, product int32
	// lacks are the chain's base materials neither the inventory nor the private
	// warehouse held when it was planned; carriedAt is what the bot carried of each
	// then, so what came since nets out (ChainLacks).
	lacks     []datapack.Ingredient
	carriedAt map[int32]int32
	// keep are the templates the chain keeps (ChainKeeps): every material of its
	// steps planned from nothing, intermediates included.
	keep map[int32]bool
	// nextPlan is when the chain is planned again (ChainTick); nextCheck when
	// startOrder checks a workshop in sight again.
	nextPlan, nextCheck time.Time
	// failed counts the orders whose roll failed (the customer's
	// MsgS1FailedToCreateS2ForS3Adena): materials and fee are lost.
	failed int
	// seen are the workshops in sight whose list a click read (0xd9), by owner, each
	// for MarketPolicy.ListingTTL.
	seen map[int32]seenWorkshop
	// due arms the chain's withdrawal at a town visit (Arrived, QueueChain); more marks
	// steps a withdrawal by steps left in the warehouse, due again once the workshop
	// visit ends (endOrders).
	due, more bool
}

// seenWorkshop is a workshop's list as a click on its owner showed it.
type seenWorkshop struct {
	fees  map[int32]int32
	maxMP int32
	read  time.Time
}

// Workshop is a workshop the chain plans with: its owner, its listed recipes and their
// fees, its crafter's Create Item level and max MP (0 unknown). A seen player workshop's
// Create Item is unknown: every recipe it lists is in its crafter's book, which the
// server fills only within the crafter's level, so it plans at ProjectCraftLevel and
// counts only for the steps it lists.
type Workshop struct {
	Owner        int32
	Fees         map[int32]int32
	Level, MaxMP int32
}

// Lists reports whether w lists recipe.
func (w *Workshop) Lists(recipe int32) bool {
	_, ok := w.Fees[recipe]
	return ok
}

// ordersOn reports whether the bot orders at workshops: MarketPolicy.MaxOrders is set and
// the travel map holds the recipes.
func (m *Market) ordersOn() bool {
	t := m.travel()
	return m.policy().MaxOrders > 0 && t != nil && t.Recipes() != nil
}

// ChainTick forgets the seen workshops read ListingTTL ago or longer and those whose
// owner, in sight, no longer runs one (the workshop visited excepted), then plans the
// chain every chainReplan (the present chainTick). Off: nothing.
func (m *Market) ChainTick(now time.Time) {
	if !m.on() {
		return
	}
	c := &m.chain
	ttl := m.policy().ListingTTL
	maps.DeleteFunc(c.seen, func(owner int32, w seenWorkshop) bool {
		if m.v.workshop && owner == m.v.obj {
			return false
		}
		o := m.d.World.Object(owner)
		return now.Sub(w.read) >= ttl || o != nil && o.StoreType != botclient.StoreTypeManufacture
	})
	if now.Before(c.nextPlan) {
		return
	}
	c.nextPlan = now.Add(chainReplan)
	m.planChain(now)
}

// planChain plans the chain: the open recipe project's when a known workshop lists every
// step of it and the stock covers it (section 7.4, "Completion", the project's
// ProjectWorkshopOrder); else for the first gear goal piece (the gear's Goal) no store
// offers within its cap (storeOffers), the first known workshop (knownWorkshops) listing
// a recipe that makes it and capable of its chain (chainNeed) over the bot's stock
// (chainStock). Without a known workshop the gear goal is not computed (#493).
func (m *Market) planChain(now time.Time) {
	c := &m.chain
	c.recipe, c.product, c.lacks, c.carriedAt, c.keep = 0, 0, nil, nil, nil
	if !m.ordersOn() {
		return
	}
	ws := m.knownWorkshops(now)
	if len(ws) == 0 {
		return
	}
	inv, stock := m.chainStock()
	if recipe, product := m.project(); recipe != 0 && m.d.Hooks.ProjectWorkshopOrder != nil && m.d.Hooks.ProjectWorkshopOrder(ws, inv, stock) {
		c.recipe, c.product = recipe, product
		if m.d.Hooks.ProjectKeepSet != nil {
			c.keep = m.d.Hooks.ProjectKeepSet()
		}
		return
	}
	goal, _ := m.d.Gear.Goal()
	recipes := m.travel().Recipes()
	for _, p := range goal {
		if m.storeOffers(p, now) {
			continue
		}
		for _, w := range ws {
			for _, id := range slices.Sorted(maps.Keys(w.Fees)) {
				if recipes[id].Product.ItemID != p {
					continue
				}
				need, ok := m.chainNeed(w, id, inv, stock)
				if !ok {
					continue
				}
				c.recipe, c.product, c.lacks = id, p, need.Lacks
				c.carriedAt = make(map[int32]int32, len(need.Lacks))
				for _, g := range need.Lacks {
					c.carriedAt[g.ItemID] = m.carried(g.ItemID)
				}
				c.keep = map[int32]bool{}
				if all, ok := craftplan.Shortfall(m.chainInput(w, nil, nil), craftConfig(), id, 1); ok {
					for _, st := range all.Steps {
						for _, g := range recipes[st.Recipe].Materials {
							c.keep[g.ItemID] = true
						}
					}
				}
				delete(c.keep, adenaID)
				return
			}
		}
	}
}

// knownWorkshops are the workshops the chain may plan with: the board's workshop
// listings, by claim, then the seen workshops no listing names, by owner.
func (m *Market) knownWorkshops(now time.Time) []Workshop {
	var out []Workshop
	for _, l := range m.readBoard(now).Listings() {
		if l.Kind() == botclient.StoreKindManufacture {
			out = append(out, m.boardWorkshop(l))
		}
	}
	for _, owner := range slices.Sorted(maps.Keys(m.chain.seen)) {
		if !slices.ContainsFunc(out, func(w Workshop) bool { return w.Owner == owner }) {
			s := m.chain.seen[owner]
			out = append(out, Workshop{Owner: owner, Fees: s.fees, Level: botclient.ProjectCraftLevel, MaxMP: s.maxMP})
		}
	}
	return out
}

// KnownWorkshops are the workshops the chain may plan with at now. Off: none.
func (m *Market) KnownWorkshops(now time.Time) []Workshop {
	if !m.on() {
		return nil
	}
	return m.knownWorkshops(now)
}

// boardWorkshop is board workshop listing l as a known workshop; the list a click read
// since (seen) replaces its rows and max MP.
func (m *Market) boardWorkshop(l botclient.MarketListing) Workshop {
	w := Workshop{Owner: l.Owner(), Level: l.CreateItem(), MaxMP: l.MaxMP(), Fees: make(map[int32]int32, len(l.Craft()))}
	for _, r := range l.Craft() {
		w.Fees[r.Recipe()] = r.Fee()
	}
	if s, ok := m.chain.seen[l.Owner()]; ok {
		w.Fees, w.MaxMP = s.fees, s.maxMP
	}
	return w
}

// BoardWorkshop is board workshop listing l as a known workshop. Off: the zero
// workshop.
func (m *Market) BoardWorkshop(l botclient.MarketListing) Workshop {
	if !m.on() {
		return Workshop{}
	}
	return m.boardWorkshop(l)
}

// workshopOf is the known workshop of owner, false for none.
func (m *Market) workshopOf(owner int32, now time.Time) (Workshop, bool) {
	for _, w := range m.knownWorkshops(now) {
		if w.Owner == owner {
			return w, true
		}
	}
	return Workshop{}, false
}

// readWorkshop caches workshop window e, read at now, as a seen workshop and plans the
// chain at the next decision.
func (m *Market) readWorkshop(e botclient.RecipeShopSellList, now time.Time) {
	c := &m.chain
	if !m.ordersOn() || e.CrafterID == 0 {
		return
	}
	fees := make(map[int32]int32, len(e.Offered))
	for _, o := range e.Offered {
		fees[o.RecipeID] = o.Cost
	}
	if c.seen == nil {
		c.seen = make(map[int32]seenWorkshop)
	}
	c.seen[e.CrafterID] = seenWorkshop{fees: fees, maxMP: e.MaxMP, read: now}
	c.nextPlan = now
}

// chainInput is the planner's input of a chain at workshop w from inventory inv and
// private warehouse stock: every recipe of the datapack, the dwarven ones within w's
// Create Item and max MP, in the own-stock mode. The steps it plans are what the chain
// needs; w is capable only when it lists them all (chainNeed).
func (m *Market) chainInput(w Workshop, inv, stock map[int32]int64) craftplan.Input {
	t := m.travel()
	if stock == nil {
		stock = map[int32]int64{}
	}
	return craftplan.Input{
		Inventory: inv, Stock: stock, Recipes: t.Recipes(), Prices: t.Prices(), Book: m.recipeBook(),
		DwarvenLevel: w.Level, MaxMP: w.MaxMP,
	}
}

// chainNeed is the chain of recipe at workshop w planned from inventory inv and private
// warehouse stock; false when w is not capable of it: the plan stopped short, recipe is
// above w's Create Item or max MP, or a step is a recipe w does not list.
func (m *Market) chainNeed(w Workshop, recipe int32, inv, stock map[int32]int64) (craftplan.Need, bool) {
	return m.workshopNeed(w, recipe, inv, stock, 0)
}

// workshopNeed is chainNeed with registers, when not 0, a step w need not list: the
// recipe a hand-over has its crafter register (7.4, "Hand-over"). A board workshop covers
// a recipe project's chain by its Create Item and max MP and by listing every step but
// the project's own recipe: the crafter registers only the handed scroll, so the
// customer could order no step it does not list (#831).
func (m *Market) workshopNeed(w Workshop, recipe int32, inv, stock map[int32]int64, registers int32) (craftplan.Need, bool) {
	r, ok := m.travel().Recipes()[recipe]
	if !ok || r.Level > w.Level || w.MaxMP > 0 && r.MPCost > w.MaxMP {
		return craftplan.Need{}, false
	}
	need, ok := craftplan.Shortfall(m.chainInput(w, inv, stock), craftConfig(), recipe, 1)
	if !ok || need.Exhausted || len(need.Steps) == 0 {
		return craftplan.Need{}, false
	}
	for _, st := range need.Steps {
		if st.Recipe != registers && !w.Lists(st.Recipe) {
			return craftplan.Need{}, false
		}
	}
	return need, true
}

// WorkshopNeed is the chain of recipe at workshop w planned from inventory inv and
// private warehouse stock, registers a step w need not list (workshopNeed): the trade's
// hand-over and the project's chain read it. Off: false.
func (m *Market) WorkshopNeed(w Workshop, recipe int32, inv, stock map[int32]int64, registers int32) (craftplan.Need, bool) {
	if !m.on() || m.travel() == nil {
		return craftplan.Need{}, false
	}
	return m.workshopNeed(w, recipe, inv, stock, registers)
}

// chainStock is the bot's stock for a chain: what it carries but adena, unequipped,
// unaugmented and not a quest item, by template, and its private warehouse as it knows
// it (nil while unknown).
func (m *Market) chainStock() (inv, stock map[int32]int64) {
	inv = make(map[int32]int64)
	for _, it := range m.d.World.Inventory.Items {
		if it.TemplateID == adenaID || it.Equipped || it.Augmentation != 0 || it.SubCategory == subCategoryQuest {
			continue
		}
		inv[it.TemplateID] += int64(it.Count)
	}
	if st := m.d.Warehouse.Private(); st.Known {
		stock = make(map[int32]int64)
		for _, it := range st.Contents {
			stock[it.TemplateID] += int64(it.Count)
		}
	}
	return inv, stock
}

// ChainStock is the bot's stock for a chain: its inventory and its private warehouse as
// it knows it (nil while unknown). Off: none.
func (m *Market) ChainStock() (inv, stock map[int32]int64) {
	if !m.on() {
		return nil, nil
	}
	return m.chainStock()
}

// storeOffers reports whether a store offers item within its cap: a live listing read
// (they hold only rows within marketCap), or a sell store listing of the board at or
// under marketCap.
func (m *Market) storeOffers(item int32, now time.Time) bool {
	for _, l := range m.book.byOwner {
		if slices.ContainsFunc(l.rows, func(r listingRow) bool { return r.item == item }) {
			return true
		}
	}
	for _, l := range m.readBoard(now).Listings() {
		if l.Kind() != botclient.StoreKindSell {
			continue
		}
		for _, r := range l.Sell() {
			if limit, ok := m.marketCap(item, 0); r.Item() == item && r.Count() > 0 && ok && int64(r.Price()) <= limit {
				return true
			}
		}
	}
	return false
}

// ChainKeeps reports whether the chain keeps item template id (the keep hook of
// docs/crafter-market.md 7.3): a material of its steps, so the looted ones stop going to
// merchants. Off: false.
func (m *Market) ChainKeeps(id int32) bool {
	if m == nil {
		return false
	}
	c := &m.chain
	return c.recipe != 0 && c.keep[id]
}

// ChainRecipe is the recipe the chain orders and the product it makes, 0 and 0 for no
// chain. Off: none.
func (m *Market) ChainRecipe() (recipe, product int32) {
	if m == nil {
		return 0, 0
	}
	return m.chain.recipe, m.chain.product
}

// chainLacks are the chain's base materials still lacking: each lack of the plan less
// what the bot carries of it over what it carried then; those a spawned merchant sells
// when sold, the others when not. Adena is never a material.
func (m *Market) chainLacks(sold bool) []needs.Row {
	c := &m.chain
	if c.recipe == 0 {
		return nil
	}
	var out []needs.Row
	for _, g := range c.lacks {
		if g.ItemID == adenaID || m.travel().SpawnedSold()[g.ItemID] != sold {
			continue
		}
		if n := g.Count - max(m.carried(g.ItemID)-c.carriedAt[g.ItemID], 0); n > 0 {
			out = append(out, needs.Row{Item: g.ItemID, Count: n})
		}
	}
	return out
}

// ChainLacks are the chain's base materials still lacking, those a spawned merchant
// sells when sold, the others when not. Off: none.
func (m *Market) ChainLacks(sold bool) []needs.Row {
	if !m.on() || m.travel() == nil {
		return nil
	}
	return m.chainLacks(sold)
}

// Arrived arms the chain's withdrawal at a town visit and starts the visit's customer sales
// afresh: a supply trip's arrival in town (the kernel's derived TownArrived, the present
// townArrival). Off: nothing.
func (m *Market) Arrived() {
	if m != nil {
		m.chain.due, m.items = true, itemVisit{}
	}
}
