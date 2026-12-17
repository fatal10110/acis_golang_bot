package botclient

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Workshop order pacing (docs/crafter-market.md sections 7.3 and 8).
const (
	// orderJitterMin and orderJitterMax bound what is added to craftGap
	// from one order (RequestRecipeShopMakeItem) to the next. The server
	// drops an order within ManufactureDelay (300 ms by default, shared
	// with self crafts) of the previous one in silence
	// (network/privatestore_dispatch.go); gateCraft keeps craftGap on top.
	orderJitterMin = 200 * time.Millisecond
	orderJitterMax = 400 * time.Millisecond
	// orderSettle is the least time from an order's answer (0xda) to the
	// next order. After a roll (made or failed) the next step is also
	// chosen only once the craft's inventory update is in: the server
	// sends it with its 333 ms inventory tick, which may come after the
	// 0xda; none within marketReplyTimeout ends the visit.
	orderSettle = 400 * time.Millisecond
	// makeInfoGap spaces RequestRecipeShopMakeInfo (0xb5) while the bot
	// waits beside a workshop for its crafter's MP. 0xb5 has no reuse gate
	// on the server; only the connection rate (80 frames/s average)
	// applies (network/floodprotector.go), far above one per 10 s.
	makeInfoGap = 10 * time.Second
	// chainReplan is how often the chain is planned again without a cause
	// (a workshop's list read, an order's outcome).
	chainReplan = 30 * time.Second
	// orderCheckGap is how often a workshop in sight is checked for a step
	// the bot can order (startOrder).
	orderCheckGap = 5 * time.Second
)

// orderOutcome is what the messages of an order in flight told before its
// 0xda (network/recipe.go sendCraftNotices, craft.MakeFor).
type orderOutcome uint8

const (
	// orderSilent: no outcome message came; the server refused the order
	// with an ActionFailed (a busy side) or none at all (a dead side, a
	// recipe above the crafter's Create Item).
	orderSilent orderOutcome = iota
	orderMade
	orderFailed
	orderMissing
	orderNoAdena
	orderNoMP
)

// label is the outcome's label of the market counters
// (botmetrics.Bot.MarketOrder).
func (o orderOutcome) label() string {
	switch o {
	case orderMade:
		return botmetrics.OrderMade
	case orderFailed:
		return botmetrics.OrderFailed
	case orderMissing:
		return botmetrics.OrderMissing
	case orderNoAdena:
		return botmetrics.OrderNoAdena
	case orderNoMP:
		return botmetrics.OrderNoMP
	}
	return botmetrics.OrderSilent
}

// craftChain is the customer's workshop chain (docs/crafter-market.md
// section 7.3, D52): the gear goal piece a known workshop crafts and no
// store offers within its cap, planned with craftplan over what the bot
// carries and stores. It is owned by the brain goroutine.
type craftChain struct {
	// recipe makes product, a gear goal piece; 0 for no chain.
	recipe, product int32
	// lacks are the chain's base materials neither the inventory nor the
	// private warehouse held when it was planned; carriedAt is what the
	// bot carried of each then, so what came since nets out (chainLacks).
	lacks     []datapack.Ingredient
	carriedAt map[int32]int32
	// keep are the templates the chain keeps (chainKeeps): every material
	// of its steps planned from nothing, intermediates included.
	keep map[int32]bool
	// nextPlan is when the chain is planned again (chainTick); nextCheck
	// when startOrder checks a workshop in sight again.
	nextPlan, nextCheck time.Time
	// failed counts the orders whose roll failed (the customer's
	// msgS1FailedToCreateS2ForS3Adena): materials and fee are lost.
	failed int
	// seen are the workshops in sight whose list a click read (0xd9), by
	// owner, each for MarketPolicy.ListingTTL.
	seen map[int32]seenWorkshop
	// due arms the chain's withdrawal at a town visit (townArrival,
	// queueChain); more marks steps a withdrawal by steps left in the
	// warehouse, due again once the workshop visit ends (endOrders).
	due, more bool
}

