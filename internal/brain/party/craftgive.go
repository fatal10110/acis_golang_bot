package party

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The member's hand-over of its crafting items (the row "craftgive", loot.go for what it owes and to
// whom) and the board hand-over of what a hand-over that failed left aside: the port of partyloot.go's
// rule, its trade and its keep aside. The trade's hand-over (internal/brain/trade) runs the board's
// rows; the pieces of the party's side it calls are the trade's hooks CraftHandStep, CraftTakeStep,
// CraftAsideStands, CraftAsideDone, TakesCraft and PostCraft, set from the trade's wire, which passes
// the hand-over's rows in (the trade is above the party: docs/new-brain/party-fares.md).

// CraftGiveRule is the member's hand-over of the crafting items it owes its keeper (craftOwed): it walks
// within inviteArrive of the keeper, sends a trade request and runs the trade (craftGiveStep). It holds
// the turn while it walks and while its request waits; craftGiveTries requests, or craftGiveWait, end it.
// Off: no match.
func (p *Party) CraftGiveRule(now time.Time) (Action, bool) {
	if !p.active() {
		return Action{}, false
	}
	c, w := &p.fare.loot, p.w
	if c.to == 0 {
		return Action{}, false
	}
	if !now.Before(c.until) {
		step := errand.StepWalk
		if !c.sent.IsZero() {
			step = errand.StepRequest
		}
		p.giveUp(errand.CraftGive, step, errand.ReasonTimeout)
		p.craftGiveOver("timed out", true, now)
		return Action{}, false
	}
	if len(p.craftGiveLeft()) == 0 {
		p.craftGiveOver("nothing left to hand", false, now)
		return Action{}, false
	}
	switch {
	case w.Trade.Open():
		return Action{}, w.Trade.PartnerID == c.to
	case !c.sent.IsZero():
		if now.Sub(c.sent) < tradeRequestTimeout {
			return Action{}, true
		}
		p.craftGiveFailed("no answer", errand.ReasonUnanswered, now)
		return Action{}, c.to != 0
	case w.Self.InCombat:
		return Action{}, false
	case !p.trading():
		p.giveUp(errand.CraftGive, errand.StepRequest, errand.ReasonRefused)
		p.craftGiveOver("the trade is off", true, now)
		return Action{}, false
	}
	o, to := w.Objects[c.to], c.at
	seen := o != nil && o.Kind == botclient.KindPlayer
	if seen {
		to = o.Position(now)
		if dist2(w.Self.Position(now), to) <= int64(inviteArrive)*int64(inviteArrive) {
			return botclient.TradeRequestAction(c.to), true
		}
	}
	walker := p.follow.d.Walker
	if walker == nil {
		return Action{}, false
	}
	a, st := walker.GoTo(to, inviteArrive, walk.Place, now)
	switch {
	case st == walk.Walking:
		return a, true
	case st == walk.Arrived && seen:
		return botclient.TradeRequestAction(c.to), true
	}
	why := errand.ReasonUnreachable
	if st == walk.Arrived {
		why = errand.ReasonLost
	}
	p.giveUp(errand.CraftGive, errand.StepWalk, why)
	p.craftGiveOver("the workshop out of sight", true, now)
	return Action{}, false
}

// craftGiveLeft is what the bot still owes its keeper: craftGiveOwed past what it carries.
func (p *Party) craftGiveLeft() map[int32]int32 {
	left := make(map[int32]int32)
	for t, n := range p.fare.loot.owed {
		if n = min(n, view.Carried(p.w, t)); n > 0 {
			left[t] = n
		}
	}
	return left
}

// craftGiveFailed ends a request or a trade that did not hand the items over at now, for reason: the
// next request follows while tries are left.
func (p *Party) craftGiveFailed(why string, reason errand.Reason, now time.Time) {
	c := &p.fare.loot
	c.sent = time.Time{}
	if c.tries >= craftGiveTries {
		p.giveUp(errand.CraftGive, errand.StepRequest, reason)
		p.craftGiveOver(why, true, now)
	}
}

// craftGiveOver ends the bot's hand-over for why at now; one that failed sets what it still owes aside
// for a later one (craftSetAside).
func (p *Party) craftGiveOver(why string, failed bool, now time.Time) {
	c := &p.fare.loot
	if c.to == 0 {
		return
	}
	left, log := p.craftGiveLeft(), p.side.logger()
	switch {
	case failed && c.toRecv:
		log.Info("party loot: the order's items stay for the bot's own sale", "receiver", c.to, "items", len(left))
	case failed:
		p.craftSetAside(c.to, left, now)
	case c.toRecv:
		for _, t := range slices.Sorted(maps.Keys(left)) {
			log.Info("demand: item handed", "item", t, "count", left[t], "customer", c.to, "price", 0)
		}
	}
	p.cfg.Ground.EndGive(p.w.Self.ObjectID)
	log.Info("party loot: crafting hand-over over", "workshop", c.to, "why", why)
	c.to, c.owed, c.until, c.sent, c.tries, c.toRecv = 0, nil, time.Time{}, time.Time{}, 0, false
}

