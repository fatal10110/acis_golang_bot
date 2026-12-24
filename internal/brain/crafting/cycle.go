package crafting

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// phase is where the crafter's cycle stands.
type phase uint8

const (
	// craftIdle: no cycle; the next check is due at nextCheck.
	craftIdle phase = iota
	// craftLook: the check's look at the warehouse (Request.Look).
	craftLook
	// craftWithdraw: the plan's withdrawal under the lease, then the deposit of what no
	// plan needs.
	craftWithdraw
	// craftMake: crafting the plan's steps.
	craftMake
	// craftDeposit: the deposit of the weight guard or of the cycle's end.
	craftDeposit
)

// phaseNames are the names the status shows (CrafterStatus.Phase).
var phaseNames = [...]string{
	craftIdle:     "idle",
	craftLook:     "look",
	craftWithdraw: "withdraw",
	craftMake:     "make",
	craftDeposit:  "deposit",
}

func (p phase) String() string {
	if int(p) < len(phaseNames) {
		return phaseNames[p]
	}
	return fmt.Sprintf("phase(%d)", uint8(p))
}

// cycle is the crafter's cycle (rule "craft"). It is owned by the brain's goroutine.
type cycle struct {
	phase phase
	// own is set for the workshop's craft step: the make loop from the bot's own stock,
	// with no board, no clan and no warehouse step; its re-plan, breaker and end are the
	// workshop's (Hooks.OwnReplan, OwnTrip, OwnEnd). Nothing here sets it.
	own bool
	// req is the warehouse request of the phase, asked once (Want), askedAt when;
	// deadline is when the phase gives up.
	req      Request
	asked    bool
	askedAt  time.Time
	deadline time.Time
	// nextCheck is when the next check is due; zero checks at once.
	nextCheck time.Time
	// bookAt is when the last recipe book open went out.
	bookAt time.Time
	// plan is the cycle's plan; orders the board orders it serves, by the index the
	// plan's chains name.
	plan   craftplan.Plan
	orders []botclient.CraftOrder
	// learn are the plan's recipe scrolls not handed to the recipe errand yet.
	learn []int32
	// chain and step are the step crafting, done its crafts answered (successes and
	// failed rolls).
	chain, step int
	done        int64
	// pending is set from a craft's send to its answer; sentAt when it went out, failure
	// the system message ahead of its answer, nextAt when the next craft may go out.
	pending bool
	sentAt  time.Time
	failure botclient.CraftFailure
	nextAt  time.Time
	// fails and timeouts are the breaker's streaks; tripped is set once one stopped the
	// cycle.
	fails, timeouts int
	tripped         bool
	// replan re-plans from the inventory before the next craft.
	replan bool
	// resume returns to crafting after the weight guard's deposit; made is set by a craft
	// since the last guard.
	resume, made bool
	// crafted is set once a chain was crafted this cycle.
	crafted bool
	// crystal is the cycle's crystallizing, ahead of its crafts (crystal.go).
	crystal crystalStep
	// delivering are the products of crafted orders the deposit under way carries, by
	// order.
	delivering map[botclient.OrderID]int64
	// clanMade are the products the chains for the clan made that the crafting stock
	// leaves out as the bot's own supplies (shots, potions, Scrolls of Escape), by
	// template: the clan's, deposited with the cycle's output (#688). A deposit that
	// lands takes off what it carried of them (clanDepositing); what a failed deposit
	// leaves carries over to the next cycle, at most what the bot carries.
	clanMade, clanDepositing map[int32]int64
	// ended is how the last cycle ended; it survives the cycle's reset.
	ended botclient.CraftEnded
}

// begin starts phase ph with warehouse request req at now.
func (y *cycle) begin(ph phase, req Request, now time.Time) {
	y.phase, y.req, y.asked, y.askedAt = ph, req, false, time.Time{}
	y.deadline = now.Add(crafterPhaseTimeout)
}

