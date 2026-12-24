package market

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// QueueChain queues and starts the customer chain's private withdrawal
// (docs/crafter-market.md 7.3, #818) after a supply trip's arrival (due), under rule
// "warehouse", once the shop visit and the preparation gate are over, no request runs or
// is queued ahead of the chain's and an open is due: the stored materials of the chain's
// next steps (chainWithdraw), so the bot carries them to the workshop and orders them. A
// recipe project's chain is the project's to withdraw. Back at a spot (arrived at it, not
// only claimed), with no chain, no keeper or nothing to withdraw, nothing runs. It is the
// warehouse's Hooks.QueueChain.
//
// Pacing: the errand's own (rule "warehouse"): opens MinOpenGap apart, one request per
// open, links through the bypass gate; a visit's request is one, and one more after the
// workshop visit per step a withdrawal by steps left (more, endOrders). Off: nothing.
func (m *Market) QueueChain(now time.Time) {
	if !m.on() || m.travel() == nil {
		return
	}
	w, c := m.d.Warehouse, &m.chain
	if !c.due || w.Running() || w.Ahead(warehouse.SourceChain) || m.d.Shop.Active() || m.d.SupplyTrip.Preparing() ||
		!w.OpenDue(now) || now.Before(w.RetryAt()) {
		return
	}
	c.due = false
	if c.recipe == 0 || m.projectChain() || m.atSpot() || len(m.travel().Keepers()) == 0 {
		return
	}
	req := Request{Anchor: m.d.World.Self.Position(now), Reach: m.d.Persona.Warehouse.Reach}
	if req.Withdraw = m.chainWithdraw(now); len(req.Withdraw) == 0 {
		return
	}
	w.StartPrivate(warehouse.SourceChain, req, now)
}

// Unlinked is the way back after a keeper whose pages link no private warehouse (a
// freightman) ended a chain request: the visit goes to the next unmarked keeper at once
// (the derived ChainUnlinked, the present warehouse step). Off: nothing.
func (m *Market) Unlinked(now time.Time) {
	if m == nil {
		return
	}
	m.chain.due = true
	m.QueueChain(now)
}

// atSpot reports whether the bot farms a spot it reached: held or beside, and arrived.
func (m *Market) atSpot() bool {
	f := m.d.Spots.Farm()
	return (f.Held || f.Beside) && f.Arrived
}

// chainPending reports whether the chain's withdrawal (QueueChain) is to come or under
// way, so the workshop visit waits for it (startOrder) and orders the withdrawn steps too:
// its request queued or running, or due with materials the chain keeps stored, a keeper to
// go to, the warehouse not held (RetryAt) and the chain not a project's. The next open
// consumes a due withdrawal (QueueChain), one yielding nothing included, so a pending one
// holds orders no longer than that.
func (m *Market) chainPending(now time.Time) bool {
	w, c := m.d.Warehouse, &m.chain
	if w.Running() && w.From() == warehouse.SourceChain || w.Queued(warehouse.SourceChain) {
		return true
	}
	return c.due && c.recipe != 0 && !m.projectChain() && !m.atSpot() && len(m.travel().Keepers()) > 0 &&
		!now.Before(w.RetryAt()) && len(m.StoredOf(c.keep)) > 0
}

// projectChain reports whether the chain is the open recipe project's (planChain), while the
// option is on.
func (m *Market) projectChain() bool {
	recipe, _ := m.project()
	return m.d.Hooks.ProjectOn != nil && m.d.Hooks.ProjectOn() && recipe != 0 && m.chain.recipe == recipe
}

// StoredOf are the private warehouse's rows of the templates keep holds, as the bot knows
// it, by warehouse object; none while it is unknown. The project reads it too. Off: none.
func (m *Market) StoredOf(keep map[int32]bool) []botclient.WarehouseRow {
	if !m.on() {
		return nil
	}
	st := m.d.Warehouse.Private()
	if !st.Known {
		return nil
	}
	var rows []botclient.WarehouseRow
	for _, it := range st.Contents {
		if it.Count > 0 && keep[it.TemplateID] {
			rows = append(rows, botclient.WarehouseRow{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
		}
	}
	slices.SortFunc(rows, func(a, c botclient.WarehouseRow) int { return cmp.Compare(a.Object, c.Object) })
	return rows
}

// StepShare is a chain step's share of what the chain takes from the private warehouse
// (Take), and Short when the inventory, the earlier steps' products and Take do not cover
// its materials (a lack of the plan).
type StepShare struct {
	Take  map[int32]int64
	Short bool
}

// StepShares are need's steps' shares, bottom-up, of what the chain takes from the private
// warehouse: need's Takes less what inventory inv covers, the carried stock and the earlier
// steps' products used first. Adena is no step's share (D19). The project's chain uses it
// too. Off: none.
func (m *Market) StepShares(need craftplan.Need, inv map[int32]int64) []StepShare {
	if !m.on() || m.travel() == nil {
		return nil
	}
	left := make(map[int32]int64)
	for _, t := range need.Takes {
		left[t.ItemID] += max(int64(t.Count)-inv[t.ItemID], 0)
	}
	recipes, have := m.travel().Recipes(), maps.Clone(inv)
	if have == nil {
		have = make(map[int32]int64)
	}
	steps := make([]StepShare, 0, len(need.Steps))
	for _, st := range need.Steps {
		r := recipes[st.Recipe]
		sh := StepShare{Take: make(map[int32]int64)}
		for _, g := range r.Materials {
			n := int64(g.Count) * st.Times
			use := min(n, have[g.ItemID])
			have[g.ItemID] -= use
			t := max(min(n-use, left[g.ItemID]), 0)
			if t > 0 {
				left[g.ItemID] -= t
				sh.Take[g.ItemID] += t
			}
			if g.ItemID != adenaID && use+t < n {
				sh.Short = true
			}
		}
		have[r.Product.ItemID] += int64(max(r.Product.Count, 1)) * st.Times
		steps = append(steps, sh)
	}
	return steps
}

// chainWithdraw is what the chain's next steps take from the private warehouse, planned at
// the first known workshop listing its recipe and capable of it over the bot's inventory
// and private stock (chainNeed): each step's share (StepShares), bottom-up, a stack's count
// split where the steps need less, so a surplus stays stored, in object order. It takes the
// longest run of steps the stock covers in full (a step short of a lack stops it), whose
// fees the adena past the reserve pays (orderStep) and whose materials keep the bot out of
// the half-speed band within the warehouse's row limit (view.WithdrawRows); the band
// stopping it sets more. Never more than those steps use; none while the private warehouse
// is unknown.
func (m *Market) chainWithdraw(now time.Time) []botclient.WarehouseRow {
	c := &m.chain
	c.more = false
	inv, stock := m.chainStock()
	if stock == nil {
		return nil
	}
	for _, w := range m.knownWorkshops(now) {
		if !w.Lists(c.recipe) {
			continue
		}
		need, ok := m.chainNeed(w, c.recipe, inv, stock)
		if !ok {
			continue
		}
		stored, fees := m.StoredOf(c.keep), int64(m.carried(adenaID))-m.reserve()
		want := make(map[int32]int64)
		var rows []botclient.WarehouseRow
		for i, sh := range m.StepShares(need, inv) {
			st := need.Steps[i]
			fee := int64(w.Fees[st.Recipe]) * st.Times
			if sh.Short || fee > fees {
				break
			}
			next := maps.Clone(want)
			for id, n := range sh.Take {
				next[id] += n
			}
			got, fits := view.WithdrawRows(m.d.World, m.travel(), stored, next, false)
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