// craftGiveSent records the giver's trade request to partner at now.
func (p *Party) craftGiveSent(partner int32, now time.Time) {
	if c := &p.fare.loot; c.to != 0 && c.to == partner && c.sent.IsZero() {
		c.sent = now
		c.tries++
	}
}

// CraftGiveEvent moves the giver's hand-over on with ev, before the world applies it at now (the handler
// "craftGive"): a settled trade with its keeper ends it, an unsettled one or a refusal of its request
// fails the request. Off: nothing.
func (p *Party) CraftGiveEvent(ev botclient.Event, now time.Time) {
	if !p.active() {
		return
	}
	c := &p.fare.loot
	if c.to == 0 || c.sent.IsZero() {
		return
	}
	switch e := ev.(type) {
	case botclient.SendTradeDone:
		if p.w.Trade.PartnerID != c.to {
			return
		}
		if !e.Success {
			p.craftGiveFailed("trade not settled", errand.ReasonUnsettled, now)
			return
		}
		p.craftGiveOver("handed", false, now)
	case botclient.SystemMessage:
		if !p.w.Trade.Open() && botclient.TradeRequestRefused(e.ID) {
			p.craftGiveFailed("request refused", errand.ReasonRefused, now)
		}
	}
}

// craftGiveTrade reports whether the open trade hands crafting items to a keeper, and whether the bot
// gives them.
func (p *Party) craftGiveTrade(now time.Time) (giver, ok bool) {
	partner := p.w.Trade.PartnerID
	if c := &p.fare.loot; c.to != 0 && c.to == partner {
		return true, true
	}
	return false, view.CraftGiveFrom(p.w, p.cfg, partner, now)
}

// craftGiveStep is the bot's next move in a crafting hand-over's trade. The giver adds what it owes
// (craftGiveLeft), a row an add once the last add is in, takes nothing, and confirms once its rows are
// in; the keeper offers nothing, takes crafting items only, and confirms after the giver did while they
// keep it under the half-speed band (LoadFits). Each confirms only within range. Anything else, a timeout
// or a fight cancels the trade.
func (p *Party) craftGiveStep(giver bool, now time.Time) Action {
	t, w := &p.w.Trade, p.w
	if (p.p.Trade.Timeout > 0 && now.Sub(t.At) >= p.p.Trade.Timeout) || w.Self.InCombat {
		return botclient.TradeCancelAction()
	}
	if !giver {
		if len(t.Own) > 0 {
			return botclient.TradeCancelAction()
		}
		rows := make([]botwire.BuyRow, 0, len(t.Other))
		for _, it := range t.Other {
			if !p.craftItem(it.TemplateID) && !slices.Contains(p.cfg.Ground.GivingItems(t.PartnerID, now), it.TemplateID) {
				return botclient.TradeCancelAction()
			}
			rows = append(rows, botwire.BuyRow{Item: it.TemplateID, Count: it.Count})
		}
		if t.OwnOk || t.Confirmed() || !t.OtherOk || len(t.Other) == 0 || !view.InTradeRange(w, t.PartnerID, now) {
			return Action{}
		}
		if !p.follow.d.Gear.LoadFits(rows) {
			return botclient.TradeCancelAction()
		}
		return botclient.TradeConfirmAction()
	}
	if len(t.Other) > 0 {
		return botclient.TradeCancelAction()
	}
	if t.OwnOk || t.Confirmed() {
		return Action{}
	}
	if a, ok := p.craftGiveAdd(p.craftGiveLeft()); ok {
		return a
	}
	if len(t.Own) == 0 {
		return botclient.TradeCancelAction()
	}
	if !view.InTradeRange(w, t.PartnerID, now) {
		return p.fareCloser(t.PartnerID, now)
	}
	return botclient.TradeConfirmAction()
}

