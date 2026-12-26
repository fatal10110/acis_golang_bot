package botclient

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	// workshopStepTimeout bounds how long the town spell's look or stock
	// request waits for its turn in the private request queue before the
	// spell goes on without it.
	workshopStepTimeout = 5 * time.Minute
	// workshopCrafts is how many of the best targets one town spell stocks
	// the materials of.
	workshopCrafts = 3
)

// WorkshopPolicy is the workshop crafter outside a clan
// (docs/crafter-market.md section 1): its rotation between hunting spells
// at a spot and town spells, which stock its crafts from its private
// warehouse. Every value is a configurable default (D6).
type WorkshopPolicy struct {
	// HuntMin and HuntMax bound the hunting spell, TownMin and TownMax the
	// town spell; TownMax 0 plays no workshop.
	HuntMin, HuntMax time.Duration
	TownMin, TownMax time.Duration
	// Reach is how far from where its town spell began the private
	// warehouse keeper of the spell's look and stock may stand.
	Reach int32
	// Title is the workshop's title; empty, or longer than storeTitleMax
	// UTF-16 units, sends none.
	Title string
	// FeePercent and FeeMin price a workshop recipe: FeePercent percent of
	// its product's reference price, at least FeeMin adena; a product with
	// no reference price lists at FeeMin (D57).
	FeePercent int
	FeeMin     int32
	// MPIdle ends a workshop session that took no order for MPIdle with MP
	// under the cheapest listed recipe's cost; 0 never.
	MPIdle time.Duration
	// BuyMarkupMin and BuyMarkupMax bound the buy store's price of a
	// material in percent of its reference price, drawn per session: above
	// the merchant's buy-back of 50 %, under what the crafter values it at
	// (D57). BuyMarkupMax 0 opens no buy store.
	BuyMarkupMin, BuyMarkupMax int
	// ProductMarkupMin and ProductMarkupMax bound the sell store's price of
	// a product in percent of its reference price, drawn per session; a
	// product a merchant sells lists under the merchant's price
	// (docs/crafter-market.md section 4). ProductMarkupMax 0 opens no sell
	// store.
	ProductMarkupMin, ProductMarkupMax int
	// Budget is the adena the workshop's sell stores of products may bring
	// in per session (-workshop-budget, D57 Q4), apart from the merchant's
	// StorePolicy.Budget: a store lists no more products than what is left
	// of it.
	Budget int64
	// ProductAge is how long a D-grade gear product the workshop crafted
	// may stay unsold before its craft step crystallizes it for Crystal D
	// (#948, stampProducts), counted from the first town spell step that
	// saw it carried; a product a customer asks for on the board stays.
	// 0 crystallizes none.
	ProductAge time.Duration
}

// WorkshopPersona is the workshop crafter (D52, docs/crafter-market.md
// section 1): a Dwarven Fighter in the Crafter role on the crafter line
// (Create Item, Artisan and Warsmith), which declines every clan
// invitation (JoinClan nil), keeps its valuables off (products are priced
// and sold by the market plan, not by D31-D34 rounds) and rotates between
// hunting spells of 30-60 minutes and town spells of 20-40 (D57 Q2) with no
// gatekeeper hop. Its workshop sessions last 10-20 minutes and charge a fee
// of 2 % of the product's reference price, at least 100 adena, its buy
// store pays 60-80 % of a material's reference price, and its sell store
// asks 90-120 % of a product's for up to 5000000 adena a session (D57).
// A D-grade gear product unsold for 2 hours is crystallized (#948): two
// rotations at the shortest, about one at the longest, so it meets one or
// two town spells' sell sessions first. A
// Crafter-role bot takes no part in a bot party (D26, D52). Its town
// spell's craft step runs
// the clan crafter's make loop with that crafter's breaker and planner values;
// CheckEvery 0 keeps the clan cycle off.
func WorkshopPersona() Persona {
	p := DefaultPersona()
	p.Role = RoleCrafter
	crafterLine(&p)
	p.LearnCrystallize = true
	p.Crafter = defaultCrafterPolicy()
	p.Crafter.CheckEvery, p.Crafter.CheckJitter, p.Crafter.ReturnEvery = 0, 0, 0
	p.JoinClan = nil
	p.Valuables = ValuablePolicy{}
	p.Workshop = WorkshopPolicy{
		HuntMin: 30 * time.Minute, HuntMax: 60 * time.Minute,
		TownMin: 20 * time.Minute, TownMax: 40 * time.Minute,
		Reach: 8000,
		Title: "Workshop", FeePercent: 2, FeeMin: 100, MPIdle: 5 * time.Minute,
		BuyMarkupMin: 60, BuyMarkupMax: 80,
		ProductMarkupMin: 90, ProductMarkupMax: 120, Budget: 5000000,
		ProductAge: 2 * time.Hour,
	}
	p.Store.SessionMin, p.Store.SessionMax = 10*time.Minute, 20*time.Minute
	return p
}

// workshopStep is where a town spell stands.
type workshopStep uint8