// empty reports whether req asks for nothing (WarehouseRequest.empty).
func empty(req Request) bool { return !req.Look && len(req.Withdraw) == 0 && len(req.Deposit) == 0 }

// Want is the warehouse request the errand starts while the crafter's cycle owns the
// warehouse (the warehouse's Hooks.CrafterWant): owns is true in every phase but idle, even
// with an empty request (asked already, or waiting for the board's lease), so the
// persona's own want never starts a request in the middle of a cycle. A withdrawal waits
// for the board's warehouse lease (CraftBoard.TakeLease). Off: none, and not owned.
func (c *Crafting) Want(now time.Time) (req Request, owns bool) {
	if !c.plays() || c.c.phase == craftIdle {
		return Request{}, false
	}
	y, w := &c.c, c.d.World
	if y.asked || empty(y.req) {
		return Request{}, true
	}
	if y.phase == craftWithdraw && !c.d.Cfg.CraftBoard.TakeLease(w.Clan.ID, w.Self.ObjectID, now) {
		return Request{}, true
	}
	y.asked, y.askedAt = true, now
	return y.req, true
}

// Craft is rule "craft" (docs/crafting.md section 5), after the warehouse and recipe
// errands that run its requests: out of combat, a check every CheckEvery (sooner for an
// order with its materials in) looks at the clan warehouse, plans, withdraws under the
// board's lease, crafts the plan's steps, and deposits the products and leftovers no plan
// needs, before the weight passes 50 % and at the end. It holds the turn while a cycle
// runs, so the bot farms only between cycles.
//
// It sends RequestRecipeItemMakeSelf, one per answer (RecipeItemMakeInfo, the combat
// refusal or craftReplyTimeout), at least botclient.CraftGap plus up to craftJitter apart
// (the pacer's craft gate keeps CraftGap, over the server's silent 300 ms
// ManufactureDelay), and a RequestRecipeBookOpen per unknown page, one per
// recipeReplyTimeout and none while a recipe attempt runs (the errand opens the pages
// then). The warehouse errand paces its opens (MinOpenGap) and bypasses. Off: no match.
func (c *Crafting) Craft(now time.Time) (Action, bool) {
	if !c.plays() || c.d.World.Self.InCombat || c.d.World.Self.Dead {
		return Action{}, false
	}
	y, w := &c.c, c.d.World
	// A craft step bounds itself (craftReplyTimeout, a rest ends): the deadline bounds
	// the warehouse steps.
	if y.phase != craftIdle && (w.Clan.ID == 0 || y.phase != craftMake && !now.Before(y.deadline)) {
		c.endCycle(now, false)
		return Action{}, false
	}
	c.renewClaims(now)
	switch y.phase {
	case craftIdle:
		if w.Clan.ID == 0 || !c.checkDue(now) {
			return Action{}, false
		}
		// A recipe attempt's open waits for its page, and an open of ours would answer it
		// (#652); the errand's open in turn waits for ours. The check waits for either,
		// each bounded by its own recipeReplyTimeout, even when the recipe row does not
		// run (a karma row) to end the attempt.
		e, book := &c.learn, &w.Recipes
		if e.scroll != 0 && !(book.DwarvenKnown && book.CommonKnown) && (e.opening && now.Before(e.waitUntil) || y.bookPending(now)) {
			return Action{}, false
		}
		if a, ok := c.openBook(now); ok {
			return a, true
		}
		y.begin(craftLook, Request{Look: true}, now)
		return Action{}, true
	case craftMake:
		return c.next(now)
	}
	if !y.asked || c.running() {
		return Action{}, true
	}
	c.errandDone(now)
	if y.phase == craftMake {
		return c.next(now)
	}
	return Action{}, true
}