// seenWorkshop is a workshop's list as a click on its owner showed it.
type seenWorkshop struct {
	fees  map[int32]int32
	maxMP int32
	read  time.Time
}

// knownWorkshop is a workshop the chain plans with: its owner, its listed
// recipes and their fees, its crafter's Create Item level and max MP (0
// unknown). A seen player workshop's Create Item is unknown: every recipe
// it lists is in its crafter's book, which the server fills only within
// the crafter's level, so it plans at projectCraftLevel and counts only
// for the steps it lists.
type knownWorkshop struct {
	owner        int32
	fees         map[int32]int32
	level, maxMP int32
}

// lists reports whether w lists recipe.
func (w *knownWorkshop) lists(recipe int32) bool {
	_, ok := w.fees[recipe]
	return ok
}

// worksForBot reports whether player o runs a workshop the bot may click:
// store type manufacture (open, not being set up), alive, and neither
// flagged nor attackable without force, whom the server attacks on the
// second click instead of opening its window (network/player_follow.go
// actOnPlayer).
func worksForBot(o *Object) bool {
	return o != nil && o.Kind == KindPlayer && o.StoreType == storeTypeManufacture && !o.Dead && !Flagged(o) && !o.Attackable
}

// ordersOn reports whether the bot orders at workshops: MarketPolicy.MaxOrders
// is set and the travel map holds the recipes.
func (b *Brain) ordersOn() bool {
	return b.persona.Market.MaxOrders > 0 && b.cfg.Travel != nil && b.cfg.Travel.recipes != nil
}

// chainTick forgets the seen workshops read ListingTTL ago or longer and
// those whose owner, in sight, no longer runs one (the workshop visited
// excepted), then plans the chain every chainReplan.
func (b *Brain) chainTick(now time.Time) {
	c, m := &b.chain, &b.market
	ttl := b.persona.Market.ListingTTL
	maps.DeleteFunc(c.seen, func(owner int32, w seenWorkshop) bool {
		if m.workshop && owner == m.v.obj {
			return false
		}
		o := b.world.Object(owner)
		return now.Sub(w.read) >= ttl || o != nil && o.StoreType != storeTypeManufacture
	})
	if now.Before(c.nextPlan) {
		return
	}
	c.nextPlan = now.Add(chainReplan)
	b.planChain(now)
}