const (
	// wsLook: the session's first look at the private warehouse.
	wsLook workshopStep = iota
	// wsStock: the stock request (workshopStock).
	wsStock
	// wsCraft: the craft step (workshopCraft).
	wsCraft
	// wsSessions: the store sessions, one kind at a time until the spell
	// ends, picked by the sessionSelector (pickSession).
	wsSessions
)

// workshopCycle is the workshop's rotation and town spell (rule
// "workshop"). The town spell starts when the bot is in town with its
// hunting spell over (the supply trip home, causeWorkshop, or a death) and
// claims no spot (ruleSpot); its end starts the hunting spell, whose walk
// back to a spot is the trip's return leg. It is owned by the brain
// goroutine; every time is the injected clock's.
type workshopCycle struct {
	// town is set during the town spell; until is when the spell under way
	// ends, zero before the first decision.
	town  bool
	until time.Time
	// step is the town spell's step, anchor where the bot stood when it
	// began (the private requests' Anchor), deadline when a request
	// still queued is given up, queued set once the stock request went in
	// the queue.
	step     workshopStep
	anchor   Point
	deadline time.Time
	queued   bool
	// backBy is when the walk back to the anchor before the sessions is
	// given up (workshopWalkBack), zero while none runs.
	backBy time.Time
	// keep is the keep hook's sets, computed for planKey.
	keep    workshopKeep
	planKey workshopKey
	planned bool
	// hunt is the hunt's shortfall, cached (huntShortfall).
	hunt huntLacks
	// targets are the published hunt targets, cached (huntTargets).
	targets huntTargets
	// scrolls maps each recipe scroll template to the recipes it teaches,
	// built on first use.
	scrolls map[int32][]int32
	// refused are the scrolls whose learning the server refused this
	// session: stock to sell (D57 Q5), not learned again.
	refused map[int32]bool
	// craftHold is until when the craft breaker holds the craft step
	// (tripWorkshopCraft).
	craftHold time.Time
	// sessions picks the kind of the town spell's next store session.
	sessions sessionSelector
	// buys are the workshop's own market buys (planWorkshopWants).
	buys workshopBuys
	// holds is the persona's keep hook as wireWorkshop found it (keptHold).
	holds func(*World, Item) Hold
	// productSeen is when the town spell first saw each carried D-grade
	// gear product, by object id, aged the ones carried ProductAge since
	// (stampProducts); bought the objects the buy store's gear rows bought
	// (noteBought) and the shop errand's crystalGearWants rows bought
	// (noteShopGear). Both are crystallized (releasedGear).
	productSeen  map[int32]time.Time
	aged, bought map[int32]bool
	// shopGear is the shop errand's last purchase of crystalGearWants' gear
	// (noteShopBuy).
	shopGear shopGearBuy
	// roster is the roster entry last published (publishRoster), rostered
	// set while the board holds it.
	roster   RosterEntry
	rostered bool
	// stock is the craft stock last published (publishStock), next
	// published at stockNext.
	stock     []StockCount
	stockNext time.Time
}

// workshopKeep are the keep hook's templates (docs/crafter-market.md
// section 2): materials every material of a learned target's chain, base
// the base materials among them (what the buy store may list, one unit
// carried), products the learned targets' products.
type workshopKeep struct {
	materials, base, products map[int32]bool
	// crystals are the units of each sold crystal (soldCrystal) the
	// learned targets' chains take, one craft each (spareCrystals).
	crystals map[int32]int64
}

// workshopKey is what the keep sets are computed from: the book's pages and
// the craft levels.
type workshopKey struct {
	dwarven, common           int
	dwarvenLevel, commonLevel int32
}

// workshops reports whether the brain plays the workshop: its persona has
// the feature and town spells, and the travel map is there.
func (b *Brain) workshops() bool {
	return b.persona.Has(FeatureWorkshop) && b.persona.Workshop.TownMax > 0 && b.cfg.Travel != nil
}

// workshopRotate advances the workshop's rotation at now and reports
// whether the bot is in its town spell. The first decision starts a town
// spell in town, else a hunting spell; a town spell over starts the hunting
// spell (without a spot registry the next town spell); a hunting spell over
// with the bot in town starts the town spell. A workshop on the farm path
// (workshopFarms) ends its town spell at the sessions step once no store
// session has work. A posted sale that calls the workshop (saleCalls)
// ends its hunting spell at once (#1005). Every call keeps its roster
// entry (publishRoster). False for a brain that plays no workshop.
func (b *Brain) workshopRotate(now time.Time) bool {
	if !b.workshops() {
		return false
	}
	b.publishRoster(now)
	c, p := &b.ws, &b.persona.Workshop
	switch {
	case c.until.IsZero():
		if b.cfg.Spots == nil || b.inTown(now) {
			b.townSpell(now)
		} else {
			c.until = now.Add(b.spell(p.HuntMin, p.HuntMax))
		}
	case !c.town && b.cfg.Spots != nil && now.Before(c.until) && b.saleCalls(now):
		// A sale names it (#1005): the hunting spell's end sends it home
		// on the workshop supply trip (huntOver) to claim it.
		c.until = now
		b.cfg.log.Info("workshop hunting spell cut for a scroll sale")
	case c.town && b.cfg.Spots != nil && c.step == wsSessions && b.workshopFarms(now) && b.sessionsIdle() && !b.claimLive(now):
		// An empty book with nothing left to sell or buy: the farm path
		// (#901) cuts the town spell short.
		b.huntSpell(now)
	case c.town && !now.Before(c.until) && !b.claimLive(now):
		// A live hand-over claim holds the town spell's end, the claim
		// TTL at most.
		if b.cfg.Spots == nil {
			b.townSpell(now)
			break
		}
		b.huntSpell(now)
	case !c.town && !now.Before(c.until) && b.inTown(now):
		b.townSpell(now)
	}
	return c.town
}