// openBook opens a page of the recipe book the bot does not know yet, one per
// recipeReplyTimeout: the planner plans only recipes in the book.
func (c *Crafting) openBook(now time.Time) (Action, bool) {
	book, y := &c.d.World.Recipes, &c.c
	if book.DwarvenKnown && book.CommonKnown || y.bookPending(now) {
		return Action{}, false
	}
	y.bookAt = now
	return recipeBookAction(!book.DwarvenKnown), true
}

// bookPending reports whether the craft row's last book open may still be waiting for its
// answer at now: within recipeReplyTimeout of it.
func (y *cycle) bookPending(now time.Time) bool {
	return !y.bookAt.IsZero() && now.Before(y.bookAt.Add(recipeReplyTimeout))
}

// checkDue reports whether a check is due: nextCheck passed, or the board holds an order
// with its materials in that the bot can make. A breaker's hold holds every check, that
// order's too.
func (c *Crafting) checkDue(now time.Time) bool {
	y := &c.c
	if now.Before(y.ended.HoldUntil()) {
		return false
	}
	if !now.Before(y.nextCheck) {
		return true
	}
	for _, o := range c.d.Cfg.CraftBoard.Orders(c.d.World.Clan.ID, now) {
		if o.State == botclient.OrderMaterialsIn && c.canMake(o.Product) {
			return true
		}
	}
	return false
}

// canMake reports whether a recipe in the bot's book makes product.
func (c *Crafting) canMake(product int32) bool {
	recipes := c.d.Cfg.Travel.Recipes()
	for _, id := range slices.Concat(c.d.World.Recipes.Dwarven, c.d.World.Recipes.Common) {
		if r, ok := recipes[id]; ok && r.Product.ItemID == product {
			return true
		}
	}
	return false
}

// errandDone moves the cycle on once its warehouse request ended.
func (c *Crafting) errandDone(now time.Time) {
	y, st, board, w := &c.c, c.clan(), c.d.Cfg.CraftBoard, c.d.World
	switch y.phase {
	case craftLook:
		r := st.Withdraw
		if r.At.Before(y.askedAt) || r.Outcome != botclient.WarehouseListed && r.Outcome != botclient.WarehouseEmpty {
			c.endCycle(now, false)
			return
		}
		c.plan(now, true)
	case craftWithdraw:
		board.ReleaseLease(w.Clan.ID, w.Self.ObjectID)
		// The deposit after the withdrawal can carry the products of orders an earlier
		// cycle's failed deposit left crafted.
		if r := st.Deposit; !r.At.Before(y.askedAt) && r.Outcome == botclient.WarehouseDone {
			c.deliverOrders(now)
		}
		y.delivering, y.clanDepositing = nil, nil
		if r := st.Withdraw; r.At.Before(y.askedAt) || r.Outcome != botclient.WarehouseDone {
			// Nothing came: plan again from what the bot carries.
			c.plan(now, false)
			return
		}
		c.startMake(now)
	case craftDeposit:
		if r := st.Deposit; !r.At.Before(y.askedAt) && r.Outcome == botclient.WarehouseDone {
			c.deliverOrders(now)
		}
		y.delivering, y.clanDepositing = nil, nil
		if y.resume {
			y.resume, y.made = false, false
			y.phase, y.deadline = craftMake, now.Add(crafterPhaseTimeout)
			return
		}
		c.endCycle(now, true)
	}
}