// planChain plans the chain: the open recipe project's when a known
// workshop lists every step of it and the stock covers it (section 7.4,
// "Completion", projectWorkshopOrder); else for the first gear goal piece
// (gearGoal) no store offers within its cap (storeOffers), the first known
// workshop (knownWorkshops) listing a recipe that makes it and capable of
// its chain (chainNeed) over the bot's stock (chainStock). Without a known
// workshop the gear goal is not computed (#493).
func (b *Brain) planChain(now time.Time) {
	c := &b.chain
	c.recipe, c.product, c.lacks, c.carriedAt, c.keep = 0, 0, nil, nil, nil
	if !b.ordersOn() {
		return
	}
	ws := b.knownWorkshops(now)
	if len(ws) == 0 {
		return
	}
	inv, stock := b.chainStock()
	if b.projectsOn() && b.cfg.projects.open.Recipe != 0 && b.projectWorkshopOrder(ws, inv, stock) {
		c.recipe, c.product = b.cfg.projects.open.Recipe, b.cfg.projects.open.Product
		c.keep = b.projectKeepSet()
		return
	}
	goal, _ := b.gearGoal()
	recipes := b.cfg.Travel.recipes
	for _, p := range goal {
		if b.storeOffers(p, now) {
			continue
		}
		for _, w := range ws {
			for _, id := range slices.Sorted(maps.Keys(w.fees)) {
				if recipes[id].Product.ItemID != p {
					continue
				}
				need, ok := b.chainNeed(w, id, inv, stock)
				if !ok {
					continue
				}
				c.recipe, c.product, c.lacks = id, p, need.Lacks
				c.carriedAt = make(map[int32]int32, len(need.Lacks))
				for _, g := range need.Lacks {
					c.carriedAt[g.ItemID] = b.carried(g.ItemID)
				}
				c.keep = map[int32]bool{}
				if all, ok := craftplan.Shortfall(b.chainInput(w, nil, nil), craftplan.DefaultConfig(), id, 1); ok {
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

// knownWorkshops are the workshops the chain may plan with: the board's
// workshop listings, by claim, then the seen workshops no listing names,
// by owner.
func (b *Brain) knownWorkshops(now time.Time) []knownWorkshop {
	var out []knownWorkshop
	for _, l := range b.readBoard(now).listings {
		if l.kind == storeManufacture {
			out = append(out, b.boardWorkshop(l))
		}
	}
	for _, owner := range slices.Sorted(maps.Keys(b.chain.seen)) {
		if !slices.ContainsFunc(out, func(w knownWorkshop) bool { return w.owner == owner }) {
			s := b.chain.seen[owner]
			out = append(out, knownWorkshop{owner: owner, fees: s.fees, level: projectCraftLevel, maxMP: s.maxMP})
		}
	}
	return out
}

// boardWorkshop is board workshop listing l as a known workshop; the list
// a click read since (seen) replaces its rows and max MP.
func (b *Brain) boardWorkshop(l MarketListing) knownWorkshop {
	w := knownWorkshop{owner: l.owner, level: l.createItem, maxMP: l.maxMP, fees: make(map[int32]int32, len(l.craft))}
	for _, r := range l.craft {
		w.fees[r.recipe] = r.fee
	}
	if s, ok := b.chain.seen[l.owner]; ok {
		w.fees, w.maxMP = s.fees, s.maxMP
	}
	return w
}

// workshopOf is the known workshop of owner, false for none.
func (b *Brain) workshopOf(owner int32, now time.Time) (knownWorkshop, bool) {
	for _, w := range b.knownWorkshops(now) {
		if w.owner == owner {
			return w, true
		}
	}
	return knownWorkshop{}, false
}

// readWorkshop caches workshop window e, read at now, as a seen workshop
// and plans the chain at the next decision.
func (b *Brain) readWorkshop(e RecipeShopSellList, now time.Time) {
	c := &b.chain
	if !b.ordersOn() || e.CrafterID == 0 {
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

// chainInput is the planner's input of a chain at workshop w from
// inventory inv and private warehouse stock: every recipe of the datapack,
// the dwarven ones within w's Create Item and max MP, in the own-stock
// mode. The steps it plans are what the chain needs; w is capable only
// when it lists them all (chainNeed).
func (b *Brain) chainInput(w knownWorkshop, inv, stock map[int32]int64) craftplan.Input {
	m := b.cfg.Travel
	if stock == nil {
		stock = map[int32]int64{}
	}
	return craftplan.Input{
		Inventory: inv, Stock: stock, Recipes: m.recipes, Prices: m.prices, Book: b.recipeBook(),
		DwarvenLevel: w.level, MaxMP: w.maxMP,
	}
}

// chainNeed is the chain of recipe at workshop w planned from inventory
// inv and private warehouse stock; false when w is not capable of it: the
// plan stopped short, recipe is above w's Create Item or max MP, or a step
// is a recipe w does not list.
func (b *Brain) chainNeed(w knownWorkshop, recipe int32, inv, stock map[int32]int64) (craftplan.Need, bool) {
	return b.workshopNeed(w, recipe, inv, stock, 0)
}

// workshopNeed is chainNeed with registers, when not 0, a step w need not
// list: the recipe a hand-over has its crafter register (7.4, "Hand-over").
// A board workshop covers a recipe project's chain by its Create Item and
// max MP and by listing every step but the project's own recipe: the crafter
// registers only the handed scroll, so the customer could order no step it
// does not list (#831; projectWorkshop, handoverTarget).
func (b *Brain) workshopNeed(w knownWorkshop, recipe int32, inv, stock map[int32]int64, registers int32) (craftplan.Need, bool) {
	r, ok := b.cfg.Travel.recipes[recipe]
	if !ok || r.Level > w.level || w.maxMP > 0 && r.MPCost > w.maxMP {
		return craftplan.Need{}, false
	}
	need, ok := craftplan.Shortfall(b.chainInput(w, inv, stock), craftplan.DefaultConfig(), recipe, 1)
	if !ok || need.Exhausted || len(need.Steps) == 0 {
		return craftplan.Need{}, false
	}
	for _, st := range need.Steps {
		if st.Recipe != registers && !w.lists(st.Recipe) {
			return craftplan.Need{}, false
		}
	}
	return need, true
}

// chainStock is the bot's stock for a chain: what it carries but adena,
// unequipped, unaugmented and not a quest item, by template, and its
// private warehouse as it knows it (nil while unknown).
func (b *Brain) chainStock() (inv, stock map[int32]int64) {
	inv = make(map[int32]int64)
	for _, it := range b.world.Inventory.Items {
		if it.TemplateID == adenaID || it.Equipped || it.Augmentation != 0 || it.SubCategory == subCategoryQuest {
			continue
		}
		inv[it.TemplateID] += int64(it.Count)
	}
	if st := &b.wh.private; st.Known {
		stock = make(map[int32]int64)
		for _, it := range st.Contents {
			stock[it.TemplateID] += int64(it.Count)
		}
	}
	return inv, stock
}

// storeOffers reports whether a store offers item within its cap: a live
// listing read (they hold only rows within marketCap), or a sell store
// listing of the board at or under marketCap.
func (b *Brain) storeOffers(item int32, now time.Time) bool {
	for _, l := range b.listings.listings {
		if slices.ContainsFunc(l.rows, func(r listingRow) bool { return r.item == item }) {
			return true
		}
	}
	for _, l := range b.readBoard(now).listings {
		if l.kind != storeSell {
			continue
		}
		for _, r := range l.sell {
			if limit, ok := b.marketCap(item, 0); r.item == item && r.count > 0 && ok && int64(r.price) <= limit {
				return true
			}
		}
	}
	return false
}

// chainKeeps reports whether the chain keeps item template id (the keep
// hook of docs/crafter-market.md 7.3): a material of its steps, so the
// looted ones stop going to merchants.
func (b *Brain) chainKeeps(id int32) bool {
	c := &b.chain
	return c.recipe != 0 && c.keep[id]
}

// chainLacks are the chain's base materials still lacking: each lack of
// the plan less what the bot carries of it over what it carried then;
// those a spawned merchant sells when sold, the others when not. Adena is
// never a material.
func (b *Brain) chainLacks(sold bool) []buyRow {
	c := &b.chain
	if c.recipe == 0 {
		return nil
	}
	var out []buyRow
	for _, g := range c.lacks {
		if g.ItemID == adenaID || b.cfg.Travel.spawnedSold[g.ItemID] != sold {
			continue
		}
		if n := g.Count - max(b.carried(g.ItemID)-c.carriedAt[g.ItemID], 0); n > 0 {
			out = append(out, buyRow{Item: g.ItemID, Count: n})
		}
	}
	return out
}

// startOrder starts a workshop visit at the nearest workshop in sight
// whose owner is not cooling down and that lists the chain's recipe, when
// the bot carries a step's materials and its fee (orderStep) and no shop
// visit runs, nor while the chain's withdrawal is to come (chainPending,
// #818): the visit then orders the withdrawn steps too. A workshop the
// market board lists out of sight in the town the bot stands in
// (townListings) counts too, at the listing's place, and is walked to (walkListed, docs/crafter-market.md 7.3); one only seen in
// sight (chain.seen) has no place to walk to. It reports whether it
// started one. The visit is ruleMarket's: legs and clicks pass the frame
// pacer, at most visitClicks clicks; the click opens the window (0xd9) and
// orderAction orders from it. It looks once per orderCheckGap.
func (b *Brain) startOrder(now time.Time) bool {
	c, m := &b.chain, &b.market
	if c.recipe == 0 || b.shop.v.active() || now.Before(c.nextCheck) || b.chainPending(now) {
		return false
	}
	c.nextCheck = now.Add(orderCheckGap)
	from := b.world.Self.Position(now)
	var best knownWorkshop
	var bestAt Point
	var bestDist int64
	for _, w := range b.knownWorkshops(now) {
		o := b.world.Object(w.owner)
		if !worksForBot(o) || m.cooled.held(w.owner, now) || !w.lists(c.recipe) {
			continue
		}
		if d := dist2(from, o.Position(now)); best.owner == 0 || d < bestDist {
			best, bestDist = w, d
		}
	}
	for _, l := range b.townListings(now, storeManufacture) {
		if m.cooled.held(l.owner, now) {
			continue
		}
		if w, d := b.boardWorkshop(l), dist2(from, l.at); w.lists(c.recipe) && (best.owner == 0 || d < bestDist) {
			best, bestAt, bestDist = w, l.at, d
		}
	}
	if best.owner == 0 {
		return false
	}
	if _, ok := b.orderStep(best); !ok {
		return false
	}
	m.v, m.workshop = npcVisit{obj: best.owner, at: bestAt}, true
	return true
}

// startWorkshopPeek starts a peek at the nearest workshop in sight that
// neither the board nor a click this ListingTTL lists and whose owner is
// not cooling down, only to read its window (readWorkshop), when the bot
// orders at workshops, carries adena past the reserve, no shop visit runs,
// MarketPolicy.PeekGap has passed since the last peek (a peek at a sell
// or buy store included) and a gear goal piece no store offers within its
// cap is a recipe's product (wantsCraft). It reports whether it started
// one and restarts the peek gap. The gear goal is computed last, only with
// a workshop to peek at (#493).
func (b *Brain) startWorkshopPeek(now time.Time) bool {
	p, k, m := &b.persona.Market, &b.listings, &b.market
	if !b.ordersOn() || p.PeekGap <= 0 || p.ListingTTL <= 0 || b.shop.v.active() || now.Before(k.nextPeek) {
		return false
	}
	if int64(b.carried(adenaID)) <= b.reserve() {
		return false
	}
	known := b.knownWorkshops(now)
	from := b.world.Self.Position(now)
	var best int32
	var bestDist int64
	for id, o := range b.world.Objects {
		if !worksForBot(o) || m.cooled.held(id, now) || slices.ContainsFunc(known, func(w knownWorkshop) bool { return w.owner == id }) {
			continue
		}
		if d := dist2(from, o.Position(now)); best == 0 || d < bestDist || d == bestDist && id < best {
			best, bestDist = id, d
		}
	}
	if best == 0 || !b.wantsCraft(now) {
		return false
	}
	m.v, m.workshop = npcVisit{obj: best}, true
	k.nextPeek = now.Add(p.PeekGap)
	return true
}

// wantsCraft reports whether a gear goal piece no store offers within its
// cap is the product of a recipe of the datapack.
func (b *Brain) wantsCraft(now time.Time) bool {
	goal, _ := b.gearGoal()
	for _, p := range goal {
		if b.storeOffers(p, now) {
			continue
		}
		for _, r := range b.cfg.Travel.recipes {
			if r.Product.ItemID == p {
				return true
			}
		}
	}
	return false
}

// orderStep is the next craft to order at workshop w: the first step,
// bottom-up, of the chain planned from what the bot carries (chainNeed)
// whose materials it carries in full and whose fee its adena past the
// reserve pays; false for none, or for a workshop not capable of the
// chain.
func (b *Brain) orderStep(w knownWorkshop) (datapack.Recipe, bool) {
	c := &b.chain
	if c.recipe == 0 {
		return datapack.Recipe{}, false
	}
	inv, _ := b.chainStock()
	need, ok := b.chainNeed(w, c.recipe, inv, nil)
	if !ok {
		return datapack.Recipe{}, false
	}
	left := int64(b.carried(adenaID)) - b.reserve()
	for _, st := range need.Steps {
		r := b.cfg.Travel.recipes[st.Recipe]
		if int64(w.fees[r.ID]) > left || !b.carriesAll(r.Materials) {
			continue
		}
		return r, true
	}
	return datapack.Recipe{}, false
}

// carriesAll reports whether the bot carries every one of materials.
func (b *Brain) carriesAll(materials []datapack.Ingredient) bool {
	for _, g := range materials {
		if b.carried(g.ItemID) < g.Count {
			return false
		}
	}
	return true
}

// orderAction is a workshop visit's next packet once its window is open
// (docs/crafter-market.md 7.3): one RequestRecipeShopMakeItem per craft,
// bottom-up (orderStep), the next only after the last one's answer
// (marketOrdering) and orderSettle, and craftGap plus orderJitterMin to
// orderJitterMax after the last order (orderSent); at most
// MarketPolicy.MaxOrders per visit. Under the step's MP cost the bot waits
// beside the workshop up to MarketPolicy.MPWait for its crafter's MP,
// asking once per makeInfoGap (RequestRecipeShopMakeInfo, answered by
// 0xda with the MP), then leaves. The visit ends with nothing to order,
// and its owner is left alone for Cooldown.
func (b *Brain) orderAction(now time.Time) (Action, bool) {
	m, p := &b.market, &b.persona.Market
	if m.orders >= p.MaxOrders {
		b.endOrders(now)
		return Action{}, false
	}
	if !m.invUntil.IsZero() {
		if !now.Before(m.invUntil) {
			b.giveUp(errandMarket, stepRequest, reasonUnanswered, now)
			b.endOrders(now)
			return Action{}, false
		}
		return Action{}, true
	}
	if !m.picked {
		w, ok := b.workshopOf(m.v.obj, now)
		if ok {
			m.next, ok = b.orderStep(w)
		} else {
			b.giveUp(errandMarket, stepList, reasonLost, now)
		}
		if !ok {
			b.endOrders(now)
			return Action{}, false
		}
		m.picked = true
	}
	if now.Before(m.nextOrder) {
		return Action{}, true
	}
	if m.mp < m.next.MPCost {
		if m.mpUntil.IsZero() {
			m.mpUntil = now.Add(p.MPWait)
		}
		if !now.Before(m.mpUntil) {
			b.giveUp(errandMarket, stepList, reasonTimeout, now)
			b.endOrders(now)
			return Action{}, false
		}
		if !now.Before(m.nextInfo) {
			return Action{kind: ActMakeInfo, payload: botwire.EncodeRequestRecipeShopMakeInfo(m.v.obj, m.next.ID), object: m.v.obj}, true
		}
		return Action{}, true
	}
	m.mpUntil = time.Time{}
	return Action{kind: ActOrder, payload: botwire.EncodeRequestRecipeShopMakeItem(m.v.obj, m.next.ID), object: m.v.obj}, true
}

// endOrders ends the workshop visit, its owner left alone for Cooldown,
// and plans the chain at the next decision. A recipe project's visit with
// steps still in the warehouse (projectSession.more) leaves its owner free
// and makes the next withdrawal due (queueProject); a customer chain's
// (craftChain.more) makes its next withdrawal due (queueChain).
func (b *Brain) endOrders(now time.Time) {
	cool := b.persona.Market.Cooldown
	if s := &b.proj; s.more && b.cfg.projects != nil && b.chain.recipe != 0 && b.chain.recipe == b.cfg.projects.open.Recipe {
		cool, s.due = 0, true
	} else if c := &b.chain; c.more && c.recipe != 0 {
		c.more, c.due = false, true
	}
	b.market.end(now, cool)
	b.chain.nextPlan = now
}

// orderSent spaces the orders of a workshop visit: the next goes craftGap
// plus orderJitterMin to orderJitterMax after a.
func (b *Brain) orderSent(a Action, now time.Time) {
	if m := &b.market; a.kind == ActOrder && m.workshop && a.object == m.v.obj {
		m.nextOrder = now.Add(CraftGap + b.between(orderJitterMin, orderJitterMax))
	}
}

// orderEvent moves a workshop visit on with the server's answer ev: the
// window after the click (also read into the seen workshops, any click's),
// the outcome messages of the order in flight and its 0xda, which carries
// the crafter's MP and ends the order. A silent refusal, a payment
// refused or a fight ends the visit; MissingS2S1 and a failed roll, which
// is counted, plan the chain again; the inventory moving picks the next
// step afresh, and after a roll the next step waits for it.
func (b *Brain) orderEvent(ev Event, now time.Time) {
	m := &b.market
	if e, ok := ev.(RecipeShopSellList); ok {
		b.readWorkshop(e, now)
	}
	if !m.active() || !m.workshop {
		return
	}
	switch e := ev.(type) {
	case RecipeShopSellList:
		if m.step == marketAsked && e.CrafterID == m.v.obj {
			m.listed, m.mp, m.step, m.waitUntil, m.picked = true, e.MP, marketIdle, time.Time{}, false
		}
	case RecipeShopItemInfo:
		if e.CrafterID != m.v.obj {
			return
		}
		m.mp = e.MP
		if m.step != marketOrdering {
			return
		}
		m.step, m.waitUntil, m.picked = marketIdle, time.Time{}, false
		if settle := now.Add(orderSettle); m.nextOrder.Before(settle) {
			m.nextOrder = settle
		}
		if (m.outcome == orderMade || m.outcome == orderFailed) && !m.invSeen {
			// The craft's inventory update is still to come: pick the
			// next step on a fresh inventory.
			m.invUntil = now.Add(marketReplyTimeout)
		}
		if pb := b.cfg.projects; m.outcome == orderMade && pb != nil && pb.open.Recipe != 0 && m.next.ID == pb.open.Recipe {
			// The project's product came: it is complete (section 7.4).
			b.endProject("completed", false)
			b.chain.nextPlan = now
		}
		b.metrics.MarketOrder(m.outcome.label())
		switch m.outcome {
		case orderSilent, orderNoAdena:
			why := reasonUnanswered
			if m.outcome == orderNoAdena {
				why = reasonUnaffordable
			}
			b.giveUp(errandMarket, stepRequest, why, now)
			b.endOrders(now)
		case orderFailed:
			b.chain.failed++
			b.chain.nextPlan = now
		case orderMissing:
			// The server holds less than the bot's view: plan again, but
			// a second refusal of the same step ends the visit.
			if m.missing == m.next.ID {
				b.giveUp(errandMarket, stepRequest, reasonRefused, now)
				b.endOrders(now)
				return
			}
			m.missing = m.next.ID
			b.chain.nextPlan = now
		}
	case SystemMessage:
		if m.step != marketOrdering {
			return
		}
		switch e.ID {
		case MsgS1CreatedS2ForS3Adena, MsgS1CreatedS2S3SForS4Adena:
			m.outcome = orderMade
		case MsgS1FailedToCreateS2ForS3Adena:
			m.outcome = orderFailed
		case msgMissingS2S1ToCreate:
			m.outcome = orderMissing
		case msgNotEnoughAdena:
			m.outcome = orderNoAdena
		case msgNotEnoughMP:
			m.outcome = orderNoMP
		case msgCantOperateStoreDuringCombat:
			// No 0xda follows it.
			b.giveUp(errandMarket, stepRequest, reasonRefused, now)
			b.endOrders(now)
		}
	case InventoryUpdate, ItemList:
		m.picked, m.invSeen, m.invUntil = false, true, time.Time{}
	}
}
