package botclient

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The dual-sword upgrade (MS4, docs/multisell.md sections 1-5, D58): no
// spawned merchant sells a dual sword, so a class wielding duals
// (GearClass.Weapons lists DUAL: Gladiator, Bladedancer, Duelist, Spectral
// Dancer) gets one at a blacksmith's list 1001, two one-handed weapons and
// Crystal D for the dual. The row is a priced source of the dual in the
// gear plan (pieceCost); the gear tier buys its weapons at merchants
// (dualWants), the market errand its missing crystals from a store
// (marketWants), the keep set holds its ingredients (dualKeeps), and the
// rule 9 errand "dual" trades them in at a blacksmith (ruleDual).
//
// Pacing: the talk goes through the visit's interact path (visitClicks);
// the two links (Link common/duals_01.htm, multisell 1001) through the
// bypass gate (gateBypass, bypassGap); the one MultiSellChoose of a visit
// through the multisell gate (gateMultiSell, multiSellGap above the
// server's MultisellDelay). A visit is shopRetry from the last, dualRest
// after one that traded nothing.

const (
	// dualList is the Blacksmith Dual Sword list's name.
	dualList = "1001"
	// kindDual is the dual swords' weapon type.
	kindDual = "DUAL"
	// dualRest is how long the errand rests after a visit that traded
	// nothing (a refusal, a list that never came, a blacksmith not there).
	dualRest = 30 * time.Minute
)

// dualOffer is a row of list 1001 making a dual sword, priced for the bot
// as it stands.
type dualOffer struct {
	item int32
	src  multisellSource
	// weapons are the row's weapon ingredients, one entry a unit (a pair
	// of one template is in twice), and crystals its Crystal D.
	weapons  []int32
	crystals int64
	// buy are the weapons the bot does not carry unworn, bought at
	// merchants, and short the Crystal D it lacks, bought from a store.
	buy   []int32
	short int64
	// cost is the adena the dual still takes: buy at the merchants'
	// cheapest base price, short at the market price, and the row's adena
	// that is no tax ingredient. The plan assumes no castle tax (list 1001
	// applies none); the trip checks the shown adena.
	cost int64
}

// dualRow is row as a dual sword's recipe: one product, one of it, a
// weapon of gear; the ingredients weapons of gear, Crystal D and adena,
// the adena counted when it is no tax ingredient. ok is false for any
// other row.
func dualRow(row datapack.MultisellRow, gear map[int32]gearItem) (weapons []int32, crystals, adena int64, ok bool) {
	if len(row.Products) != 1 || row.Products[0].Count != 1 {
		return nil, 0, 0, false
	}
	if g, ok := gear[row.Products[0].ItemID]; !ok || g.kind != kindDual {
		return nil, 0, 0, false
	}
	for _, in := range row.Ingredients {
		switch g, gearOK := gear[in.ItemID]; {
		case in.ItemID == adenaID:
			if !in.TaxIngredient {
				adena += int64(in.Count)
			}
		case in.ItemID == crystalD:
			crystals += int64(in.Count)
		case gearOK && slotOf(g.part) == slotWeapon && in.Count > 0:
			for range in.Count {
				weapons = append(weapons, in.ItemID)
			}
		default:
			return nil, 0, 0, false
		}
	}
	return weapons, crystals, adena, len(weapons) > 0
}