// craftGiveAdd is a giver's next add of left, what it hands over by template, which it spends: none while
// its last add is not in yet, else the add of an offerable row its offer still lacks (a cancel once the
// partner confirmed: the server refuses an add then); ok false once it lacks nothing it could add.
func (p *Party) craftGiveAdd(left map[int32]int32) (Action, bool) {
	t := &p.w.Trade
	if t.Added() > len(t.Own) {
		return Action{}, true
	}
	for _, it := range t.Own {
		left[it.TemplateID] -= it.Count
	}
	for _, row := range t.Offerable {
		if n := min(left[row.TemplateID], row.Count); n > 0 && !slices.ContainsFunc(t.Own, func(o botclient.TradeItem) bool { return o.ObjectID == row.ObjectID }) {
			if t.OtherOk {
				return botclient.TradeCancelAction(), true
			}
			return botclient.AddTradeItemAction(botclient.TradeItem{ObjectID: row.ObjectID, TemplateID: row.TemplateID, Count: n, SubCategory: row.SubCategory}), true
		}
	}
	return Action{}, false
}

// craftSetAside keeps left, what a hand-over to workshop to that did not settle still owes it, aside from
// now until craftAsideWait (#1020): added to what the bot keeps aside for that workshop, in place of what
// it kept for another, whose items go back to the bot's own policy.
func (p *Party) craftSetAside(to int32, left map[int32]int32, now time.Time) {
	if len(left) == 0 {
		return
	}
	c, log := &p.fare.loot, p.side.logger()
	if c.asideTo != to {
		if c.asideTo != 0 {
			log.Info("party loot: crafting items kept for an earlier workshop released", "workshop", c.asideTo, "items", len(c.aside))
		}
		c.aside, c.asideTo = make(map[int32]int32), to
	}
	for t, n := range left {
		c.aside[t] += n
	}
	c.asideUntil, c.posts = now.Add(craftAsideWait), 0
	log.Info("party loot: crafting items kept aside for a later hand-over", "workshop", to, "items", len(c.aside))
}

// CraftAside reports whether the bot keeps template t aside for a later hand-over to a workshop (the
// warehouse's Hooks.CraftAside and the needs list's keep): no sale, stash or valuables round takes it.
// The keep is by template, so units past what it owes stay kept with them, within the keep's bounds
// (craftAsideTick). Off: false.
func (p *Party) CraftAside(t int32) bool { return p != nil && p.fare.loot.aside[t] > 0 }

// craftAsideTick bounds what the bot keeps aside at now by what it carries, and ends the keep once
// nothing is left, or, while no board hand-over of it is live, past craftAsideWait or craftAsidePosts
// posts.
func (p *Party) craftAsideTick(now time.Time) {
	c := &p.fare.loot
	if c.asideTo == 0 {
		return
	}
	for t, n := range c.aside {
		if n = min(n, view.Carried(p.w, t)); n > 0 {
			c.aside[t] = n
		} else {
			delete(c.aside, t)
		}
	}
	switch {
	case len(c.aside) == 0:
		p.craftAsideEnd("nothing left")
	case p.hooks.HandLive != nil && p.hooks.HandLive():
		// Its board hand-over is live: the board's TTLs bound it.
	case !now.Before(c.asideUntil):
		p.giveUp(errand.CraftHandover, errand.StepPost, errand.ReasonTimeout)
		p.craftAsideEnd("timed out")
	case c.posts >= craftAsidePosts:
		p.giveUp(errand.CraftHandover, errand.StepPost, errand.ReasonTries)
		p.craftAsideEnd("posts spent")
	}
}

// craftAsideEnd ends the keep for why: what is left goes back to the bot's own policy.
func (p *Party) craftAsideEnd(why string) {
	c := &p.fare.loot
	p.side.logger().Info("party loot: crafting items no longer kept aside", "workshop", c.asideTo, "why", why, "items", len(c.aside))
	c.aside, c.asideTo, c.asideUntil, c.posts = nil, 0, time.Time{}, 0
}

// CraftAsideDone takes rows, handed over by the board, off what the bot keeps aside (the trade's
// Hooks.CraftAsideDone). Off: nothing.
func (p *Party) CraftAsideDone(rows []botwire.BuyRow) {
	if !p.active() {
		return
	}
	c := &p.fare.loot
	for _, r := range rows {
		if c.aside[r.Item] -= r.Count; c.aside[r.Item] <= 0 {
			delete(c.aside, r.Item)
		}
	}
	if c.asideTo != 0 && len(c.aside) == 0 {
		p.craftAsideEnd("handed")
	}
}