// huntSpell ends the town spell at now and starts the hunting spell, whose
// walk back to a spot is the trip's return leg.
func (b *Brain) huntSpell(now time.Time) {
	c, p := &b.ws, &b.persona.Workshop
	c.town, c.until = false, now.Add(b.spell(p.HuntMin, p.HuntMax))
	b.wh.queue.put(sourceWorkshop, WarehouseRequest{})
	b.endWorkshopCraft()
}

// workshopFarms reports whether the workshop takes the farm path at now
// (#901, docs/crafter-market.md section 1): its book holds no recipe of a
// target (craftplan.Targets, workshopKeep) and no scroll of a recipe it can
// register is within its reach (scrollInReach). Its hunting spell's end
// then sends it home on no supply trip (huntOver), and a town spell whose
// store sessions have nothing to sell or buy (sessionsIdle) ends there
// (workshopRotate): it farms and levels like a farmer, its craft levels
// bringing its targets' scrolls within reach, instead of idling in town.
// Its town visits (a supply trip, a death) still run the look, the stock
// and the craft step and any store session with work.
func (b *Brain) workshopFarms(now time.Time) bool {
	if !b.workshops() || b.cfg.Travel.recipes == nil || len(b.workshopKeep().products) > 0 {
		return false
	}
	return !b.scrollInReach(now)
}

// scrollInReach reports whether a recipe scroll the workshop can register
// now (learnable), not refused this session, is carried or stored in its
// private warehouse, or whether a posted hand-over names it that it would
// claim (takesHandover): a sale's scroll at its next craft level counts, as
// the claim does (buysScroll).
func (b *Brain) scrollInReach(now time.Time) bool {
	scrolls := b.workshopScrolls()
	reach := func(t int32) bool {
		return !b.ws.refused[t] && slices.ContainsFunc(scrolls[t], b.learnable)
	}
	for _, it := range b.world.Inventory.Items {
		if it.Count > 0 && reach(it.TemplateID) {
			return true
		}
	}
	for _, r := range b.wh.private.Contents {
		if reach(r.TemplateID) {
			return true
		}
	}
	if b.cfg.Market == nil {
		return false
	}
	self := b.world.Self.ObjectID
	for _, e := range b.readBoard(now).handovers {
		if e.state == HandoverPosted && e.customer != self && slices.Contains(e.crafters, self) && b.takesHandover(e) {
			return true
		}
	}
	return false
}

// saleCalls reports whether a posted sale hand-over names the workshop in
// its roster town (publishRoster) that it would claim (takesHandover): the
// sale that cuts its hunting spell (workshopRotate) and so keeps it off the
// farm path (scrollInReach) until it claims in its town spell.
func (b *Brain) saleCalls(now time.Time) bool {
	c, self := &b.ws, b.world.Self.ObjectID
	if b.cfg.Market == nil || !c.rostered {
		return false
	}
	for _, e := range b.readBoard(now).handovers {
		if e.state == HandoverPosted && e.price > 0 && e.town == c.roster.town && e.customer != self && slices.Contains(e.crafters, self) && b.takesHandover(e) {
			return true
		}
	}
	return false
}

// publishRoster keeps the workshop's roster entry on the market board
// (#1005, docs/crafter-market.md 7.5), so a scroll sale names it with no
// store of it open: the board town it stands in, else the board town of
// the town nearest to it (where its trip home lands, walkHome), its Create
// Item level, its book's recipes and the scrolls it buys on no sale
// (rosterSkips). It goes to the board only when it changed (the book
// compared in place), and off it with no Create Item or no board town; the
// board drops it when the bot stops (StoreRegistry.leave).
func (b *Brain) publishRoster(now time.Time) {
	r, c, self := b.cfg.Market, &b.ws, b.world.Self.ObjectID
	if r == nil || self == 0 {
		return
	}
	e := RosterEntry{owner: self, createItem: b.craftLevel(true)}
	town, ok := b.boardTown(now)
	if !ok {
		if t := b.nearestTown(b.world.Self.Position(now)); t != nil {
			town, ok = r.Town(*t)
		}
	}
	ok = ok && e.createItem > 0
	b.publishStock(now, ok)
	book := &b.world.Recipes
	if ok {
		e.town, e.skip = town, b.rosterSkips()
	}
	if ok == c.rostered && (!ok || c.roster.SameHead(&e) && c.roster.BookIs(book.Dwarven, book.Common)) {
		return
	}
	if ok {
		e.book = slices.Concat(book.Dwarven, book.Common)
		r.SetRoster(self, &e)
	} else {
		r.SetRoster(self, nil)
	}
	c.roster, c.rostered = e, ok
}

