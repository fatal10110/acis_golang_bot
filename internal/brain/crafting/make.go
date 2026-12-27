package crafting

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// next is the cycle's next craft: the crystallizing of the withdrawn gear first
// (crystallizeNext); after the answer to the last craft, or its timeout; the weight guard's
// deposit first when the bot carries 50 % or more of its limit, or when the craft could take
// it to the limit (overloads), and with nothing to deposit then a breaker trip; a rest first
// when its MP is short of the recipe's cost; and at least botclient.CraftGap plus jitter
// after the last craft.
func (c *Crafting) next(now time.Time) (Action, bool) {
	y, p, s := &c.c, &c.d.Persona.Crafter, &c.d.World.Self
	recipes := c.d.Cfg.Travel.Recipes()
	if y.pending {
		if now.Before(y.sentAt.Add(craftReplyTimeout)) {
			return Action{}, true
		}
		y.pending = false
		if y.timeouts++; y.timeouts >= p.TimeoutStreak {
			c.trip(now)
			return Action{}, true
		}
	}
	if a, ok := c.crystallizeNext(now); ok {
		return a, true
	}
	if y.replan {
		y.replan = false
		if y.own {
			if h := c.hooks.OwnReplan; h != nil {
				h(now)
			}
		} else {
			c.plan(now, false)
		}
		if y.phase != craftMake {
			return Action{}, true
		}
	}
	step, ok := y.current()
	if !ok {
		c.finish(now)
		return Action{}, true
	}
	if y.made && s.MaxLoad > 0 && int64(s.Load)*100 >= int64(s.MaxLoad)*crafterWeightPercent {
		if y.own {
			// The workshop's products stay carried for its sessions: the step ends.
			c.finish(now)
			return Action{}, true
		}
		if rows := c.depositRows(y.remainingNeeds(recipes), now); len(rows) > 0 {
			y.resume = true
			c.beginDeposit(rows, now)
			return Action{}, true
		}
	}
	r := recipes[step.Recipe]
	if c.overloads(r) {
		if y.own {
			c.finish(now)
			return Action{}, true
		}
		if rows := c.depositRows(y.remainingNeeds(recipes), now); len(rows) > 0 {
			y.resume = true
			c.beginDeposit(rows, now)
			return Action{}, true
		}
		c.trip(now)
		return Action{}, true
	}
	if s.MP < r.MPCost {
		// Rule "rest" sits until StandMP from the next decision.
		if c.d.Keep != nil {
			c.d.Keep()
		}
		return Action{}, true
	}
	if now.Before(y.nextAt) {
		return Action{}, true
	}
	return craftAction(step.Recipe), true
}

// overloads reports whether a successful craft of r could take the load to the weight
// limit, from which the bot cannot move (#488): the server's craft never checks weight
// (craft/craft.go). The product weighs its yield times its template's weight (the travel
// map's weights), less the materials the craft uses; a product the loaded table lacks
// weighs an unknown amount and always could. With no weights or no limit known it reports
// false.
func (c *Crafting) overloads(r datapack.Recipe) bool {
	s, t := &c.d.World.Self, c.d.Cfg.Travel
	if s.MaxLoad <= 0 || t == nil || len(t.Weights()) == 0 {
		return false
	}
	weights := t.Weights()
	unit, ok := weights[r.Product.ItemID]
	if !ok {
		return true
	}
	net := int64(unit) * int64(max(r.Product.Count, 1))
	for _, g := range r.Materials {
		net -= int64(weights[g.ItemID]) * int64(g.Count)
	}
	return int64(s.Load)+net >= int64(s.MaxLoad)
}

// remainingNeeds are the materials the plan's crafts left to go use, by item, from
// recipes: what the weight guard keeps.
func (y *cycle) remainingNeeds(recipes map[int32]datapack.Recipe) map[int32]int64 {
	needs := make(map[int32]int64)
	for i := y.chain; i < len(y.plan.Chains); i++ {
		for j, st := range y.plan.Chains[i].Steps {
			times := st.Times
			switch {
			case i == y.chain && j < y.step:
				continue
			case i == y.chain && j == y.step:
				times -= y.done
			}
			if r, ok := recipes[st.Recipe]; ok && times > 0 {
				for _, g := range r.Materials {
					needs[g.ItemID] += int64(g.Count) * times
				}
			}
		}
	}
	return needs
}

// CraftSent records a frame that went out at now (the kernel's send hook "craftSent", for
// every kind): a craft, and the board's warehouse lease renewed on every action the
// withdrawal's errand sends. Off: nothing.
func (c *Crafting) CraftSent(a Action, now time.Time) {
	if !c.makes() {
		return
	}
	y, w := &c.c, c.d.World
	if y.phase == craftWithdraw && c.running() {
		c.d.Cfg.CraftBoard.TakeLease(w.Clan.ID, w.Self.ObjectID, now)
	}
	if a.Kind() == botclient.ActCrystallize && y.phase == craftMake {
		c.crystallizeSent(a, now)
		return
	}
	if a.Kind() != botclient.ActCraft || y.phase != craftMake {
		return
	}
	y.pending, y.sentAt, y.failure = true, now, botclient.CraftFailNone
	y.nextAt = now.Add(c.between(botclient.CraftGap, botclient.CraftGap+craftJitter))
}

