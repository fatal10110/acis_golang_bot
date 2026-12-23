package gear

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// fitsUnderSlow reports whether a load stays under the half-speed band.
func fitsUnderSlow(load int64, maxLoad int32) bool {
	return maxLoad <= 0 || float64(load)/float64(maxLoad) < .666
}

// Arrival is the arrival in town (facts.TownArrived): the second set's withdrawal is due
// until QueueSetFetch queues it or finds it not needed, and no look is under way. Off:
// nothing.
func (g *Gear) Arrival() {
	if g != nil {
		g.run.fetchDue, g.run.fetchLooked = true, false
	}
}

// FetchDue reports whether the second set's withdrawal is due: an arrival (Arrival) or a keeper
// with no private link (Unlinked) made it so, and QueueSetFetch has not spent it. Off: false.
func (g *Gear) FetchDue() bool { return g != nil && g.run.fetchDue }

// Unlinked is the way back of a withdrawal that ended at a keeper with no private link
// (facts.SetFetchUnlinked, the warehouse's Deps.Unlinked): the withdrawal is due again,
// no look under way, and it is queued at once for the next unmarked keeper, as the
// valuables' round does. Off: nothing.
func (g *Gear) Unlinked(now time.Time) {
	if g == nil {
		return
	}
	g.run.fetchDue, g.run.fetchLooked = true, false
	g.QueueSetFetch(now)
}

// setFetchRows are the withdrawal's rows of the stored pieces of the set the bot's spot
// would have it wear (#1040): bestSet over what it wears, from what it carries
// (wearPool) and the stored pieces of its two sets (rowSets, storedPieces), valued
// against its spot (setValuer) as the gear errand wears, when that set takes a stored
// piece, by object; none when the withdrawal would put the bot in the half-speed band
// (fitsUnderSlow) or the warehouse is unknown.
func (g *Gear) setFetchRows() []botclient.WarehouseRow {
	stored := g.storedPieces()
	if len(stored) == 0 || !g.d.Persona.Gear.Equip {
		return nil
	}
	w := g.worn()
	sets, n := g.rowSets(&w)
	if n < 2 {
		return nil
	}
	pool := g.wearPool()
	if pool == nil {
		return nil
	}
	from := make(map[int32]Item)
	for i := range n {
		for s, id := range sets[i].pieces {
			if it, ok := stored[id]; ok && id != 0 && w[s].TemplateID != id && pool[id].ObjectID == 0 {
				pool[id], from[id] = it, it
			}
		}
	}
	if len(from) == 0 {
		return nil
	}
	p, ok := g.bestSet(&w, pool, g.setValuer())
	if !ok {
		return nil
	}
	var rows []botclient.WarehouseRow
	load := int64(g.d.World.Self.Load)
	for _, id := range p.pieces {
		if it, ok := from[id]; ok && id != 0 {
			rows = append(rows, botclient.WarehouseRow{TemplateID: id, Count: 1, Object: it.ObjectID})
			load += int64(g.travel().Weights()[id])
		}
	}
	if !fitsUnderSlow(load, g.d.World.Self.MaxLoad) {
		return nil
	}
	return rows
}

// atSpot reports whether the bot farms a spot it reached: held or beside, and arrived.
func (g *Gear) atSpot() bool {
	f := g.d.Spots.Farm()
	return (f.Held || f.Beside) && f.Arrived
}

// QueueSetFetch queues and starts the second set's withdrawal (#1040) after a supply
// trip's arrival (errandState.fetchDue), under rule "warehouse", once the shop visit and
// the preparation gate are over, no request runs or is queued ahead of it and an open is
// due: the stored pieces of the set the bot's spot would have it wear (setFetchRows), so
// the gear errand wears it. With the private warehouse unknown while a set may be stored
// (setsUnknown) it looks first, once an arrival, and withdraws after the look. Back at a
// spot (arrived at it, not only claimed), with no keeper or nothing to withdraw, nothing
// runs. It is the warehouse's Hooks.QueueSetFetch, called from its rule while no request
// runs.
//
// Pacing: the warehouse's own (rule "warehouse"): opens MinOpenGap apart, one request
// per open, links through the bypass gate; at most a look and a withdrawal a town
// arrival. Off: nothing.
func (g *Gear) QueueSetFetch(now time.Time) {
	if !g.on() {
		return
	}
	run, wh := &g.run, g.d.Warehouse
	if !run.fetchDue || wh.Running() || wh.Ahead(warehouse.SourceSet) || g.d.Shop.Active() || g.d.SupplyTrip.Preparing() ||
		!wh.OpenDue(now) || now.Before(wh.RetryAt()) {
		return
	}
	looked := run.fetchLooked
	run.fetchDue, run.fetchLooked = false, false
	m := g.travel()
	if g.atSpot() || m == nil || len(m.Keepers()) == 0 || !g.d.Persona.Gear.Equip {
		return
	}
	req := warehouse.Request{Anchor: g.d.World.Self.Position(now), Reach: g.d.Persona.Warehouse.Reach}
	if !g.warehouse().Known {
		w := g.worn()
		if sets, n := g.rowSets(&w); looked || !g.setsUnknown(&w, &sets, n) {
			return
		}
		req.Look = true
		if wh.StartPrivate(warehouse.SourceSet, req, now) {
			run.fetchDue, run.fetchLooked = true, true
		}
		return
	}
	if req.Withdraw = g.setFetchRows(); len(req.Withdraw) > 0 {
		wh.StartPrivate(warehouse.SourceSet, req, now)
	}
}
