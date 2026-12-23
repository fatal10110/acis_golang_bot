package gear

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// The second armor set (#1040, part 2, docs/items.md section 6): a build whose best set
// against the reference monster (valuer) is not its best where monsters barely hurt it
// (safeValuer) owns both (rowSets): it buys the second once the first is owned and the
// adena past the gear tier's floor pays for it (freshPlan), never sells either
// (KeepsForSet), wears the one its spot values higher (wearSet), carries the other while
// the bag stays under the half-speed band and stores it in its own warehouse otherwise
// (the half-speed stash), and fetches it back on a town visit when its spot would wear
// it (the errand's setFetchRows and queueSetFetch, which are the gear errand's).

// safeValuer is the gear model valued against the reference monster with no P. Atk and
// M. Atk: a spot whose monsters barely hurt the bot, the other end of the spot model
// (setValuer) from the reference monster. Its norm is the value of what the bot wears
// now against that target. Nil where the gear model is; it lasts while the gear model
// and its PvP side do.
func (g *Gear) safeValuer() *gearModel {
	v := g.valuer()
	if v == nil {
		return nil
	}
	slot := &g.safeModel[g.planSlot()]
	if c := *slot; c != nil && c.base == v && c.pvp == v.pvp {
		return c.v
	}
	sv := *v
	sv.target.PAtk, sv.target.MAtk = 0, 0
	sv.mobs, sv.values, sv.worn, sv.enchant, sv.funcs, sv.norm = nil, make(map[valueKey]float64), nil, nil, nil, 1
	now := g.rawWorn()
	if n := sv.value(g.travel(), sv.dressed(&now, true, charmodel.NoShot)); n > 0 {
		sv.norm = n
	}
	*slot = &spotModel{base: v, pvp: v.pvp, spot: -1, v: &sv}
	return &sv
}

// planSlot is the index of what the gear errand keeps apart for the grade ahead
// (ahead): 1 while it plans there, else 0.
func (g *Gear) planSlot() int {
	if g.ahead {
		return 1
	}
	return 0
}

// rowSets are the armor sets the bot's build names (#1040): the first is the best set
// against the reference monster (valuer), the second the best against a harmless target
// (safeValuer) when that is another set; n is how many there are, 0 when the first is no
// set (none, or an armor pair). Each is bestSet over w with its armor (shield to feet)
// taken off, from what the bot wears, carries or stores (setPool) and what merchants
// sell, so neither turns on what the bot wears now (bestSet's band) nor on its spot. A
// piece the plan neither holds nor stores is missing (to buy).
func (g *Gear) rowSets(w *Worn) (sets [2]setPlan, n int) {
	pool := g.setPool(w)
	if g.travel() == nil || pool == nil {
		return sets, 0
	}
	bare := *w
	for s := slotShield; s <= slotFeet; s++ {
		bare[s] = Item{}
	}
	first, ok := g.bestSet(&bare, pool, g.valuer())
	if !ok || !g.isSet(&first) {
		return sets, 0
	}
	sets[0], n = first, 1
	if sv := g.safeValuer(); sv != nil {
		if second, ok := g.bestSet(&bare, pool, sv); ok && g.isSet(&second) && second.pieces[slotBody] != first.pieces[slotBody] {
			sets[1], n = second, 2
		}
	}
	return sets, n
}