// CraftMessage moves the craft under way on with the server's system message ahead of its
// answer (the handler "craft" of SystemMessage): a failure's reason, or the combat refusal,
// which comes alone. Off: nothing.
func (c *Crafting) CraftMessage(m botclient.SystemMessage, now time.Time) {
	if !c.makes() || !c.c.pending {
		return
	}
	y := &c.c
	switch f := craftFailure(m.ID); f {
	case botclient.CraftFailNone:
	case botclient.CraftInCombat:
		y.pending, y.timeouts = false, 0
		c.failed(now)
	default:
		if y.failure == botclient.CraftFailNone {
			y.failure = f
		}
	}
}

// CraftMade moves the craft under way on with its RecipeItemMakeInfo (the handler "craft"
// of RecipeItemMakeInfo). Off: nothing.
func (c *Crafting) CraftMade(m botclient.RecipeItemMakeInfo, now time.Time) {
	if !c.makes() || !c.c.pending {
		return
	}
	y := &c.c
	step, ok := y.current()
	if !ok || m.RecipeID != step.Recipe {
		return
	}
	y.pending, y.timeouts = false, 0
	switch {
	case m.Status == botclient.RecipeMadeSuccess, y.failure == botclient.CraftMixingFailed:
		c.logOwnMade(step, m.Status == botclient.RecipeMadeSuccess)
		// A failed roll spent the materials as a success does.
		if m.Status == botclient.RecipeMadeSuccess {
			c.noteClanMade(step)
		}
		y.fails, y.made = 0, true
		y.done++
		c.advance(now)
		// The workshop plans again from what a failed roll left: the chain's next step
		// would miss its product.
		y.replan = y.replan || y.own && m.Status != botclient.RecipeMadeSuccess
	case y.failure == botclient.CraftNotEnoughMP:
		if c.d.Keep != nil {
			c.d.Keep()
		}
		c.failed(now)
	case y.failure == botclient.CraftMissingMaterial:
		y.replan = true
		c.failed(now)
	default:
		c.failed(now)
	}
}

// logOwnMade logs the result of a craft of the workshop's own cycle that makes a graded piece
// (#1614): one line a success and one a failed roll, so a run's log counts the finished gear. A
// refusal (MP, a missing material, combat) is no craft, an ungraded product no gear, and a clan
// craft not the workshop's own.
func (c *Crafting) logOwnMade(step craftplan.Step, made bool) {
	t := c.d.Cfg.Travel
	r, ok := t.Recipes()[step.Recipe]
	if !c.c.own || !ok || c.d.Log == nil {
		return
	}
	if g, ok := t.Gear()[r.Product.ItemID]; !ok || g.Grade() <= 0 {
		return
	}
	result := "failed"
	if made {
		result = "made"
	}
	c.d.Log.Info("workshop craft", "product", r.Product.ItemID, "recipe", r.ID, "result", result)
}

// noteClanMade counts what a successful craft of step made for the clan: the product of a
// chain for the clan's top step that the crafting stock leaves out as an own supply
// (ownSupply), its yield (#688).
func (c *Crafting) noteClanMade(step craftplan.Step) {
	y := &c.c
	ch := y.plan.Chains[y.chain]
	r, ok := c.d.Cfg.Travel.Recipes()[step.Recipe]
	if y.own || ch.Order >= 0 || !ok || r.Product.ItemID != ch.Product || !c.ownSupply(ch.Product) {
		return
	}
	if y.clanMade == nil {
		y.clanMade = make(map[int32]int64)
	}
	y.clanMade[ch.Product] += int64(max(r.Product.Count, 1))
}

// failed counts a craft result that is neither a success nor a failed roll: FailStreak of
// them in a row stop the cycle.
func (c *Crafting) failed(now time.Time) {
	y := &c.c
	if y.fails++; y.fails >= c.d.Persona.Crafter.FailStreak {
		c.trip(now)
	}
}

// trip stops the cycle on a breaker: it deposits, the gear left to crystallize among it,
// then holds the next check for BreakerHold. The Bot keeps the hold from now on: the cycle
// ends only once the deposit lands, and a session lost before then must not drop the hold
// (#233); endCycle replaces it with the cycle's final end.
func (c *Crafting) trip(now time.Time) {
	y := &c.c
	if y.own {
		if h := c.hooks.OwnTrip; h != nil {
			h(now)
		}
		return
	}
	y.tripped, y.crystal.stopped = true, true
	if l := c.d.Cfg.Link(); l != nil {
		hold := max(c.d.Persona.Crafter.BreakerHold, openGap)
		l.SetCrafter(botclient.NewCraftEnded(botclient.CraftCycleEnd{At: now, Outcome: botclient.CraftCycleTripped}, now.Add(hold)))
	}
	c.finish(now)
}