// publishStock keeps a rostered workshop's craft stock (stockCounts) on the
// market board beside its roster entry for the demand ledger (DH3), computed
// once per demandGap and sent only when it changed; off the roster it goes.
// The board drops it when the bot stops (StoreRegistry.leave).
func (b *Brain) publishStock(now time.Time, rostered bool) {
	r, c, self := b.cfg.Market, &b.ws, b.world.Self.ObjectID
	if !rostered {
		if c.stock != nil {
			r.SetStock(self, nil)
		}
		c.stock, c.stockNext = nil, time.Time{}
		return
	}
	if now.Before(c.stockNext) {
		return
	}
	c.stockNext = now.Add(demandGap)
	if st := b.stockCounts(); !slices.Equal(st, c.stock) {
		r.SetStock(self, st)
		c.stock = st
	}
}

// stockCounts is the workshop's craft stock by item: its crafting stock
// (craftStock) and its private warehouse's craft items, as huntShortfall
// plans with them.
func (b *Brain) stockCounts() []StockCount {
	stock := b.craftStock()
	for _, r := range b.wh.private.Contents {
		if b.cfg.Travel.craftItems[r.TemplateID] {
			stock[r.TemplateID] += int64(r.Count)
		}
	}
	var out []StockCount
	for _, id := range slices.Sorted(maps.Keys(stock)) {
		if n := stock[id]; n > 0 {
			out = append(out, StockCount{item: id, count: n})
		}
	}
	return out
}

// rosterSkips are the recipe scroll templates, sorted, the workshop buys on
// no sale whatever it teaches (buysScroll): one it carries (kept for its
// next Create Item level, spareScroll, or not yet registered) and one whose
// registration was refused this session. Nil for none.
func (b *Brain) rosterSkips() []int32 {
	scrolls := b.recipeScrolls()
	var skip []int32
	for t, refused := range b.ws.refused {
		if refused {
			skip = append(skip, t)
		}
	}
	for _, it := range b.world.Inventory.Items {
		if _, ok := scrolls[it.TemplateID]; ok && it.Count > 0 {
			skip = append(skip, it.TemplateID)
		}
	}
	slices.Sort(skip)
	return slices.Compact(skip)
}

// sessionsIdle reports whether the town spell's store sessions have nothing
// to do: no store opening or open, none picked, and no session kind with
// work (sessionSelector.idle).
func (b *Brain) sessionsIdle() bool {
	st := &b.store
	return !st.active() && b.world.Self.StoreType == 0 && st.kind == storeSell && !st.products && b.ws.sessions.idle()
}

// townSpell starts a town spell at now: no spot, and its steps from the
// look.
func (b *Brain) townSpell(now time.Time) {
	b.endWorkshopCraft()
	c, p := &b.ws, &b.persona.Workshop
	c.town, c.until = true, now.Add(b.spell(p.TownMin, p.TownMax))
	c.step, c.anchor, c.deadline, c.queued = wsLook, b.world.Self.Position(now), now.Add(workshopStepTimeout), false
	c.backBy = time.Time{}
	b.wh.queue.put(sourceWorkshop, WarehouseRequest{})
	b.leaveSpot()
}

// huntOver reports whether a workshop's hunting spell is over at now: the
// supply trip's workshop cause (causeWorkshop). A workshop on the farm path
// (workshopFarms) takes no such trip: it goes home as a farmer does.
func (b *Brain) huntOver(now time.Time) bool {
	c := &b.ws
	return b.workshops() && b.cfg.Spots != nil && !c.town && !c.until.IsZero() && !now.Before(c.until) && !b.workshopFarms(now)
}

// ruleWorkshop is the workshop's rule 9 errand "workshop"
// (docs/crafter-market.md section 1), after "craft": in its town spell it
// queues the session's first look at the private warehouse, then the stock
// request (workshopStock), as sourceWorkshop requests of the private queue
// that rule "warehouse" runs; recipe scrolls are rule "recipe"'s
// (workshopLearn). Then the craft step (workshopCraft), which holds the turn
// while it crafts and states its own pacing. At the sessions step it picks
// the next store session (pickSession), which rule "store" opens; the store
// sessions are bound by the store kinds' pacing.
func (b *Brain) ruleWorkshop(now time.Time) (Action, bool) {
	if !b.workshops() || b.world.Self.InCombat || !b.workshopRotate(now) {
		return Action{}, false
	}
	c, e := &b.ws, &b.wh
	if c.step == wsLook {
		switch {
		case !b.workshopKeeper(now):
			// No keeper serves this town: no look, no stock (#835).
			e.queue.put(sourceWorkshop, WarehouseRequest{})
			c.step, c.deadline = wsCraft, now.Add(workshopStepTimeout)
		case e.private.Known:
			e.queue.put(sourceWorkshop, WarehouseRequest{})
			c.step, c.deadline = wsStock, now.Add(workshopStepTimeout)
		case now.Before(c.deadline):
			// Queued again from its own state each tick until it ran.
			e.queue.put(sourceWorkshop, b.workshopRequest(WarehouseRequest{Look: true}))
			return Action{}, false
		default:
			e.queue.put(sourceWorkshop, WarehouseRequest{})
			c.step, c.deadline = wsCraft, now.Add(workshopStepTimeout)
		}
	}
	if c.step == wsStock {
		switch {
		case !c.queued:
			b.readBoard(now)
			req := b.workshopStock()
			if req.empty() {
				c.step, c.deadline = wsCraft, now.Add(workshopStepTimeout)
				break
			}
			e.queue.put(sourceWorkshop, b.workshopRequest(req))
			c.queued = true
		case e.running && e.from == sourceWorkshop:
			// The errand runs it.
		case !e.queue[sourceWorkshop].empty() && now.Before(c.deadline):
			// It waits its turn.
		default:
			e.queue.put(sourceWorkshop, WarehouseRequest{})
			c.step, c.deadline = wsCraft, now.Add(workshopStepTimeout)
		}
	}
	if c.step == wsCraft {
		if a, ok := b.workshopCraft(now); ok || c.step == wsCraft {
			return a, ok
		}
	}
	if c.step == wsSessions {
		if a, ok := b.workshopWalkBack(now); ok {
			return a, true
		}
		b.pickSession(now)
	}
	return Action{}, false
}