// isSet reports whether plan p puts on one armor set whole (a set plan of bestSet's,
// not an armor pair of pieces outside a set).
func (g *Gear) isSet(p *setPlan) bool {
	set, ok := g.setOf(p.pieces[slotBody])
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

// setPool is shopPool with the armor the bot wears (shield to feet), so a plan over
// bare armor (rowSets) counts the worn pieces as owned.
func (g *Gear) setPool(w *Worn) map[int32]Item {
	pool := g.shopPool()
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

// warehouse is the bot's own warehouse as the errand last knew it (Hooks.Warehouse):
// the zero status, unknown, without the hook.
func (g *Gear) warehouse() botclient.WarehouseStatus {
	if g.d.Hooks.Warehouse == nil {
		return botclient.WarehouseStatus{}
	}
	return g.d.Hooks.Warehouse()
}

// storedPieces are the set pieces (TravelMap.ArmorSetPieces) the bot's own warehouse
// holds as the errand last knew it (WarehouseStatus.Known), each one stack by template,
// object id the warehouse's, of a grade it wears, not augmented and not refused: what it
// may wear after a withdrawal. Nil while the warehouse is unknown.
func (g *Gear) storedPieces() map[int32]Item {
	st, m := g.warehouse(), g.travel()
	if !st.Known || m == nil {
		return nil
	}
	var out map[int32]Item
	for _, it := range st.Contents {
		gi, ok := m.Gear()[it.TemplateID]
		if it.Count <= 0 || it.Augmentation != 0 || !ok || !m.ArmorSetPieces()[it.TemplateID] || g.refused[it.TemplateID] || gi.Grade() > g.grade() {
			continue
		}
		if _, dup := out[it.TemplateID]; dup {
			continue
		}
		if out == nil {
			out = make(map[int32]Item)
		}
		out[it.TemplateID] = Item{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count, BodySlot: gi.Part(), Enchant: it.Enchant}
	}
	return out
}

// holdsSet reports whether the bot wears or carries every piece of plan p.
func (g *Gear) holdsSet(p *setPlan, w *Worn) bool {
	for s, id := range p.pieces {
		if id != 0 && w[s].TemplateID != id && !g.carriesUnworn(id) {
			return false
		}
	}
	return true
}

// carriesUnworn reports whether the bot carries template id unworn and not augmented.
func (g *Gear) carriesUnworn(id int32) bool {
	for _, it := range g.d.World.Inventory.Items {
		if it.TemplateID == id && !it.Equipped && it.Augmentation == 0 {
			return true
		}
	}
	return false
}

// setsUnknown reports whether one of the bot's two sets (rowSets) may sit in its own
// warehouse unseen: the warehouse unknown this session (no look yet) while the bot
// holds one set whole (holdsSet) and not the other. The gear plan then buys neither set
// (freshPlan), and a town visit looks first (the errand's queueSetFetch), so a stored
// set is never bought twice.
func (g *Gear) setsUnknown(w *Worn, sets *[2]setPlan, n int) bool {
	return !g.warehouse().Known && n == 2 && g.holdsSet(&sets[0], w) != g.holdsSet(&sets[1], w)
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

// secondBuy are the pieces of the second set (rowSets) the gear plan buys over w
// (#1040), budget the adena past the gear tier's floor: all of its missing pieces once
// the first set is owned (worn, carried or stored, so none missing), the private
// warehouse is known (setsUnknown: a stored second set is never bought again), and
// budget pays for them (spend; the bot does not save for a second set, reaches), each
// worth its price in the grade jump's window (worthBefore). Else none.
func (g *Gear) secondBuy(w *Worn, sets *[2]setPlan, n int, budget, jump int64) []int32 {
	if n < 2 || !g.warehouse().Known || len(missingOf(&sets[0])) > 0 {
		return nil
	}
	ids := missingOf(&sets[1])
	if len(ids) == 0 || g.spend(ids) > budget || !g.worthBefore(ids, w, jump) {
		return nil
	}
	return ids
}

// SpareSetPiece reports whether carried item it is a piece of the spare set (#1040): of
// the bot's two sets (rowSets), the one it carries whole (holdsSet) and wears no piece
// of. The half-speed stash deposits it, so the set is carried while the load stays under
// the half-speed band and stored once it does not. Off: false.
func (g *Gear) SpareSetPiece(it Item) bool {
	if !g.on() {
		return false
	}
	w := g.worn()
	return g.spareSetPiece(it, &w)
}

func (g *Gear) spareSetPiece(it Item, w *Worn) bool {
	gi, ok := g.gearItem(it.TemplateID)
	if !ok || it.Equipped || it.Augmentation != 0 || !g.travel().ArmorSetPieces()[it.TemplateID] {
		return false
	}
	sets, n := g.rowSets(w)
	if n < 2 {
		return false
	}
	s := slotOf(gi.Part())
	for i := range n {
		p := &sets[i]
		if !p.decides(s) || p.pieces[s] != it.TemplateID || !g.holdsSet(p, w) {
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
