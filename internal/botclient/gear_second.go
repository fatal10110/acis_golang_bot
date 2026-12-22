package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// The second armor set (#1040, part 2, docs/items.md section 6): a build
// whose best set against the reference monster (valuer) is not its best
// where monsters barely hurt it (safeValuer) owns both (rowSets): it buys
// the second once the first is owned and the adena past the gear tier's
// floor pays for it (freshPlan), never sells either (keepsForSet), wears
// the one its spot values higher (wearSet), carries the other while the
// bag stays under the half-speed band and stores it in its own warehouse
// otherwise (the half-speed stash, stashes), and fetches it back on a town
// visit when its spot would wear it (queueSetFetch).

// safeValuer is the gear model valued against the reference monster with
// no P. Atk and M. Atk: a spot whose monsters barely hurt the bot, the
// other end of the spot model (setValuer) from the reference monster. Its
// norm is the value of what the bot wears now against that target. Nil
// where the gear model is; it lasts while the gear model and its PvP side
// do.
func (b *Brain) safeValuer() *gearModel {
	v := b.valuer()
	if v == nil {
		return nil
	}
	slot := &b.gear.safeModel[b.gear.planSlot()]
	if c := *slot; c != nil && c.base == v && c.pvp == v.pvp {
		return c.v
	}
	sv := *v
	sv.target.PAtk, sv.target.MAtk = 0, 0
	sv.mobs, sv.values, sv.worn, sv.enchant, sv.funcs, sv.norm = nil, make(map[gearValueKey]float64), nil, nil, nil, 1
	now := b.rawWorn()
	if n := sv.value(b.cfg.Travel, sv.dressed(&now, true, charmodel.NoShot)); n > 0 {
		sv.norm = n
	}
	*slot = &spotModel{base: v, pvp: v.pvp, spot: -1, v: &sv}
	return &sv
}

// rowSets are the armor sets the bot's build names (#1040): the first is
// the best set against the reference monster (valuer), the second the best
// against a harmless target (safeValuer) when that is another set; n is
// how many there are, 0 when the first is no set (none, or an armor pair).
// Each is bestSet over w with its armor (shield to feet) taken off, from
// what the bot wears, carries or stores (setPool) and what merchants sell,
// so neither turns on what the bot wears now (bestSet's band) nor on its
// spot. A piece the plan neither holds nor stores is missing (to buy).
func (b *Brain) rowSets(w *Worn) (sets [2]setPlan, n int) {
	m := b.cfg.Travel
	pool := b.setPool(w)
	if m == nil || pool == nil {
		return sets, 0
	}
	bare := *w
	for s := slotShield; s <= slotFeet; s++ {
		bare[s] = Item{}
	}
	first, ok := b.bestSet(&bare, pool, b.valuer())
	if !ok || !m.IsSet(&first) {
		return sets, 0
	}
	sets[0], n = first, 1
	if sv := b.safeValuer(); sv != nil {
		if second, ok := b.bestSet(&bare, pool, sv); ok && m.IsSet(&second) && second.pieces[slotBody] != first.pieces[slotBody] {
			sets[1], n = second, 2
		}
	}
	return sets, n
}

// IsSet reports whether plan p puts on one armor set whole (a set plan of
// bestSet's, not an armor pair of pieces outside a set).
func (m *TravelMap) IsSet(p *setPlan) bool {
	set, ok := m.sets[p.pieces[slotBody]]
	if !ok {
		return false
	}
	for _, s := range setSlots {
		if set.pieces[s] != p.pieces[s] {
			return false
		}
	}
	return true
}

// setPool is shopPool with the armor the bot wears (shield to feet), so a
// plan over bare armor (rowSets) counts the worn pieces as owned.
func (b *Brain) setPool(w *Worn) map[int32]Item {
	pool := b.shopPool()
	if pool == nil {
		return nil
	}
	for s := slotShield; s <= slotFeet; s++ {
		if it := w[s]; it.ObjectID != 0 && it.TemplateID != 0 {
			pool[it.TemplateID] = it
		}
	}
	return pool
}