// plan plans the cycle from the fresh warehouse list (fromWarehouse) or from the carried
// stock alone, claims the board orders it can make and publishes the bot's crafter entry,
// then withdraws or crafts. From the list it picks the gear to crystallize too
// (planCrystallize), withdrawn with the plan's materials, its crystals planned with as
// carried.
func (c *Crafting) plan(now time.Time, fromWarehouse bool) {
	y, w, board := &c.c, c.d.World, c.d.Cfg.CraftBoard
	y.orders = c.claimOrders(now)
	if fromWarehouse {
		c.planCrystallize()
	}
	in := c.input(y.orders, fromWarehouse, now)
	y.plan = craftplan.Build(in, c.d.Persona.Crafter.Plan)
	if fromWarehouse {
		// Without the list (a withdrawal that brought nothing, a mid-make replan) an
		// order whose materials still lie in the pool has no chain either: filling it
		// would spend the bot's own supplies.
		c.fillCarriedOrders(now)
	}
	if fromWarehouse && !y.plan.Exhausted {
		c.cancelUnplanned()
	}
	y.learn = slices.Clone(y.plan.Learn)
	var grades []int
	if h := c.hooks.ShotGrades; h != nil {
		grades = h(in)
	}
	board.Publish(w.Clan.ID, botclient.CrafterEntry{
		Bot: w.Self.ObjectID, Name: w.Self.Name, Recipes: in.Book, CreateItem: in.DwarvenLevel,
		ShotGrades: grades,
	})
	if fromWarehouse && (len(y.plan.Withdraw) > 0 || len(y.crystal.want) > 0) {
		rows := make([]Row, 0, len(y.plan.Withdraw)+len(y.crystal.want))
		for _, g := range y.plan.Withdraw {
			rows = append(rows, Row{TemplateID: g.ItemID, Count: g.Count})
		}
		rows = append(rows, y.crystal.rows()...)
		deposit := c.depositRows(ingredientCounts(y.plan.Keep), now)
		c.noteDelivering(deposit, now)
		y.begin(craftWithdraw, Request{Withdraw: rows, Deposit: deposit}, now)
		return
	}
	c.startMake(now)
}

// claimOrders claims (or renews) the board orders with their materials in whose product a
// recipe in the book makes, and returns the orders the bot holds a live claim on: the
// members' in posting order, then the clan leader's and GMs' (docs/crafting.md section 4).
func (c *Crafting) claimOrders(now time.Time) []botclient.CraftOrder {
	board, clan, self := c.d.Cfg.CraftBoard, c.d.World.Clan.ID, c.d.World.Self.ObjectID
	var mine, commanded []botclient.CraftOrder
	for _, o := range board.Orders(clan, now) {
		switch {
		case o.State == botclient.OrderMaterialsIn && c.canMake(o.Product), o.State == botclient.OrderClaimed && o.Crafter == self:
			if !board.Claim(clan, o.ID, self, now) {
				continue
			}
			if o.By == botclient.OrderByMember {
				mine = append(mine, o)
			} else {
				commanded = append(commanded, o)
			}
		}
	}
	return append(mine, commanded...)
}

// fillCarriedOrders fills the cycle's claimed orders the plan holds no chain for from
// products already made, for their whole count. Such a product was made before its order
// could be claimed: a chain for the clan used the materials a member deposited before
// posting the order (#577). An order whose count the bot carries, beyond what its crafted
// orders take and the plan keeps, moves to crafted, so the cycle deposits and delivers it;
// for one of the bot's own supplies (shots, potions, Scrolls of Escape) only what the
// chains for the clan made counts (clanMade): its own stay in its bag. Else an order whose
// count the clan warehouse holds free, beyond the board's reservations and the plan's
// withdrawal, is delivered from it at once: the cycle that made the shots deposited them as
// the clan's (#688). An order the plan crafts is never filled, and a partial count stays
// claimed. Only a plan from the fresh warehouse list fills: there a missing chain means
// the pool holds no materials for it.
func (c *Crafting) fillCarriedOrders(now time.Time) {
	y, board, clan, self := &c.c, c.d.Cfg.CraftBoard, c.d.World.Clan.ID, c.d.World.Self.ObjectID
	planned := make(map[int]bool)
	for _, ch := range y.plan.Chains {
		planned[ch.Order] = true
	}
	taken := ingredientCounts(y.plan.Keep)
	for _, o := range board.Orders(clan, now) {
		if o.State == botclient.OrderCrafted && o.Crafter == self {
			taken[o.Product] += o.Count
		}
	}
	for i, o := range y.orders {
		carried := view.CarriedLoose(c.d.World, o.Product) - taken[o.Product]
		if c.ownSupply(o.Product) {
			carried = min(carried, y.clanMade[o.Product])
		}
		switch {
		case planned[i]:
		case carried >= o.Count:
			if board.Crafted(clan, o.ID, self, now) {
				taken[o.Product] += o.Count
				if n := y.clanMade[o.Product] - o.Count; n > 0 {
					y.clanMade[o.Product] = n
				} else {
					delete(y.clanMade, o.Product)
				}
			}
		case c.warehouseFree(o.Product) >= o.Count:
			if !board.Crafted(clan, o.ID, self, now) {
				continue
			}
			if d, ok := board.Deliver(clan, o.ID, self, o.Count); ok {
				c.announceOrder(d, now)
			}
		}
	}
}