// workshopKeeper reports whether a private keeper may serve the town
// spell's requests, as startWarehouse picks one: a keeper in sight or a
// keeper spawn within the persona's Reach of the anchor, not one known to
// keep no private warehouse nor one shunned. Without one the warehouse
// steps are skipped
// (#835): a town with no keeper in reach has nothing to look at.
func (b *Brain) workshopKeeper(now time.Time) bool {
	m, e := b.cfg.Travel, &b.wh
	reach := int64(b.persona.Workshop.Reach) * int64(b.persona.Workshop.Reach)
	near := func(npcID int32, at Point) bool {
		return m.keepers[npcID] && !e.noPrivate[npcID] && !e.shunned.held(npcID, now) && dist2(b.ws.anchor, at) <= reach
	}
	for _, o := range b.world.Objects {
		if o.Kind == KindNPC && !o.Dead && near(o.NPCID, o.Position(now)) {
			return true
		}
	}
	for npcID := range m.keepers {
		for _, at := range m.spawns[npcID] {
			if near(npcID, at) {
				return true
			}
		}
	}
	return false
}

// workshopWalkBack walks the bot back to where its town spell began before
// a store session (#835): the warehouse steps walk it to the private keeper
// nearest the anchor, which may stand past storeTownRadius from the town's
// gatekeeper (Gludin's stands 3928 away), where the store registry has no
// place and no session would open. It starts only out of every town of
// the registry, to an anchor inside one, and once started walks all the
// way, so the store opens at the anchor and not on the town's edge, the
// bot at a standstill. It walks through the walker (one
// MoveBackwardToLocation per checked segment, through the frame pacer) and
// holds the turn while it walks. A walk that arrives ends; one that ends
// unreachable or runs workshopStepTimeout is not tried again this spell,
// and the sessions go on where the bot stands.
func (b *Brain) workshopWalkBack(now time.Time) (Action, bool) {
	c, r := &b.ws, b.cfg.Stores
	if r == nil || b.store.active() || b.world.Self.StoreType != 0 || b.called() || !c.backBy.IsZero() && !now.Before(c.backBy) {
		return Action{}, false
	}
	if c.backBy.IsZero() {
		if _, in := r.Town(b.world.Self.Position(now)); in {
			return Action{}, false
		}
		if _, ok := r.Town(c.anchor); !ok {
			return Action{}, false
		}
		c.backBy = now.Add(workshopStepTimeout)
	}
	switch a, st := b.goTo(c.anchor, anchorArrive, walkPlace, now); st {
	case walkWalking:
		return a, true
	case walkArrived:
		c.backBy = time.Time{}
	default:
		c.backBy = now
	}
	return Action{}, false
}

// workshopRequest is req at the private keeper nearest where the town
// spell began.
func (b *Brain) workshopRequest(req WarehouseRequest) WarehouseRequest {
	req.Anchor, req.Reach = b.ws.anchor, b.persona.Workshop.Reach
	return req
}