// finish deposits at the end of the cycle what the next plan does not need: the products,
// the crafted orders' among them, and the leftovers. The next plan is the planner's on the
// warehouse as the errand last knew it, so what it would withdraw again stays carried.
func (c *Crafting) finish(now time.Time) {
	y := &c.c
	if y.own {
		if h := c.hooks.OwnEnd; h != nil {
			h()
		}
		return
	}
	y.pending, y.replan = false, false
	next := craftplan.Build(c.input(nil, c.clan().Known, now), c.d.Persona.Crafter.Plan)
	rows := c.depositRows(ingredientCounts(next.Keep), now)
	if len(rows) == 0 {
		c.endCycle(now, true)
		return
	}
	y.resume = false
	c.beginDeposit(rows, now)
}

// beginDeposit starts the deposit of rows, noting the products of the crafted orders it
// carries for their delivery.
func (c *Crafting) beginDeposit(rows []Row, now time.Time) {
	c.noteDelivering(rows, now)
	c.c.begin(craftDeposit, Request{Deposit: rows}, now)
}

// noteDelivering notes the products of the bot's crafted orders that the deposit of rows
// carries, by order, for deliverOrders once it lands, and what it carries beyond them of
// the products the chains for the clan made (clanDepositing).
func (c *Crafting) noteDelivering(rows []Row, now time.Time) {
	y, w := &c.c, c.d.World
	y.delivering, y.clanDepositing = nil, nil
	carried := make(map[int32]int64)
	for _, r := range rows {
		carried[r.TemplateID] += int64(r.Count)
	}
	for _, o := range c.d.Cfg.CraftBoard.Orders(w.Clan.ID, now) {
		if o.State != botclient.OrderCrafted || o.Crafter != w.Self.ObjectID || carried[o.Product] <= 0 {
			continue
		}
		n := min(carried[o.Product], o.Count)
		carried[o.Product] -= n
		if y.delivering == nil {
			y.delivering = make(map[botclient.OrderID]int64)
		}
		y.delivering[o.ID] = n
	}
	for t, n := range y.clanMade {
		if n = min(n, carried[t]); n > 0 {
			if y.clanDepositing == nil {
				y.clanDepositing = make(map[int32]int64)
			}
			y.clanDepositing[t] = n
		}
	}
}

// deliverOrders closes the crafted orders the deposit carried at now and announces the GM
// orders among them, and takes what it carried of the clan's products off clanMade.
func (c *Crafting) deliverOrders(now time.Time) {
	y, w := &c.c, c.d.World
	for t, n := range y.clanDepositing {
		if y.clanMade[t] -= n; y.clanMade[t] <= 0 {
			delete(y.clanMade, t)
		}
	}
	for id, n := range y.delivering {
		if o, ok := c.d.Cfg.CraftBoard.Deliver(w.Clan.ID, id, w.Self.ObjectID, n); ok {
			c.announceOrder(o, now)
		}
	}
}

// endCycle ends the cycle and sets the next check: CheckEvery after a cycle that crafted or
// failed, ReturnEvery after one with nothing to craft (the bot farms meanwhile),
// BreakerHold at least after a breaker tripped, plus up to CheckJitter; never under
// MinOpenGap.
func (c *Crafting) endCycle(now time.Time, ok bool) {
	y, p, w := &c.c, &c.d.Persona.Crafter, c.d.World
	c.d.Cfg.CraftBoard.ReleaseLease(w.Clan.ID, w.Self.ObjectID)
	wait := p.CheckEvery
	if ok && !y.crafted && len(y.plan.Learn) == 0 && p.ReturnEvery > 0 {
		wait = p.ReturnEvery
	}
	if y.tripped {
		wait = max(wait, p.BreakerHold)
	}
	wait = max(wait, openGap)
	if p.CheckJitter > 0 {
		wait += c.between(0, p.CheckJitter)
	}
	y.noteEnd(now, now.Add(wait), ok)
	c.notePoolGear()
	*y = cycle{nextCheck: now.Add(wait), bookAt: y.bookAt, learn: y.learn, ended: y.ended, clanMade: c.clanCarried()}
	if l := c.d.Cfg.Link(); l != nil {
		l.SetCrafter(y.ended)
	}
}

// clanCarried is clanMade cut to what the bot carries, for the next cycle: a failed deposit
// left it carried (#688).
func (c *Crafting) clanCarried() map[int32]int64 {
	var out map[int32]int64
	for t, n := range c.c.clanMade {
		if n = min(n, view.CarriedLoose(c.d.World, t)); n > 0 {
			if out == nil {
				out = make(map[int32]int64)
			}
			out[t] = n
		}
	}
	return out
}

// learnScroll takes the first recipe scroll of the plan's to learn that the bot carries, 0
// for none (rule "recipe"); one still to withdraw waits.
func (c *Crafting) learnScroll() int32 {
	y := &c.c
	for i, s := range y.learn {
		if _, ok := c.d.World.Inventory.ByTemplate(s); ok {
			y.learn = slices.Delete(y.learn, i, i+1)
			return s
		}
	}
	return 0
}
