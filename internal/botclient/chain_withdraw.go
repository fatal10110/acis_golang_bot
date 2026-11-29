package botclient

import (
	"maps"
	"time"
)

// queueChain queues and starts the customer chain's private withdrawal
// (docs/crafter-market.md 7.3, #818) after a supply trip's arrival (due),
// under rule "warehouse", once the shop visit and the preparation gate are
// over, no request runs or is queued ahead of the chain's (privateQueue)
// and an open is due: the stored materials of the chain's next steps
// (chainWithdraw), so the bot carries them to the workshop and orders them.
// A recipe project's chain is the project's to withdraw (queueProject).
// Back at a spot (arrived at it, not only claimed), with no chain, no
// keeper or nothing to withdraw, nothing runs.
//
// Pacing: the errand's own (rule "warehouse"): opens MinOpenGap apart, one
// request per open, links through the bypass gate; a visit's request is
// one, and one more after the workshop visit per step a withdrawal by steps
// left (more, endOrders).
func (b *Brain) queueChain(now time.Time) {
	e, c := &b.wh, &b.chain
	if !c.due || e.running || e.queue.ahead(sourceChain) || b.shop.v.active() || b.preparing() ||
		!e.openDue(now) || now.Before(e.retryAt) {
		return
	}
	c.due = false
	if c.recipe == 0 || b.projectChain() || b.spot.atSpot() || len(b.cfg.Travel.keepers) == 0 {
		return
	}
	req := WarehouseRequest{Anchor: b.world.Self.Position(now), Reach: b.persona.Warehouse.Reach}
	if req.Withdraw = b.chainWithdraw(now); len(req.Withdraw) == 0 {
		return
	}
	b.startPrivate(sourceChain, req, now)
}

// projectChain reports whether the chain is the open recipe project's
// (planChain).
func (b *Brain) projectChain() bool {
	return b.projectsOn() && b.cfg.projects.open.Recipe != 0 && b.chain.recipe == b.cfg.projects.open.Recipe
}

// chainWithdraw is what the chain's next steps take from the private
// warehouse, planned at the first known workshop listing its recipe and
// capable of it over the bot's inventory and private stock (chainNeed):
// each step's share (stepShares), bottom-up, a stack's count split where
// the steps need less, so a surplus stays stored, in object order. It takes
// the longest run of steps the stock covers in full (a step short of a
// lack stops it), whose fees the adena past the reserve pays (orderStep)
// and whose materials keep the bot out of the half-speed band within
// warehouseMaxRows rows; the band stopping it sets more. Never more than
// those steps use; none while the private warehouse is unknown.
func (b *Brain) chainWithdraw(now time.Time) []WarehouseRow {
	c := &b.chain
	c.more = false
	inv, stock := b.chainStock()
	if stock == nil {
		return nil
	}
	for _, w := range b.knownWorkshops(now) {
		if !w.lists(c.recipe) {
			continue
		}
		need, ok := b.chainNeed(w, c.recipe, inv, stock)
		if !ok {
			continue
		}
		stored, fees := b.storedOf(c.keep), int64(b.carried(adenaID))-b.reserve()
		want := make(map[int32]int64)
		var rows []WarehouseRow
		for i, sh := range b.stepShares(need, inv) {
			st := need.Steps[i]
			fee := int64(w.fees[st.Recipe]) * st.Times
			if sh.short || fee > fees {
				break
			}
			next := maps.Clone(want)
			for id, n := range sh.take {
				next[id] += n
			}
			got, fits := b.withdrawRows(stored, next, false)
			if !fits {
				c.more = true
				break
			}
			fees -= fee
			want, rows = next, got
		}
		return rows
	}
	return nil
}