// workshopStock is the town spell's stock request (docs/crafter-market.md
// section 1, step 1): withdraw what the chains of this spell's crafts take
// that the bot does not carry (the best workshopCrafts learned targets the
// stock covers, and beside them one craft of each learned shot target,
// workshopShot, the stock covers), deposit the keep hook's materials no such chain takes, and
// keep one unit of every base material carried, withdrawing one when none
// is: what the buy store may list (#791); withdraw the unwanted gear the
// craft step crystallizes (workshopGearRows); and withdraw and keep the
// planned exchange's crystals (the Crystal C batch, crystalExchange).
func (b *Brain) workshopStock() WarehouseRequest {
	keep := b.workshopKeep()
	carried := b.craftStock()
	stock := make(map[int32]int64)
	for _, r := range b.wh.private.Contents {
		stock[r.TemplateID] += int64(r.Count)
	}
	in := b.workshopInput(carried, stock)
	// left is the stock the crafts picked so far leave: each next craft is
	// checked against it, so two crafts never count the same material.
	left := in
	left.Inventory, left.Stock = maps.Clone(carried), maps.Clone(stock)
	takes := make(map[int32]int64)
	crafts := 0
	for _, t := range craftplan.Targets(in, b.workshopGear()) {
		shot := b.workshopShot(t.Product)
		if !t.Learned || crafts == workshopCrafts && !shot {
			continue
		}
		need, ok := craftplan.Shortfall(left, craftplan.DefaultConfig(), t.Recipe, 1)
		if !ok || need.Exhausted || slices.ContainsFunc(need.Lacks, func(g datapack.Ingredient) bool { return g.ItemID != adenaID }) {
			continue
		}
		for _, g := range need.Takes {
			id, n := g.ItemID, int64(g.Count)
			takes[id] += n
			from := min(n, left.Inventory[id])
			left.Inventory[id] -= from
			left.Stock[id] = max(0, left.Stock[id]-(n-from))
		}
		if !shot {
			crafts++
		}
	}
	// The planned exchange's crystals (the Crystal C batch, crystalExchange)
	// are carried to it: withdrawn, never deposited.
	if o, ok := b.plannedExchange(); ok {
		for i, n := range o.crystals {
			takes[exchangeCrystals[i]] += n
		}
	}
	var req WarehouseRequest
	withdrawn := make(map[int32]bool)
	for _, id := range slices.Sorted(maps.Keys(takes)) {
		if n := min(stock[id], takes[id]-carried[id]); n > 0 {
			req.Withdraw = append(req.Withdraw, WarehouseRow{TemplateID: id, Count: rowCount(n)})
			withdrawn[id] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(keep.base)) {
		if carried[id] == 0 && !withdrawn[id] && stock[id] > 0 {
			req.Withdraw = append(req.Withdraw, WarehouseRow{TemplateID: id, Count: 1})
		}
	}
	req.Withdraw = append(req.Withdraw, b.workshopGearRows()...)
	for _, id := range slices.Sorted(maps.Keys(carried)) {
		if !keep.materials[id] || keep.products[id] || b.recipeScroll(id) {
			continue
		}
		hold := takes[id]
		if keep.base[id] {
			hold = max(hold, 1)
		}
		if n := carried[id] - hold; n > 0 {
			req.Deposit = append(req.Deposit, WarehouseRow{TemplateID: id, Count: rowCount(n)})
		}
	}
	return req
}

// rowCount is n as a warehouse row's count, at most the largest int32.
func rowCount(n int64) int32 { return int32(min(n, math.MaxInt32)) }

// workshopInput is the planner's own-stock input (craftplan.Input.Stock):
// inventory and stock, the recipes and reference prices, the shots' demand
// (shotDemand), the book with its room (bookRoom) and the craft levels.
func (b *Brain) workshopInput(inventory, stock map[int32]int64) craftplan.Input {
	m, book := b.cfg.Travel, &b.world.Recipes
	dwarven, common := b.bookRoom()
	return craftplan.Input{
		Inventory: inventory, Stock: stock, Recipes: m.recipes, Prices: m.prices, Demand: b.shotDemand(),
		Book:         slices.Concat(book.Dwarven, book.Common),
		DwarvenLevel: b.world.Skills[skillCreateItem].Level, CommonLevel: b.world.Skills[skillCommonCraft].Level,
		DwarvenLimit: int(dwarven), CommonLimit: int(common),
		MaxMP: b.world.Self.MaxMP,
	}
}

// bookRoom is each recipe book page's places: ExStorageMaxCount's
// (World.Self.StorageLimits) once the server sent it, else recipeBookRoom.
func (b *Brain) bookRoom() (dwarven, common int32) {
	l := &b.world.Self.StorageLimits
	dwarven, common = l.DwarfRecipe, l.CommonRecipe
	if dwarven <= 0 {
		dwarven = recipeBookRoom
	}
	if common <= 0 {
		common = recipeBookRoom
	}
	return dwarven, common
}

// workshopGear is the targets' candidate products (craftplan.Targets): the
// travel map's weapons and armor, any grade (D57 Q7), each weighted 1 plus
// the market board's demand pieces naming it, and the shots no spawned
// merchant sells (workshopShot), weighted 1.
func (b *Brain) workshopGear() map[int32]int64 {
	gear := make(map[int32]int64, len(b.cfg.Travel.gear))
	for id := range b.cfg.Travel.gear {
		gear[id] = 1
	}
	for id := range b.shotTable() {
		if b.workshopShot(id) {
			gear[id] = 1
		}
	}
	for _, d := range b.board.demand {
		if _, ok := gear[d.item]; ok {
			gear[d.item]++
		}
	}
	return gear
}

// workshopShot reports whether template id is a shot the workshop crafts
// for the market (#879, docs/crafter-market.md section 4): one of the travel
// map's shot templates, no beginner's, that no spawned merchant sells, the
// D-grade and better ones (Soulshot D, recipe 20; Spiritshot D, recipe
// 317), whose only other seller is the unspawned Sales Cat. Its craft is
// planned beside the workshopCrafts gear crafts, and only once the
// workshop holds its crystal (planWorkshopWants, workshopStock): the
// crystal comes from crystallizing (workshopCrystal), the ore from a
// grocer (workshopOre).
func (b *Brain) workshopShot(id int32) bool {
	s, ok := b.shotTable()[id]
	return ok && !s.beginner && !b.cfg.Travel.spawnedSold[id]
}

// shotWithoutCrystal reports whether target product's craft lacks a crystal
// (isCrystal) and is a workshop shot (workshopShot): the workshop plans a
// shot only from the Crystal D it holds, so such a craft is no material want
// of any kind, bought (planWorkshopWants, buyNeeds) or hunted
// (huntShortfall).
func (b *Brain) shotWithoutCrystal(product int32, lacks []datapack.Ingredient) bool {
	return slices.ContainsFunc(lacks, func(g datapack.Ingredient) bool { return isCrystal(g.ItemID) }) && b.workshopShot(product)
}

// shotDemand is the planner's demand on the workshop's shots
// (craftplan.Input.Demand): per shot of workshopShot, its reference price
// times WorkshopPolicy.ProductMarkupMax past 100 percent, the most its sell
// store lists one at (productPrice). No merchant competes for them, and at
// reference prices the Spiritshot D craft (100 shots at 18 for three Spirit
// Ore at 400 and a Crystal D at 650) has no margin (craftplan.Build).
func (b *Brain) shotDemand() map[int32]int64 {
	over := int64(b.persona.Workshop.ProductMarkupMax) - 100
	if over <= 0 || !b.workshops() {
		return nil
	}
	var out map[int32]int64
	for id := range b.shotTable() {
		if d := int64(b.cfg.Travel.prices[id]) * over / 100; d > 0 && b.workshopShot(id) {
			if out == nil {
				out = make(map[int32]int64)
			}
			out[id] = d
		}
	}
	return out
}

// workshopKeep are the keep hook's sets, computed again when the book or a
// craft level changed: for every learned target, the materials of its chain
// planned from no stock, so the base ones are its shortfall.
func (b *Brain) workshopKeep() workshopKeep {
	c, m, book := &b.ws, b.cfg.Travel, &b.world.Recipes
	key := workshopKey{
		dwarven: len(book.Dwarven), common: len(book.Common),
		dwarvenLevel: b.world.Skills[skillCreateItem].Level, commonLevel: b.world.Skills[skillCommonCraft].Level,
	}
	if c.planned && c.planKey == key {
		return c.keep
	}
	c.planned, c.planKey = true, key
	k := workshopKeep{materials: make(map[int32]bool), base: make(map[int32]bool), products: make(map[int32]bool), crystals: make(map[int32]int64)}
	in := b.workshopInput(map[int32]int64{}, map[int32]int64{})
	for _, t := range craftplan.Targets(in, b.workshopGear()) {
		if !t.Learned {
			continue
		}
		k.products[t.Product] = true
		need, ok := craftplan.Shortfall(in, craftplan.DefaultConfig(), t.Recipe, 1)
		if !ok {
			continue
		}
		for _, g := range need.Lacks {
			if g.ItemID != adenaID {
				k.materials[g.ItemID], k.base[g.ItemID] = true, true
			}
			if soldCrystal(g.ItemID) {
				k.crystals[g.ItemID] += int64(g.Count)
			}
		}
		for _, s := range need.Steps {
			for _, g := range m.recipes[s.Recipe].Materials {
				if g.ItemID != adenaID {
					k.materials[g.ItemID] = true
				}
			}
		}
	}
	c.keep = k
	return k
}

// recipeScroll reports whether template t is a recipe scroll of the travel
// map.
func (b *Brain) recipeScroll(t int32) bool {
	_, ok := b.workshopScrolls()[t]
	return ok
}

// workshopScrolls maps each recipe scroll template to the recipes it
// teaches, built on first use.
func (b *Brain) workshopScrolls() map[int32][]int32 {
	c := &b.ws
	if c.scrolls == nil {
		c.scrolls = make(map[int32][]int32)
		for _, id := range slices.Sorted(maps.Keys(b.cfg.Travel.recipes)) {
			if s := b.cfg.Travel.recipes[id].ScrollID; s != 0 {
				c.scrolls[s] = append(c.scrolls[s], id)
			}
		}
	}
	return c.scrolls
}

// wireWorkshop wraps the persona's keep hook (Holds) with the workshop's
// (workshopHold), after the persona's own, and registers the store session
// kinds' has-work predicates with the session selector. The gear errand
// wears neither a piece bought to crystallize (ws.bought) nor an
// ingredient of the Crystal C batch (crystalExchange, #982).
func (b *Brain) wireWorkshop() {
	b.ws.sessions.register(storeSell, b.productWork)
	b.ws.sessions.register(storeBuy, b.buyWork)
	b.ws.sessions.register(storeManufacture, b.manufactureWork)
	b.ws.holds = b.persona.Holds
	b.persona.Holds = func(w *World, it Item) Hold {
		h := b.keptHold(w, it)
		h.Keep = h.Keep || b.crystalLoot(it)
		h.NoWear = h.NoWear || b.ws.bought[it.ObjectID] || b.batchGear(it.TemplateID)
		return h
	}
}

// keptHold is the workshop's keep hook's answer for item it but for the
// gear it keeps to crystallize (crystalLoot): the persona's own hook's
// (ws.holds), kept as well by workshopHold.
func (b *Brain) keptHold(w *World, it Item) Hold {
	var h Hold
	if b.ws.holds != nil {
		h = b.ws.holds(w, it)
	}
	h.Keep = h.Keep || b.workshopHold(it)
	return h
}

// crystalLoot reports whether the workshop's keep hook keeps gear item it
// for the craft step to crystallize (#948): its crystals worth more than
// it at the bot's Crystallize level (worthCrystallizing) and no customer
// asking for it on the market board. The hook keeps it so neither the
// merchant's sale of junk (SellAt), a store sale nor the overweight drop
// takes the looted D-grade piece before the town spell's craft step,
// which crystallizes it unless the gear errand wears it next
// (unwantedGear): crystallizing is the workshop's only Crystal D and C
// source, the Soulshot D craft's (docs/crafter-market.md section 4). A
// planned exchange's gear ingredient (exchangeKeeps: the Crystal C batch's
// swords, #982) is kept for the exchange, not to crystallize.
func (b *Brain) crystalLoot(it Item) bool {
	return b.crystalWorth(it) && !b.exchangeKeeps(it.TemplateID)
}

// crystalWorth is crystalLoot but for the planned exchange: gear item it's
// crystals worth more than it at the bot's Crystallize level
// (worthCrystallizing) and no customer asking for it on the market board.
func (b *Brain) crystalWorth(it Item) bool {
	if !b.workshops() {
		return false
	}
	if _, ok := b.cfg.Travel.WorthCrystallizing(it.TemplateID, b.world.Skills[skillCrystallize].Level); !ok {
		return false
	}
	return !slices.ContainsFunc(b.board.demand, func(d MarketDemand) bool { return d.item == it.TemplateID })
}

// workshopHold is the workshop's keep hook (docs/crafter-market.md section
// 2): every recipe scroll, learnable or not (one it cannot register is
// stock to sell, D57 Q5), every material of a learned target's chain, the
// learned targets' products until listed or released to crystallize
// (releasedGear), and Crystal D and C
// (soldCrystal), which a target's chain takes or the sell store lists
// (spareCrystals), so neither the merchant's sale (junk) nor the overweight
// drop gives them away.
func (b *Brain) workshopHold(it Item) bool {
	if !b.workshops() || b.cfg.Travel.recipes == nil {
		return false
	}
	t := it.TemplateID
	k := b.workshopKeep()
	return soldCrystal(t) || b.recipeScroll(t) || k.materials[t] || k.products[t] && !b.releasedGear(it)
}

// workshopLearn is the workshop's recipe scroll for rule "recipe", 0 for
// none: the first carried scroll, by template, of a recipe not in the book
// whose level its craft reaches, with room on its page (bookRoom) and not
// refused this session. last is the errand's last attempt: a lasting
// refusal (learnLasting) marks its scroll refused; a passing one (the book
// open refused mid-cast, the book locked by an open manufacture store)
// leaves it to the errand's next attempt, after learnRetry.
func (b *Brain) workshopLearn(last LearnResult) int32 {
	if !b.workshops() || b.cfg.Travel.recipes == nil {
		return 0
	}
	c := &b.ws
	if last.Outcome == LearnRefused && last.Scroll != 0 && slices.Contains(learnLasting, last.Msg) {
		if c.refused == nil {
			c.refused = make(map[int32]bool)
		}
		c.refused[last.Scroll] = true
	}
	scrolls := b.workshopScrolls()
	carried := make(map[int32]bool)
	for _, it := range b.world.Inventory.Items {
		if _, ok := scrolls[it.TemplateID]; ok && !c.refused[it.TemplateID] {
			carried[it.TemplateID] = true
		}
	}
	for _, s := range slices.Sorted(maps.Keys(carried)) {
		if slices.ContainsFunc(scrolls[s], b.learnable) {
			return s
		}
	}
	return 0
}

// learnLasting are the learn refusals that hold for the session (server
// craft/craft.go Register): the recipe is in the book, no craft ability for
// its page, the Create Item level is below the recipe's, the page is full.
// msgCantAlterRecipeBook (a manufacture store is open) and
// msgNoRecipeBookWhileCasting pass.
var learnLasting = []int32{
	msgRecipeAlreadyRegistered, msgCantRegisterNoAbilityToCraft,
	msgCreateLvlTooLowToRegister, msgUpToS1RecipesCanRegister,
}

// learnable reports whether the bot can register recipe id: not in the
// book, its craft at the recipe's level or above, a place left on its page.
func (b *Brain) learnable(id int32) bool { return b.learnableBy(id, 0) }

// learnableBy is learnable with the craft ahead levels higher: a recipe up
// to ahead levels above the craft passes.
func (b *Brain) learnableBy(id, ahead int32) bool {
	r, book := b.cfg.Travel.recipes[id], &b.world.Recipes
	dwarven, common := b.bookRoom()
	lvl, page, room := b.world.Skills[skillCommonCraft].Level, len(book.Common), common
	if r.Dwarven {
		lvl, page, room = b.world.Skills[skillCreateItem].Level, len(book.Dwarven), dwarven
	}
	return !book.Has(id) && lvl > 0 && r.Level <= lvl+ahead && int32(page) < room
}