// warehouseFree is how many of item template the clan warehouse's last list holds beyond
// the board's reservations (members' counts, the other crafters' chains) and the cycle
// plan's withdrawal.
func (c *Crafting) warehouseFree(item int32) int64 {
	var n int64
	for _, it := range c.clan().Contents {
		if it.TemplateID == item {
			n += int64(it.Count)
		}
	}
	n -= c.d.Cfg.CraftBoard.Reserved(c.d.World.Clan.ID, c.d.World.Self.ObjectID)[item]
	return n - ingredientCounts(c.c.plan.Withdraw)[item]
}

// renewClaims renews the claims of the cycle's orders on the tick.
func (c *Crafting) renewClaims(now time.Time) {
	y := &c.c
	if y.phase == craftIdle {
		return
	}
	for _, o := range y.orders {
		c.d.Cfg.CraftBoard.Claim(c.d.World.Clan.ID, o.ID, c.d.World.Self.ObjectID, now)
	}
}

// input is the planner's input: the carried crafting stock less the products of the
// orders the bot crafted, the fresh warehouse list when fromWarehouse, the board's
// reservations and orders, the recipes and reference prices, the book and the craft
// levels; the crystals the cycle's crystallizing will give count as carried (crystalsDue).
func (c *Crafting) input(orders []botclient.CraftOrder, fromWarehouse bool, now time.Time) craftplan.Input {
	w, m, board := c.d.World, c.d.Cfg.Travel, c.d.Cfg.CraftBoard
	clan, self := w.Clan.ID, w.Self.ObjectID
	inv := view.CraftStock(w, c.d.Persona, m)
	for _, o := range board.Orders(clan, now) {
		if o.State == botclient.OrderCrafted && o.Crafter == self {
			inv[o.Product] = max(inv[o.Product]-o.Count, 0)
		}
	}
	in := craftplan.Input{
		Inventory: inv,
		Reserved:  board.Reserved(clan, self),
		Recipes:   m.Recipes(),
		Prices:    m.Prices(),
		Book:      slices.Concat(w.Recipes.Dwarven, w.Recipes.Common),
		// A skill not known has level 0: no such craft.
		DwarvenLevel: w.Skills[skillCreateItem].Level,
		CommonLevel:  w.Skills[skillCommonCraft].Level,
		DwarvenLimit: recipeBookRoom, CommonLimit: recipeBookRoom,
		MaxMP: w.Self.MaxMP,
	}
	if fromWarehouse {
		in.Warehouse = make(map[int32]int64)
		for _, it := range c.clan().Contents {
			in.Warehouse[it.TemplateID] += int64(it.Count)
		}
	}
	c.crystalsDue(inv, in.Warehouse, fromWarehouse)
	for _, o := range orders {
		in.Orders = append(in.Orders, craftplan.Order{Product: o.Product, Count: o.Count})
	}
	return in
}