// PostCraftHandover posts a board hand-over of what the bot keeps aside, price 0, naming its workshop as
// the only claimant, and returns its board id and rows: the trade's call once per town visit
// (Run.Post) with the board's town of the bot and the board's listings. It posts when the bot is in a
// town of the board where that workshop has a listing (its town spell there), within craftAsideWait and
// craftAsidePosts. The rows are what it keeps aside and carries, by template. The trade writes the id
// and the rows into its hand-over (Hooks.PostCraft). Off: not posted.
func (p *Party) PostCraftHandover(town int, listings []botclient.MarketListing, now time.Time) (id int, rows []botwire.BuyRow, posted bool) {
	if !p.active() || p.cfg.Market == nil {
		return 0, nil, false
	}
	c := &p.fare.loot
	if c.asideTo == 0 || c.posts >= craftAsidePosts || !now.Before(c.asideUntil) {
		return 0, nil, false
	}
	if !slices.ContainsFunc(listings, func(l botclient.MarketListing) bool { return l.Owner() == c.asideTo && l.Town() == town }) {
		return 0, nil, false
	}
	for _, t := range slices.Sorted(maps.Keys(c.aside)) {
		if n := min(c.aside[t], view.Carried(p.w, t)); n > 0 {
			rows = append(rows, botwire.BuyRow{Item: t, Count: n})
		}
	}
	if len(rows) == 0 {
		return 0, nil, false
	}
	c.posts++
	id = p.cfg.Market.PostCraftHandover(p.w.Self.ObjectID, c.asideTo, town, rows, now)
	p.side.logger().Info("crafting hand-over posted", "id", id, "workshop", c.asideTo, "town", town, "rows", len(rows))
	return id, rows, true
}

// CraftAsideStands reports whether the bot's crafting hand-over e still stands on its side (the trade's
// Hooks.CraftAsideStands): it names the workshop the bot keeps the items aside for, and the bot carries
// every row of its own hand-over, rows. Off: false.
func (p *Party) CraftAsideStands(e botclient.MarketHandover, rows []botwire.BuyRow) bool {
	if !p.active() {
		return false
	}
	if c := &p.fare.loot; c.asideTo == 0 || !slices.Contains(e.Crafters(), c.asideTo) {
		return false
	}
	for _, r := range rows {
		if view.Carried(p.w, r.Item) < r.Count {
			return false
		}
	}
	return true
}

// TakesCraft reports whether the workshop would claim a crafting hand-over of rows (the trade's
// Hooks.TakesCraft): crafting items only, which keep it under the half-speed band (LoadFits). Off: false.
func (p *Party) TakesCraft(rows []botwire.BuyRow) bool {
	if !p.active() {
		return false
	}
	for _, r := range rows {
		if !p.craftItem(r.Item) {
			return false
		}
	}
	return p.follow.d.Gear.LoadFits(rows)
}

// CraftHandStep is the customer's next move in a crafting hand-over's trade (the trade's
// Hooks.CraftHandStep), rows being its own hand-over's: it adds its rows (craftGiveAdd), takes nothing,
// and confirms after the workshop did, within range. Off: no move.
func (p *Party) CraftHandStep(rows []botwire.BuyRow, now time.Time) Action {
	if !p.active() {
		return Action{}
	}
	t := &p.w.Trade
	if len(t.Other) > 0 {
		return botclient.TradeCancelAction()
	}
	if t.OwnOk || t.Confirmed() {
		return Action{}
	}
	left := make(map[int32]int32, len(rows))
	for _, r := range rows {
		left[r.Item] += r.Count
	}
	if a, ok := p.craftGiveAdd(left); ok {
		return a
	}
	if len(t.Own) == 0 {
		return botclient.TradeCancelAction()
	}
	if !t.OtherOk || !view.InTradeRange(p.w, t.PartnerID, now) {
		return Action{}
	}
	return botclient.TradeConfirmAction()
}

// CraftTakeStep is the workshop's next move in a claimed crafting hand-over's trade (the trade's
// Hooks.CraftTakeStep), takes being the claim's rows: it offers nothing, takes no item or count past the
// claim's rows, and confirms once every row is in, within range, while they keep it under the half-speed
// band. Off: no move.
func (p *Party) CraftTakeStep(takes []botwire.BuyRow, now time.Time) Action {
	if !p.active() {
		return Action{}
	}
	t := &p.w.Trade
	if len(t.Own) > 0 {
		return botclient.TradeCancelAction()
	}
	need := make(map[int32]int32, len(takes))
	for _, r := range takes {
		need[r.Item] += r.Count
	}
	for _, it := range t.Other {
		if need[it.TemplateID] -= it.Count; need[it.TemplateID] < 0 {
			return botclient.TradeCancelAction()
		}
	}
	for _, n := range need {
		if n > 0 {
			return Action{}
		}
	}
	if t.OwnOk || t.Confirmed() || !view.InTradeRange(p.w, t.PartnerID, now) {
		return Action{}
	}
	if !p.follow.d.Gear.LoadFits(takes) {
		return botclient.TradeCancelAction()
	}
	return botclient.TradeConfirmAction()
}