// storedPieces are the set pieces (TravelMap.setPieces) the bot's own
// warehouse holds as the errand last knew it (WarehouseStatus.Known), each
// one stack by template, object id the warehouse's, of a grade it wears,
// not augmented and not refused: what it may wear after a withdrawal. Nil
// while the warehouse is unknown.
func (b *Brain) storedPieces() map[int32]Item {
	st, m := &b.wh.private, b.cfg.Travel
	if !st.Known || m == nil {
		return nil
	}
	var out map[int32]Item
	for _, it := range st.Contents {
		g, ok := m.gear[it.TemplateID]
		if it.Count <= 0 || it.Augmentation != 0 || !ok || !m.setPieces[it.TemplateID] || b.gear.refused[it.TemplateID] || g.grade > b.gearGrade() {
			continue
		}
		if _, dup := out[it.TemplateID]; dup {
			continue
		}
		if out == nil {
			out = make(map[int32]Item)
		}
		out[it.TemplateID] = Item{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count, BodySlot: g.part, Enchant: it.Enchant}
	}
	return out
}

// holdsSet reports whether the bot wears or carries every piece of plan p.
func (b *Brain) holdsSet(p *setPlan, w *Worn) bool {
	for s, id := range p.pieces {
		if id != 0 && w[s].TemplateID != id && !b.carriesUnworn(id) {
			return false
		}
	}
	return true
}

// carriesUnworn reports whether the bot carries template id unworn and not
// augmented.
func (b *Brain) carriesUnworn(id int32) bool {
	for _, it := range b.world.Inventory.Items {
		if it.TemplateID == id && !it.Equipped && it.Augmentation == 0 {
			return true
		}
	}
	return false
}

// setsUnknown reports whether one of the bot's two sets (rowSets) may sit
// in its own warehouse unseen: the warehouse unknown this session (no look
// yet) while the bot holds one set whole (holdsSet) and not the other. The
// gear plan then buys neither set (freshPlan), and a town visit looks
// first (queueSetFetch), so a stored set is never bought twice.
func (b *Brain) setsUnknown(w *Worn, sets *[2]setPlan, n int) bool {
	return !b.wh.private.Known && n == 2 && b.holdsSet(&sets[0], w) != b.holdsSet(&sets[1], w)
}

// missingOf are the pieces of plan p to buy.
func missingOf(p *setPlan) []int32 {
	var out []int32
	for s, id := range p.pieces {
		if p.missing[s] {
			out = append(out, id)
		}
	}
	return out
}

// secondBuy are the pieces of the second set (rowSets) the gear plan buys
// over w (#1040), budget the adena past the gear tier's floor: all of its
// missing pieces once the first set is owned (worn, carried or stored, so
// none missing), the private warehouse is known (setsUnknown: a stored
// second set is never bought again), and budget pays for them (spend; the
// bot does not save for a second set, reaches), each worth its price in the
// grade jump's window (worthBefore). Else none.
func (b *Brain) secondBuy(w *Worn, sets *[2]setPlan, n int, budget, jump int64) []int32 {
	if n < 2 || !b.wh.private.Known || len(missingOf(&sets[0])) > 0 {
		return nil
	}
	ids := missingOf(&sets[1])
	if len(ids) == 0 || b.spend(ids) > budget || !b.worthBefore(ids, w, jump) {
		return nil
	}
	return ids
}