// ownSupply reports whether the crafting stock leaves template t out as the bot's own
// supply: adena, every shot, its healing potions and Scrolls of Escape. A second copy of
// view's, whose own stays unexported.
func (c *Crafting) ownSupply(t int32) bool {
	_, shot := c.d.Cfg.Travel.Shots()[t]
	return shot || t == adenaID || t == scrollOfEscape ||
		slices.Contains(c.d.Persona.Shots, t) || slices.Contains(c.d.Persona.Potions, t)
}

// depositRows are the deposit rows of the crafting stock beyond keep, of the gear
// withdrawn to crystallize and left whole (crystalLeftovers), and of the products the stock
// leaves out as the bot's own supplies (shots, potions, Scrolls of Escape) that are not its
// own: its crafted orders' and what the chains for the clan made (clanMade), as many as it
// carries, by template.
func (c *Crafting) depositRows(keep map[int32]int64, now time.Time) []Row {
	w := c.d.World
	rows := c.crystalLeftovers()
	stock := view.CraftStock(w, c.d.Persona, c.d.Cfg.Travel)
	for t, n := range stock {
		if left := n - keep[t]; left > 0 {
			rows = append(rows, Row{TemplateID: t, Count: int32(min(left, int64(1<<31-1)))})
		}
	}
	ordered := make(map[int32]int64)
	for _, o := range c.d.Cfg.CraftBoard.Orders(w.Clan.ID, now) {
		if _, inStock := stock[o.Product]; o.State == botclient.OrderCrafted && o.Crafter == w.Self.ObjectID && !inStock {
			ordered[o.Product] += o.Count
		}
	}
	for t, n := range c.c.clanMade {
		ordered[t] += n
	}
	for t, n := range ordered {
		if n = min(n, view.CarriedLoose(w, t)); n > 0 {
			rows = append(rows, Row{TemplateID: t, Count: int32(min(n, int64(1<<31-1)))})
		}
	}
	slices.SortFunc(rows, func(a, b Row) int {
		return cmp.Or(cmp.Compare(a.TemplateID, b.TemplateID), cmp.Compare(a.Object, b.Object))
	})
	return rows
}

// ingredientCounts sums gs by item.
func ingredientCounts(gs []datapack.Ingredient) map[int32]int64 {
	out := make(map[int32]int64, len(gs))
	for _, g := range gs {
		out[g.ItemID] += int64(g.Count)
	}
	return out
}

// startMake starts crystallizing the withdrawn gear, then crafting the plan's first step.
func (c *Crafting) startMake(now time.Time) {
	y := &c.c
	y.phase, y.req, y.deadline = craftMake, Request{}, now.Add(crafterPhaseTimeout)
	y.chain, y.step, y.done, y.pending, y.replan = 0, 0, 0, false, false
	c.notePoolGear()
	c.advance(now)
	if _, ok := y.current(); !ok && len(c.crystalTargets()) == 0 {
		c.finish(now)
	}
}

// current is the step crafting, false once the plan is done.
func (y *cycle) current() (craftplan.Step, bool) {
	if y.chain >= len(y.plan.Chains) {
		return craftplan.Step{}, false
	}
	return y.plan.Chains[y.chain].Steps[y.step], true
}

// advance moves past finished steps and chains to the next craft: a finished chain for an
// order moves the order to crafted on the board.
func (c *Crafting) advance(now time.Time) {
	y := &c.c
	for y.chain < len(y.plan.Chains) {
		ch := y.plan.Chains[y.chain]
		if y.step < len(ch.Steps) {
			if y.done < ch.Steps[y.step].Times {
				return
			}
			y.step, y.done = y.step+1, 0
			continue
		}
		if ch.Order >= 0 && ch.Order < len(y.orders) {
			c.d.Cfg.CraftBoard.Crafted(c.d.World.Clan.ID, y.orders[ch.Order].ID, c.d.World.Self.ObjectID, now)
		}
		y.crafted = true
		y.chain, y.step, y.done = y.chain+1, 0, 0
	}
}