// indexDualGear are the dual swords list 1001 makes, ascending: the
// pieces the gear plan ranks beside the merchants' and the stores'
// (planPieces) for a class wielding duals.
func indexDualGear(multisells map[int32][]multisellSource, gear map[int32]gearItem) []int32 {
	var out []int32
	for id, srcs := range multisells {
		if slices.ContainsFunc(srcs, func(s multisellSource) bool {
			_, _, _, ok := dualRow(s.list.rows[s.entry], gear)
			return s.list.name == dualList && ok
		}) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// dualsOn reports whether the gear plan ranks list 1001's dual swords:
// with GearPolicy.Buy and Equip, for a class wielding duals.
func (b *Brain) dualsOn() bool {
	p := &b.persona.Gear
	return p.Buy && p.Equip && b.cfg.Travel != nil && len(b.cfg.Travel.dualGear) > 0 && slices.Contains(b.gearClass().Weapons, kindDual)
}

// dualOffer is the cheapest priced row of list 1001 making dual sword id
// (priceDual), false for none or with dualsOn off. A row the server
// refused (dualErrand.refused) is out.
func (b *Brain) dualOffer(id int32) (dualOffer, bool) {
	srcs := b.cfg.Travel.multisellSources(id)
	if len(srcs) == 0 || !b.dualsOn() {
		return dualOffer{}, false
	}
	var best dualOffer
	found := false
	for _, src := range srcs {
		if src.list.name != dualList || b.dual.refused[src] {
			continue
		}
		if o, ok := b.priceDual(id, src); ok && (!found || o.cost < best.cost) {
			best, found = o, true
		}
	}
	return best, found
}

// priceDual is row src making dual sword id priced for the bot
// (docs/multisell.md section 3, owner questions 3 and 4): the weapons it
// carries unworn count for nothing, the others at the cheapest base price
// of a spawned merchant; the Crystal D it carries counts for nothing, the
// missing ones at their market price (marketPrice). ok is false when a
// missing weapon has no spawned merchant or missing crystals no listing:
// no price, no plan.
func (b *Brain) priceDual(id int32, src multisellSource) (dualOffer, bool) {
	m := b.cfg.Travel
	weapons, crystals, adena, ok := dualRow(src.list.rows[src.entry], m.gear)
	if !ok || src.list.rows[src.entry].Products[0].ItemID != id {
		return dualOffer{}, false
	}
	o := dualOffer{item: id, src: src, weapons: weapons, crystals: crystals, cost: adena}
	held := make(map[int32]int64, 2)
	for _, w := range weapons {
		if _, seen := held[w]; !seen {
			held[w] = b.carriedLoose(w)
		}
		if held[w] > 0 {
			held[w]--
			continue
		}
		p := m.cheapest[w]
		if p <= 0 || !m.spawnedSold[w] {
			return dualOffer{}, false
		}
		o.buy = append(o.buy, w)
		o.cost += int64(p)
	}
	if short := crystals - b.carriedLoose(crystalD); short > 0 {
		p := b.marketPrice(crystalD)
		if p <= 0 {
			return dualOffer{}, false
		}
		o.short = short
		o.cost += short * p
	}
	return o, true
}

// viaDual reports whether the bot gets gear template id at list 1001: no
// merchant sells it, a row of the list is priced (dualOffer), and no store
// lists it for less (docs/multisell.md section 4: bought where cheaper).
func (b *Brain) viaDual(id int32) bool {
	if b.cfg.Travel.cheapest[id] > 0 {
		return false
	}
	o, ok := b.dualOffer(id)
	market := b.marketPrice(id)
	return ok && (market <= 0 || o.cost <= market)
}

// plannedDual is the offer of the first dual sword of the gear plan the
// bot gets at list 1001 (viaDual), false for none. While a plan is being
// made (gearState.planning: the plan's inputs ask the keep set) it reads
// the last plan kept instead of planning again.
func (b *Brain) plannedDual() (dualOffer, bool) {
	if !b.dualsOn() {
		return dualOffer{}, false
	}
	var ids []int32
	if b.gear.planning {
		if c := &b.gear.plan[0]; c.ok {
			ids = c.ids
		}
	} else {
		ids, _ = b.gearPlan()
	}
	for _, id := range ids {
		if b.viaDual(id) {
			return b.dualOffer(id)
		}
	}
	return dualOffer{}, false
}

// dualKeeps reports whether template id is an ingredient of the planned
// dual sword (plannedDual): its weapons and its Crystal D are in the keep
// set (docs/multisell.md section 4), never sold, listed, offered or
// stashed, from their purchase to the exchange.
func (b *Brain) dualKeeps(id int32) bool {
	if id != crystalD {
		g, ok := b.gearItem(id)
		if !ok || slotOf(g.part) != slotWeapon {
			return false
		}
	}
	o, ok := b.plannedDual()
	if !ok {
		return false
	}
	if id == crystalD {
		return o.crystals > 0
	}
	return slices.Contains(o.weapons, id)
}

// dualWants are the weapons of the planned dual sword (plannedDual) the
// gear tier buys at merchants, a row a template: only once the bot holds
// its Crystal D (the market errand buys the missing ones first,
// marketWants), and the adena past the gear tier's floor pays every one of
// them under the half-speed band (loadFits), so the bot saves for the dual
// rather than buy half of it.
func (b *Brain) dualWants() []buyRow {
	o, ok := b.plannedDual()
	if !ok || len(o.buy) == 0 || o.short > 0 || o.cost > int64(b.carried(adenaID))-b.floor(tierGear) {
		return nil
	}
	var rows []buyRow
	for _, w := range o.buy {
		if i := slices.IndexFunc(rows, func(r buyRow) bool { return r.Item == w }); i >= 0 {
			rows[i].Count++
			continue
		}
		rows = append(rows, buyRow{Item: w, Count: 1})
	}
	if !b.loadFits(rows...) {
		return nil
	}
	return rows
}

// merchantGoal is gear goal as merchants sell it (gearTown): a dual sword
// got at list 1001 (viaDual) stands for the weapons of its row the bot
// lacks once it holds the row's Crystal D (dualWants), else for nothing.
func (b *Brain) merchantGoal(goal []int32) []int32 {
	var out []int32
	for _, id := range goal {
		if !b.viaDual(id) {
			out = append(out, id)
			continue
		}
		if o, _ := b.dualOffer(id); o.short == 0 {
			out = append(out, o.buy...)
		}
	}
	return out
}

// dualErrand is the exchange's visit to a blacksmith opening list 1001
// (rule 9 errand "dual"). It is owned by the brain goroutine.
type dualErrand struct {
	v     npcVisit
	offer dualOffer
	// trip is the multisell trip to list 1001, started on the
	// blacksmith's first page.
	trip multisellTrip
	// restUntil is when the next visit may start.
	restUntil time.Time
	// shunned are the blacksmiths, by template id, not at their spawn,
	// whose page lacked the link, or whose shown adena the bot could not
	// pay, until a time.
	shunned holds[int32]
	// refused are the rows the server refused, or dropped twice, or a
	// received list lacked: never planned again (like gearState.refused).
	refused map[multisellSource]bool
}

// end ends the visit; the next is due no sooner than rest from now.
func (r *dualErrand) end(now time.Time, rest time.Duration) {
	r.v, r.offer, r.trip = npcVisit{}, dualOffer{}, multisellTrip{}
	r.restUntil = now.Add(rest)
}

// shun ends the visit and leaves its blacksmith alone for visitShunFor.
func (r *dualErrand) shun(now time.Time) {
	r.shunned.set(r.v.npcID, now.Add(visitShunFor))
	r.end(now, dualRest)
}

// refuse ends the visit with its row refused for good.
func (r *dualErrand) refuse(now time.Time) {
	if r.refused == nil {
		r.refused = make(map[multisellSource]bool)
	}
	r.refused[r.offer.src] = true
	r.shun(now)
}

// sent records a packet of the visit that went out at now
// (shadowErrand.sent).
func (r *dualErrand) sent(a Action, now time.Time) {
	if !r.v.active() || r.v.obj == 0 || a.object != r.v.obj {
		return
	}
	r.trip.sent(a, now)
	if a.kind != actMultiSellChoose {
		r.v.sent(a, now)
	}
}

// dualReady is the planned dual sword the bot trades for now
// (plannedDual): every ingredient carried unworn, and the row's adena, when
// it takes any, paid from the adena past the gear tier's floor. A row
// taking no adena is ready whatever the bot carries: the floor guards
// spending, and the exchange spends none.
func (b *Brain) dualReady() (dualOffer, bool) {
	o, ok := b.plannedDual()
	if !ok || len(o.buy) > 0 || o.short > 0 || o.cost > 0 && o.cost > int64(b.carried(adenaID))-b.floor(tierGear) {
		return dualOffer{}, false
	}
	return o, true
}

// ruleDual is a rule 9 errand after the shop errand and the shadow rental
// (docs/multisell.md section 4: supplies and gear buys first, then the
// multisell trip): with the planned dual's ingredients carried (dualReady)
// and a blacksmith opening list 1001 within Shop.Reach, the bot walks
// there, talks, follows the page's links to the list and chooses the row
// making the dual from its weapons and Crystal D. One exchange a visit;
// the gear errand wears the dual.
func (b *Brain) ruleDual(now time.Time) (Action, bool) {
	r := &b.dual
	if b.world.Self.InCombat || (!r.v.active() && !b.startDual(now)) {
		return Action{}, false
	}
	v, t := &r.v, &r.trip
	if t.step != msNone && t.step != msPath {
		return b.dualTrade(now)
	}
	if v.opened {
		if t.step == msNone {
			i := slices.IndexFunc(r.offer.src.list.reach, func(x multisellReach) bool { return x.npc == v.npcID })
			if i < 0 {
				r.shun(now)
				return Action{}, false
			}
			t.start(v.obj, r.offer.src.list.id, r.offer.src.list.reach[i].bypasses)
		}
		if cmd := t.link(b.world.Dialog); cmd != "" {
			return bypassTo(v.obj, npcBypass(v.obj, cmd)), true
		}
		// The page lacks the link.
		r.shun(now)
		return Action{}, false
	}
	if t.hop > 0 {
		if now.Before(v.waitUntil) {
			return Action{}, true
		}
		r.shun(now)
		return Action{}, false
	}
	a, ok := b.approach(v, now)
	if !ok {
		r.shun(now)
		return Action{}, false
	}
	return a, true
}

// startDual starts a visit when an exchange is ready (dualReady) and the
// rest is over: to the nearest blacksmith opening list 1001, in sight or
// spawned within Shop.Reach (pickVisit), its shunned ones left out. It
// reports whether it started one.
func (b *Brain) startDual(now time.Time) bool {
	r := &b.dual
	if now.Before(r.restUntil) {
		return false
	}
	offer, ok := b.dualReady()
	if !ok {
		return false
	}
	var npcs []int32
	for _, reach := range offer.src.list.reach {
		if !r.shunned.held(reach.npc, now) {
			npcs = append(npcs, reach.npc)
		}
	}
	v, ok := b.pickVisit(npcs, b.persona.Shop.Reach, now)
	if !ok {
		return false
	}
	r.v, r.offer, r.trip = v, offer, multisellTrip{}
	return true
}

// dualTrade runs the trip once the list's link went out (shadowTrade): a
// confirmed choice ends the visit, the next due shopRetry later; a refusal,
// a second silent drop, or a list without the row refuses the row; a row
// the bot cannot pay shuns the blacksmith.
func (b *Brain) dualTrade(now time.Time) (Action, bool) {
	r := &b.dual
	t := &r.trip
	if t.waiting(now) {
		return Action{}, true
	}
	switch t.step {
	case msTalk:
		o := b.world.object(r.v.obj)
		if o == nil || o.Dead || b.world.Target != r.v.obj {
			r.shun(now)
			return Action{}, false
		}
		b.walk.talking(o.Position(now), now)
		return talkAction(r.v.obj, b.world.Self.Position(now)), true
	case msListed:
		if t.chooses > 0 {
			r.end(now, shopRetry)
			return Action{}, false
		}
		e := t.entry([]int32{r.offer.item}, append(slices.Clone(r.offer.weapons), crystalD))
		if e == nil {
			r.refuse(now)
			return Action{}, false
		}
		if a, ok := b.dualChoose(e); ok {
			return a, true
		}
	case msRefused:
		r.refuse(now)
		return Action{}, false
	}
	r.shun(now)
	return Action{}, false
}

// dualChoose is the MultiSellChoose of one unit of received row e: only
// when the Crystal D it shows is no more than the plan's row takes and the
// adena it shows, the castle tax included, if any, is paid from the adena
// past the gear tier's floor (tripChoose checks every ingredient carried
// unworn).
func (b *Brain) dualChoose(e *MultiSellEntry) (Action, bool) {
	r := &b.dual
	var adena, crystals int64
	for _, in := range e.Ingredients {
		switch in.ItemID {
		case adenaID:
			adena += int64(in.Count)
		case crystalD:
			crystals += int64(in.Count)
		}
	}
	if crystals > r.offer.crystals || adena > 0 && adena > int64(b.carried(adenaID))-b.floor(tierGear) {
		return Action{}, false
	}
	return b.tripChoose(&r.trip, e, 1)
}

// dualPage, dualList, dualInventory and dualMessage take the blacksmith's
// page, a page of a multisell list, an InventoryUpdate and a SystemMessage
// for the exchange's visit and trip.
func (b *Brain) dualPage(ev NpcHtmlMessage) {
	if r := &b.dual; r.v.active() {
		r.v.page(ev)
	}
}

func (b *Brain) dualList(ev MultiSellList) {
	if r := &b.dual; r.v.active() {
		r.trip.page(ev)
	}
}

func (b *Brain) dualInventory(ev InventoryUpdate) {
	if r := &b.dual; r.v.active() {
		r.trip.inventory(ev)
	}
}

func (b *Brain) dualMessage(id int32) {
	if r := &b.dual; r.v.active() {
		r.trip.message(id)
	}
}

// dualTeleported drops the visit a loading-screen teleport cut short, its
// blacksmith not shunned and no rest following.
func (b *Brain) dualTeleported() {
	r := &b.dual
	r.v, r.offer, r.trip = npcVisit{}, dualOffer{}, multisellTrip{}
}