// spareSetPiece reports whether carried item it is a piece of the spare
// set (#1040): of the bot's two sets (rowSets), the one it carries whole
// (holdsSet) and wears no piece of. The half-speed stash deposits it
// (stashes), so the set is carried while the load stays under the
// half-speed band and stored once it does not.
func (b *Brain) spareSetPiece(it Item, w *Worn) bool {
	g, ok := b.gearItem(it.TemplateID)
	if !ok || it.Equipped || it.Augmentation != 0 || b.cfg.Travel == nil || !b.cfg.Travel.setPieces[it.TemplateID] {
		return false
	}
	sets, n := b.rowSets(w)
	if n < 2 {
		return false
	}
	s := slotOf(g.part)
	for i := range n {
		p := &sets[i]
		if !p.decides(s) || p.pieces[s] != it.TemplateID || !b.holdsSet(p, w) {
			continue
		}
		worn := false
		for t, id := range p.pieces {
			worn = worn || id != 0 && w[t].TemplateID == id
		}
		return !worn
	}
	return false
}

// setFetchRows are the withdrawal's rows of the stored pieces of the set
// the bot's spot would have it wear (#1040): bestSet over what it wears,
// from what it carries (wearPool) and the stored pieces of its two sets
// (rowSets, storedPieces), valued against its spot (setValuer) as the gear
// errand wears, when that set takes a stored piece, by object; none when
// the withdrawal would put the bot in the half-speed band (fitsUnderSlow)
// or the warehouse is unknown.
func (b *Brain) setFetchRows() []WarehouseRow {
	stored := b.storedPieces()
	if len(stored) == 0 || !b.persona.Gear.Equip {
		return nil
	}
	w := b.worn()
	sets, n := b.rowSets(&w)
	if n < 2 {
		return nil
	}
	pool := b.wearPool()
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
	p, ok := b.bestSet(&w, pool, b.setValuer())
	if !ok {
		return nil
	}
	var rows []WarehouseRow
	load := int64(b.world.Self.Load)
	for _, id := range p.pieces {
		if it, ok := from[id]; ok && id != 0 {
			rows = append(rows, WarehouseRow{TemplateID: id, Count: 1, Object: it.ObjectID})
			load += int64(b.cfg.Travel.weights[id])
		}
	}
	if !fitsUnderSlow(load, b.world.Self.MaxLoad) {
		return nil
	}
	return rows
}

// queueSetFetch queues and starts the second set's withdrawal (#1040)
// after a supply trip's arrival (gearState.fetchDue), under rule
// "warehouse", once the shop visit and the preparation gate are over, no
// request runs or is queued ahead of it (privateQueue) and an open is due:
// the stored pieces of the set the bot's spot would have it wear
// (setFetchRows), so the gear errand wears it. With the private warehouse
// unknown while a set may be stored (setsUnknown) it looks first, once an
// arrival, and withdraws after the look. Back at a spot (arrived at it, not
// only claimed), with no keeper or nothing to withdraw, nothing runs.
//
// Pacing: the errand's own (rule "warehouse"): opens MinOpenGap apart, one
// request per open, links through the bypass gate; at most a look and a
// withdrawal a town arrival.
func (b *Brain) queueSetFetch(now time.Time) {
	e, g := &b.wh, &b.gear
	if !g.fetchDue || e.running || e.queue.ahead(sourceSet) || b.shop.v.active() || b.preparing() ||
		!e.openDue(now) || now.Before(e.retryAt) {
		return
	}
	looked := g.fetchLooked
	g.fetchDue, g.fetchLooked = false, false
	if b.spot.atSpot() || b.cfg.Travel == nil || len(b.cfg.Travel.keepers) == 0 || !b.persona.Gear.Equip {
		return
	}
	req := WarehouseRequest{Anchor: b.world.Self.Position(now), Reach: b.persona.Warehouse.Reach}
	if !e.private.Known {
		w := b.worn()
		if sets, n := b.rowSets(&w); looked || !b.setsUnknown(&w, &sets, n) {
			return
		}
		req.Look = true
		if b.startPrivate(sourceSet, req, now) {
			g.fetchDue, g.fetchLooked = true, true
		}
		return
	}
	if req.Withdraw = b.setFetchRows(); len(req.Withdraw) > 0 {
		b.startPrivate(sourceSet, req, now)
	}
}
