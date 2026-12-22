package botclient

import (
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Multisell exchanges of gear (docs/multisell.md sections 1-5, D58): rows
// trading gear, Crystal D and C and adena for one piece of gear, as one
// more priced source beside the merchants and the stores.
//
// The dual-sword upgrade (MS4): no spawned merchant sells a dual sword, so
// a class wielding duals (GearClass.Weapons lists DUAL: Gladiator,
// Bladedancer, Duelist, Spectral Dancer) gets one at a blacksmith's list
// 1001, two one-handed weapons and Crystal D for the dual. The luxury
// lists of Giran (MS5, luxuryLists) make C weapons, armor, jewels and
// shields from Crystal C and D alone. A row is a priced source of its
// product in the gear plan (pieceCost, priceExchange: held crystals at
// their opportunity cost, missing ones at their market price, no price no
// plan); the gear tier buys the gear ingredients merchants sell
// (exchangeWants), the market errand the other ones and the missing
// crystals from a store (marketWants), the keep set holds the ingredients
// (exchangeKeeps), and the rule 9 errand "exchange" trades them in at an
// NPC opening the list (ruleExchange).
//
// Pacing: the talk goes through the visit's interact path (visitClicks);
// the page links (for 1001 Link common/duals_01.htm, then multisell 1001)
// through the bypass gate (gateBypass, bypassGap); the one MultiSellChoose
// of a visit through the multisell gate (gateMultiSell, multiSellGap above
// the server's MultisellDelay). A visit is shopRetry from the last,
// exchangeRest after one that traded nothing.

const (
	// dualList is the Blacksmith Dual Sword list's name.
	dualList = "1001"
	// kindDual is the dual swords' weapon type.
	kindDual = "DUAL"
	// exchangeRest is how long the errand rests after a visit that traded
	// nothing (a refusal, a list that never came, an NPC not there).
	exchangeRest = 30 * time.Minute
)

// luxuryLists are the Giran luxury shop's lists (docs/multisell.md
// "Sources"): Galladucci's (NPC 30097) C weapons and Alexandria's (30098)
// C armor, jewels and shields, for Crystal C and D and no adena.
var luxuryLists = []string{"300974001", "300984001"}

// exchangeCrystals are the crystals an exchange row takes, in the order of
// exchangeOffer.crystals and short.
var exchangeCrystals = [2]int32{crystalD, crystalC}

// exchangeOffer is a row of an exchange list making a piece of gear,
// priced for the bot as it stands.
type exchangeOffer struct {
	item int32
	src  MultisellSource
	// gear are the row's gear ingredients, one entry a unit (a pair of one
	// template is in twice), and crystals its Crystal D and C
	// (exchangeCrystals).
	gear     []int32
	crystals [2]int64
	// buy are the gear ingredients the bot does not carry unworn that a
	// spawned merchant sells, bought there; store the other missing ones,
	// bought from a store; short the crystals it lacks, bought from a
	// store.
	buy, store []int32
	short      [2]int64
	// spend is the adena the product still takes: buy at the merchants'
	// cheapest base price, store and short at their market price, and the
	// row's adena that is no tax ingredient. The plan assumes no castle
	// tax (list 1001 applies none, the luxury lists take no adena); the
	// trip checks the shown adena.
	spend int64
	// cost is the product's price in the gear plan: spend, and the
	// crystals carried at their opportunity cost (heldCrystalCost).
	cost int64
	// batch marks the workshop's Crystal C batch (crystalExchange, #982):
	// a dual made to crystallize, no gear plan's piece.
	batch bool
}

// fromStores reports whether the market errand still buys some of o's
// ingredients: a gear piece no spawned merchant sells, or crystals.
func (o *exchangeOffer) fromStores() bool {
	return len(o.store) > 0 || o.short != [2]int64{}
}

// ingredients are o's ingredient templates, adena left out: what the
// received row must show (multisellTrip.entry).
func (o *exchangeOffer) ingredients() []int32 {
	out := slices.Clone(o.gear)
	for i, n := range o.crystals {
		if n > 0 {
			out = append(out, exchangeCrystals[i])
		}
	}
	return out
}

// exchangeRow is row of list name as a recipe of gear: one product, one of
// it, a piece of gear, of list 1001 a dual sword; the ingredients gear,
// Crystal D and C, and adena, the adena counted when it is no tax
// ingredient. ok is false for any other row, and for a list neither 1001
// nor a luxury list.
func exchangeRow(name string, row datapack.MultisellRow, gear map[int32]GearItem) (pieces []int32, crystals [2]int64, adena int64, ok bool) {
	if name != dualList && !slices.Contains(luxuryLists, name) || len(row.Products) != 1 || row.Products[0].Count != 1 {
		return nil, crystals, 0, false
	}
	if g, ok := gear[row.Products[0].ItemID]; !ok || name == dualList && g.kind != kindDual {
		return nil, crystals, 0, false
	}
	for _, in := range row.Ingredients {
		_, gearOK := gear[in.ItemID]
		switch i := slices.Index(exchangeCrystals[:], in.ItemID); {
		case in.ItemID == adenaID:
			if !in.TaxIngredient {
				adena += int64(in.Count)
			}
		case i >= 0:
			crystals[i] += int64(in.Count)
		case gearOK && in.Count > 0:
			for range in.Count {
				pieces = append(pieces, in.ItemID)
			}
		default:
			return nil, [2]int64{}, 0, false
		}
	}
	return pieces, crystals, adena, len(pieces) > 0 || crystals != [2]int64{}
}

// indexExchangeGear are the gear templates the rows of lists names make
// (exchangeRow), ascending: the pieces the gear plan ranks beside the
// merchants' and the stores' (planPieces).
func indexExchangeGear(multisells map[int32][]MultisellSource, gear map[int32]GearItem, names ...string) []int32 {
	var out []int32
	for id, srcs := range multisells {
		if slices.ContainsFunc(srcs, func(s MultisellSource) bool {
			_, _, _, ok := exchangeRow(s.list.name, s.list.rows[s.entry], gear)
			return ok && slices.Contains(names, s.list.name)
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

// exchangesOn reports whether the gear plan ranks list name's products:
// list 1001's with dualsOn, a luxury list's with GearPolicy.Buy and Equip.
func (b *Brain) exchangesOn(name string) bool {
	if name == dualList {
		return b.dualsOn()
	}
	p := &b.persona.Gear
	return p.Buy && p.Equip && b.cfg.Travel != nil && slices.Contains(luxuryLists, name)
}

// exchangeOffer is the cheapest priced row of an exchange list making gear
// template id (priceExchange), false for none or with its list off
// (exchangesOn). A row the server refused (exchangeErrand.refused) is out.
func (b *Brain) exchangeOffer(id int32) (exchangeOffer, bool) {
	if b.cfg.Travel == nil {
		return exchangeOffer{}, false
	}
	var best exchangeOffer
	found := false
	for _, src := range b.cfg.Travel.MultisellSources(id) {
		if b.exchange.refused[src] || !b.exchangesOn(src.list.name) {
			continue
		}
		if o, ok := b.priceExchange(id, src); ok && (!found || o.cost < best.cost) {
			best, found = o, true
		}
	}
	return best, found
}

// priceExchange is row src making gear template id priced for the bot
// (docs/multisell.md section 3, owner questions 3 and 4): the gear it
// carries unworn counts for nothing, the missing pieces at the cheapest
// base price of a spawned merchant, else at their market price
// (marketPrice); the crystals it carries past a workshop's recipes'
// (freeCrystals) at their opportunity cost (heldCrystalCost), the missing
// ones at their market price. ok is false
// when a missing piece or missing crystals have no price: no price, no
// plan.
func (b *Brain) priceExchange(id int32, src MultisellSource) (exchangeOffer, bool) {
	o, why := b.priceExchangeWhy(id, src)
	return o, why == ""
}

// priceExchangeWhy is priceExchange naming what keeps row src from being
// priced: blockPiecesUnpriced for a gear ingredient no merchant sells and
// no store lists, blockCrystalsUnpriced for Crystal D or C missing that no
// store lists (the first in the row's order), blockNoRow for a row of no
// exchange making id, "" when it is priced.
func (b *Brain) priceExchangeWhy(id int32, src MultisellSource) (exchangeOffer, string) {
	m := b.cfg.Travel
	row := src.list.rows[src.entry]
	pieces, crystals, adena, ok := exchangeRow(src.list.name, row, m.gear)
	if !ok || row.Products[0].ItemID != id {
		return exchangeOffer{}, blockNoRow
	}
	o := exchangeOffer{item: id, src: src, gear: pieces, crystals: crystals, spend: adena}
	held := make(map[int32]int64, 2)
	for _, g := range pieces {
		if _, seen := held[g]; !seen {
			held[g] = b.carriedLoose(g)
		}
		if held[g] > 0 {
			held[g]--
			continue
		}
		if p := m.cheapest[g]; p > 0 && m.spawnedSold[g] {
			o.buy = append(o.buy, g)
			o.spend += int64(p)
			continue
		}
		p := b.marketPrice(g)
		if p <= 0 {
			return exchangeOffer{}, blockPiecesUnpriced
		}
		o.store = append(o.store, g)
		o.spend += p
	}
	var forgone int64
	for i, n := range crystals {
		t := exchangeCrystals[i]
		have := min(n, b.freeCrystals(t))
		forgone += have * b.heldCrystalCost(t)
		if short := n - have; short > 0 {
			p := b.marketPrice(t)
			if p <= 0 {
				return exchangeOffer{}, blockCrystalsUnpriced
			}
			o.short[i] = short
			o.spend += short * p
		}
	}
	o.cost = o.spend + forgone
	return o, ""
}

// heldCrystalCost is the opportunity cost of one carried crystal t an
// exchange takes (docs/multisell.md section 3, owner question 3): the sale
// the bot gives up, the higher of its market price (marketPrice) and what
// a merchant pays for it, half its reference price (the server's sell
// price).
func (b *Brain) heldCrystalCost(t int32) int64 {
	return max(b.marketPrice(t), int64(b.cfg.Travel.prices[t])/2)
}

// viaExchange reports whether the bot gets gear template id at an exchange
// list: no merchant sells it, a row of a list is priced (exchangeOffer),
// and no store lists it for less (docs/multisell.md section 4: bought
// where cheaper).
func (b *Brain) viaExchange(id int32) bool {
	if b.cfg.Travel.cheapest[id] > 0 {
		return false
	}
	o, ok := b.exchangeOffer(id)
	market := b.marketPrice(id)
	return ok && (market <= 0 || o.cost <= market)
}

// plannedExchange is the offer of the first piece of the gear plan the bot
// gets at an exchange list (viaExchange), else a workshop's Crystal C batch
// (crystalExchange, #982), false for none. While a plan is being made
// (gearState.planning: the plan's inputs ask the keep set) it reads the
// last plan kept instead of planning again.
func (b *Brain) plannedExchange() (exchangeOffer, bool) {
	if o, ok := b.gearExchange(); ok {
		return o, true
	}
	return b.crystalExchange()
}

// gearExchange is plannedExchange's gear plan piece.
func (b *Brain) gearExchange() (exchangeOffer, bool) {
	if !b.exchangeable() {
		return exchangeOffer{}, false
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
		if b.viaExchange(id) {
			return b.exchangeOffer(id)
		}
	}
	return exchangeOffer{}, false
}

// exchangeable reports whether a piece of the gear plan may come from an
// exchange list: list 1001's duals are on (dualsOn), or a luxury list
// makes gear and a crystal, which every luxury row takes, is carried or
// listed. It spares the keep set's every read (exchangeKeeps) a plan for
// the bots no exchange serves.
func (b *Brain) exchangeable() bool {
	m := b.cfg.Travel
	if m == nil || b.dualsOn() {
		return m != nil
	}
	return len(m.luxuryGear) > 0 && slices.ContainsFunc(exchangeCrystals[:], func(t int32) bool {
		return b.marketPrice(t) > 0 || b.carriedLoose(t) > 0
	})
}

// exchangeKeeps reports whether template id is an ingredient of the
// planned exchange (plannedExchange): its gear and its crystals are in the
// keep set (docs/multisell.md section 4), never sold, listed, offered or
// stashed, from their purchase to the exchange.
func (b *Brain) exchangeKeeps(id int32) bool {
	i := slices.Index(exchangeCrystals[:], id)
	if i < 0 {
		if _, ok := b.gearItem(id); !ok {
			return false
		}
	}
	o, ok := b.plannedExchange()
	switch {
	case !ok:
		return false
	case i >= 0:
		return o.crystals[i] > 0
	}
	return slices.Contains(o.gear, id)
}

// exchangeWants are the gear ingredients of the planned exchange
// (plannedExchange) the gear tier buys at merchants, a row a template:
// only once the bot holds the ones bought from a store (the market errand
// buys them first, marketWants), and the adena past the gear tier's floor
// pays every one of them under the half-speed band (loadFits), so the bot
// saves for the product rather than buy half of it.
func (b *Brain) exchangeWants() []buyRow {
	o, ok := b.plannedExchange()
	if !ok || len(o.buy) == 0 || o.fromStores() || o.spend > int64(b.carried(adenaID))-b.floor(tierGear) {
		return nil
	}
	var rows []buyRow
	for _, g := range o.buy {
		if i := slices.IndexFunc(rows, func(r buyRow) bool { return r.Item == g }); i >= 0 {
			rows[i].Count++
			continue
		}
		rows = append(rows, buyRow{Item: g, Count: 1})
	}
	if !b.loadFits(rows...) {
		return nil
	}
	return rows
}

// merchantGoal is gear goal as merchants sell it (gearTown): a piece got
// at an exchange list (viaExchange) stands for the gear ingredients of its
// row merchants sell once the bot holds the ones bought from a store
// (exchangeWants), else for nothing.
func (b *Brain) merchantGoal(goal []int32) []int32 {
	var out []int32
	for _, id := range goal {
		if !b.viaExchange(id) {
			out = append(out, id)
			continue
		}
		if o, _ := b.exchangeOffer(id); !o.fromStores() {
			out = append(out, o.buy...)
		}
	}
	return out
}

// exchangeStoreWants are the gear tier's store wants of offer o
// (marketWants): its gear no spawned merchant sells, a want a template, and
// its missing crystals.
func exchangeStoreWants(o *exchangeOffer) []want {
	var out []want
	for _, g := range o.store {
		if i := slices.IndexFunc(out, func(w want) bool { return w.Item == g }); i >= 0 {
			out[i].Count++
			continue
		}
		out = append(out, want{buyRow: buyRow{Item: g, Count: 1}, tier: tierGear})
	}
	for i, n := range o.short {
		if n > 0 {
			out = append(out, want{buyRow: buyRow{Item: exchangeCrystals[i], Count: int32(min(n, math.MaxInt32))}, tier: tierGear})
		}
	}
	return out
}

// exchangeErrand is the exchange's visit to an NPC opening the planned
// row's list (rule 9 errand "exchange"). It is owned by the brain
// goroutine.
type exchangeErrand struct {
	v     npcVisit
	offer exchangeOffer
	// trip is the multisell trip to the row's list, started on the NPC's
	// first page.
	trip multisellTrip
	// restUntil is when the next visit may start.
	restUntil time.Time
	// shunned are the NPCs, by template id, not at their spawn,
	// whose page lacked the link, or whose shown adena the bot could not
	// pay, until a time.
	shunned holds[int32]
	// refused are the rows the server refused, or dropped twice, or a
	// received list lacked: never planned again (like gearState.refused).
	refused map[MultisellSource]bool
	// block is the last blocker logged (exchangeNote).
	block exchangeBlock
}

// end ends the visit; the next is due no sooner than rest from now.
func (r *exchangeErrand) end(now time.Time, rest time.Duration) {
	r.v, r.offer, r.trip = npcVisit{}, exchangeOffer{}, multisellTrip{}
	r.restUntil = now.Add(rest)
}

// shun ends the visit and leaves its NPC alone for visitShunFor.
func (r *exchangeErrand) shun(now time.Time) {
	r.shunned.set(r.v.npcID, now.Add(visitShunFor))
	r.end(now, exchangeRest)
}

// refuse ends the visit with its row refused for good.
func (r *exchangeErrand) refuse(now time.Time) {
	if r.refused == nil {
		r.refused = make(map[MultisellSource]bool)
	}
	r.refused[r.offer.src] = true
	r.shun(now)
}

// sent records a packet of the visit that went out at now
// (shadowErrand.sent).
func (r *exchangeErrand) sent(a Action, now time.Time) {
	if !r.v.active() || r.v.obj == 0 || a.object != r.v.obj {
		return
	}
	r.trip.sent(a, now)
	if a.kind != ActMultiSellChoose {
		r.v.sent(a, now)
	}
}

// exchangeReady is the planned exchange the bot trades for now
// (plannedExchange): every ingredient carried unworn, its crystals too (the
// Crystal C batch's Crystal D comes from the workshop's own sources,
// crystalDLack, not a store), and the row's adena, when it takes any, paid
// from the adena past the gear tier's floor. A row taking no adena is ready
// whatever the bot carries: the floor guards spending, and the exchange
// spends none.
func (b *Brain) exchangeReady() (exchangeOffer, bool) {
	o, ok := b.plannedExchange()
	if !ok || len(o.buy) > 0 || o.fromStores() || o.spend > 0 && o.spend > int64(b.carried(adenaID))-b.floor(tierGear) {
		return exchangeOffer{}, false
	}
	for i, n := range o.crystals {
		if b.carriedLoose(exchangeCrystals[i]) < n {
			return exchangeOffer{}, false
		}
	}
	return o, true
}

// ruleExchange is a rule 9 errand after the shop errand and the shadow rental
// (docs/multisell.md section 4: supplies and gear buys first, then the
// multisell trip): with the planned exchange's ingredients carried
// (exchangeReady) and an NPC opening its list within Shop.Reach (a
// blacksmith for 1001, Giran's luxury shop for the luxury lists), the bot
// walks there, talks, follows the page's links to the list and chooses the
// row making the piece from its gear and crystals. One exchange a visit;
// the gear errand wears the piece.
func (b *Brain) ruleExchange(now time.Time) (Action, bool) {
	r := &b.exchange
	if b.world.Self.InCombat {
		return Action{}, false
	}
	if !r.v.active() && !b.startExchange(now) {
		b.exchangeNote(now)
		return Action{}, false
	}
	v, t := &r.v, &r.trip
	if t.step != msNone && t.step != msPath {
		return b.exchangeTrade(now)
	}
	if v.opened {
		if t.step == msNone {
			i := slices.IndexFunc(r.offer.src.list.reach, func(x MultisellReach) bool { return x.npc == v.npcID })
			if i < 0 {
				b.giveUp(errandExchange, stepPage, reasonNotOffered, now)
				r.shun(now)
				return Action{}, false
			}
			t.start(v.obj, r.offer.src.list.id, r.offer.src.list.reach[i].bypasses)
		}
		if cmd := t.link(b.world.Dialog); cmd != "" {
			return bypassTo(v.obj, npcBypass(v.obj, cmd)), true
		}
		// The page lacks the link.
		b.giveUp(errandExchange, stepPage, reasonNoLink, now)
		r.shun(now)
		return Action{}, false
	}
	if t.hop > 0 {
		if now.Before(v.waitUntil) {
			return Action{}, true
		}
		b.giveUp(errandExchange, stepLink, reasonUnanswered, now)
		r.shun(now)
		return Action{}, false
	}
	a, ok := b.approach(v, now)
	if !ok {
		b.giveUp(errandExchange, stepTalk, v.why, now)
		r.shun(now)
		return Action{}, false
	}
	return a, true
}

// startExchange starts a visit when an exchange is ready (exchangeReady)
// and the rest is over: to the nearest NPC opening its list, in sight or
// spawned within Shop.Reach (pickVisit), its shunned ones left out. It
// reports whether it started one.
func (b *Brain) startExchange(now time.Time) bool {
	r := &b.exchange
	if now.Before(r.restUntil) {
		return false
	}
	offer, ok := b.exchangeReady()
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

// exchangeTrade runs the trip once the list's link went out (shadowTrade): a
// confirmed choice ends the visit, the next due shopRetry later; a refusal,
// a second silent drop, or a list without the row refuses the row; a row
// the bot cannot pay shuns the NPC.
func (b *Brain) exchangeTrade(now time.Time) (Action, bool) {
	r := &b.exchange
	t := &r.trip
	if t.waiting(now) {
		return Action{}, true
	}
	switch t.step {
	case msTalk:
		o := b.world.Object(r.v.obj)
		if o == nil || o.Dead || b.world.Target != r.v.obj {
			b.giveUp(errandExchange, stepList, reasonLost, now)
			r.shun(now)
			return Action{}, false
		}
		b.walk.talking(o.Position(now), now)
		return talkAction(r.v.obj, b.world.Self.Position(now)), true
	case msListed:
		if t.chooses > 0 {
			b.exchangeDone()
			r.end(now, shopRetry)
			return Action{}, false
		}
		e := t.entry([]int32{r.offer.item}, r.offer.ingredients())
		if e == nil {
			b.giveUp(errandExchange, stepList, reasonNotOffered, now)
			r.refuse(now)
			return Action{}, false
		}
		if a, ok := b.exchangeChoose(e); ok {
			return a, true
		}
		b.giveUp(errandExchange, stepList, reasonUnaffordable, now)
	case msRefused:
		b.giveUp(errandExchange, stepRequest, reasonRefused, now)
		r.refuse(now)
		return Action{}, false
	}
	r.shun(now)
	return Action{}, false
}

// exchangeChoose is the MultiSellChoose of one unit of received row e: only
// when the Crystal D and C it shows are no more than the plan's row takes
// and the adena it shows, the castle tax included, if any, is paid from
// the adena past the gear tier's floor (tripChoose checks every ingredient
// carried unworn).
func (b *Brain) exchangeChoose(e *MultiSellEntry) (Action, bool) {
	r := &b.exchange
	var adena int64
	var crystals [2]int64
	for _, in := range e.Ingredients {
		if in.ItemID == adenaID {
			adena += int64(in.Count)
		} else if i := slices.Index(exchangeCrystals[:], in.ItemID); i >= 0 {
			crystals[i] += int64(in.Count)
		}
	}
	if crystals[0] > r.offer.crystals[0] || crystals[1] > r.offer.crystals[1] || adena > 0 && adena > int64(b.carried(adenaID))-b.floor(tierGear) {
		return Action{}, false
	}
	return b.tripChoose(&r.trip, e, 1)
}

// exchangePage, exchangeListPage, exchangeInventory and exchangeMessage take the NPC's
// page, a page of a multisell list, an InventoryUpdate and a SystemMessage
// for the exchange's visit and trip.
func (b *Brain) exchangePage(ev NpcHtmlMessage) {
	if r := &b.exchange; r.v.active() {
		r.v.page(ev)
	}
}

func (b *Brain) exchangeListPage(ev MultiSellList) {
	if r := &b.exchange; r.v.active() {
		r.trip.page(ev)
	}
}

func (b *Brain) exchangeInventory(ev InventoryUpdate) {
	if r := &b.exchange; r.v.active() {
		r.trip.inventory(ev)
	}
}

func (b *Brain) exchangeMessage(id int32) {
	if r := &b.exchange; r.v.active() {
		r.trip.message(id)
	}
}

// exchangeTeleported drops the visit a loading-screen teleport cut short, its
// NPC not shunned and no rest following.
func (b *Brain) exchangeTeleported() {
	r := &b.exchange
	r.v, r.offer, r.trip = npcVisit{}, exchangeOffer{}, multisellTrip{}
}
