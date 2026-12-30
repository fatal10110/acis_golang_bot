package multisell

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Multisell exchanges of gear (docs/multisell.md sections 1-5, D58): rows trading gear,
// Crystal D and C and adena for one piece of gear, as one more priced source beside the
// merchants and the stores. The port of botclient's exchange.go.
//
// The dual-sword upgrade (MS4): no spawned merchant sells a dual sword, so a class
// wielding duals (GearClass.Weapons lists DUAL: Gladiator, Bladedancer, Duelist,
// Spectral Dancer) gets one at a blacksmith's list 1001, two one-handed weapons and
// Crystal D for the dual. The luxury lists of Giran (MS5) make C weapons, armor, jewels
// and shields from Crystal C and D alone. A row is a priced source of its product in the
// gear plan (priceExchange: held crystals at their opportunity cost, missing ones at
// their market price, no price no plan); the gear tier buys the gear ingredients
// merchants sell (Wants), the market errand the other ones and the missing crystals from
// a store, the keep set holds the ingredients (Keeps), and the rule "exchange" trades
// them in at an NPC opening the list (ExchangeRule).
//
// Pacing: the talk goes through the visit's interact path (the frame pacer); the page
// links (for 1001 Link common/duals_01.htm, then multisell 1001) through the bypass
// gate; the one MultiSellChoose of a visit through the multisell gate. A visit is
// shopRetry from the last, exchangeRest after one that traded nothing.

// crystals are the crystals an exchange row takes, in the order of Offer.Crystals and
// Short.
var crystals = [2]int32{botclient.CrystalD, botclient.CrystalC}

// CrystalIndex is where crystal template t is in Offer.Crystals and Short, -1 for a
// template that is none.
func CrystalIndex(t int32) int { return slices.Index(crystals[:], t) }

// Offer is a row of an exchange list making a piece of gear, priced for the bot as it
// stands (botclient's exchangeOffer).
type Offer struct {
	Item int32
	Src  botclient.MultisellSource
	// Gear are the row's gear ingredients, one entry a unit (a pair of one template is in
	// twice), and Crystals its Crystal D and C.
	Gear     []int32
	Crystals [2]int64
	// Buy are the gear ingredients the bot does not carry unworn that a spawned merchant
	// sells, bought there; Store the other missing ones, bought from a store; Short the
	// crystals it lacks, bought from a store.
	Buy, Store []int32
	Short      [2]int64
	// Spend is the adena the product still takes: Buy at the merchants' cheapest base
	// price, Store and Short at their market price, and the row's adena that is no tax
	// ingredient. The plan assumes no castle tax (list 1001 applies none, the luxury
	// lists take no adena); the trip checks the shown adena.
	Spend int64
	// Cost is the product's price in the gear plan: Spend, and the crystals carried at
	// their opportunity cost.
	Cost int64
	// Batch marks the workshop's Crystal C batch (#982): a dual made to crystallize, no
	// gear plan's piece.
	Batch bool
}

// FromStores reports whether the market errand still buys some of o's ingredients: a
// gear piece no spawned merchant sells, or crystals.
func (o *Offer) FromStores() bool { return len(o.Store) > 0 || o.Short != [2]int64{} }

// Ingredients are o's ingredient templates, adena left out: what the received row must
// show (Trip.Entry).
func (o *Offer) Ingredients() []int32 {
	out := slices.Clone(o.Gear)
	for i, n := range o.Crystals {
		if n > 0 {
			out = append(out, crystals[i])
		}
	}
	return out
}

// exchangeErrand is the exchange's visit to an NPC opening the planned row's list. The
// brain goroutine owns it.
type exchangeErrand struct {
	v     errand.Visit
	offer Offer
	// trip is the multisell trip to the row's list, started on the NPC's first page.
	trip Trip
	// restUntil is when the next visit may start.
	restUntil time.Time
	// shunned are the NPCs, by template id, not at their spawn, whose page lacked the
	// link, or whose shown adena the bot could not pay, until a time.
	shunned kit.Holds[int32]
	// refused are the rows the server refused, or dropped twice, or a received list
	// lacked: never planned again.
	refused map[botclient.MultisellSource]bool
	// block is the last blocker logged (note).
	block block
}

// end ends the visit; the next is due no sooner than rest from now.
func (r *exchangeErrand) end(now time.Time, rest time.Duration) {
	r.v, r.offer, r.trip = errand.Visit{}, Offer{}, Trip{}
	r.restUntil = now.Add(rest)
}

// shun ends the visit and leaves its NPC alone for errand.ShunFor.
func (r *exchangeErrand) shun(now time.Time) {
	r.shunned.Set(r.v.NPCID(), now.Add(errand.ShunFor))
	r.end(now, exchangeRest)
}

// refuse ends the visit with its row refused for good.
func (r *exchangeErrand) refuse(now time.Time) {
	if r.refused == nil {
		r.refused = make(map[botclient.MultisellSource]bool)
	}
	r.refused[r.offer.Src] = true
	r.shun(now)
}

// dualsOn reports whether the gear plan ranks list 1001's dual swords.
func (m *Multisell) dualsOn() bool {
	return view.DualsOn(m.d.Persona, m.travel(), m.class())
}

// exchangesOn reports whether the gear plan ranks list name's products: list 1001's with
// dualsOn, a luxury list's with GearPolicy.Buy and Equip.
func (m *Multisell) exchangesOn(name string) bool {
	if name == botclient.DualList {
		return m.dualsOn()
	}
	p := &m.d.Persona.Gear
	return p.Buy && p.Equip && m.travel() != nil && slices.Contains(botclient.LuxuryLists(), name)
}

// OfferFor is the cheapest priced row of an exchange list making gear template id
// (priceExchange), false for none or with its list off (exchangesOn). A row the server
// refused is out. It is gear's Hooks.ExchangeOffer, through Offer.Cost and Spend, and
// what the market reads. Off: false.
func (m *Multisell) OfferFor(id int32) (Offer, bool) {
	if !m.on() || m.travel() == nil {
		return Offer{}, false
	}
	var best Offer
	found := false
	for _, src := range m.travel().MultisellSources(id) {
		if m.ex.refused[src] || !m.exchangesOn(src.ListName()) {
			continue
		}
		if o, why := m.priceExchange(id, src); why == "" && (!found || o.Cost < best.Cost) {
			best, found = o, true
		}
	}
	return best, found
}

// priceExchange is row src making gear template id priced for the bot (docs/multisell.md
// section 3, owner questions 3 and 4): the gear it carries unworn counts for nothing, the
// missing pieces at the cheapest base price of a spawned merchant, else at their market
// price; the crystals it carries past a workshop's recipes' (freeCrystals) at their
// opportunity cost (heldCrystalCost), the missing ones at their market price. why names
// what keeps row src from being priced: blockPiecesUnpriced for a gear ingredient no
// merchant sells and no store lists, blockCrystalsUnpriced for Crystal D or C missing that
// no store lists (the first in the row's order), blockNoRow for a row of no exchange
// making id, "" when it is priced: no price, no plan.
func (m *Multisell) priceExchange(id int32, src botclient.MultisellSource) (o Offer, why string) {
	tm := m.travel()
	row := src.Row()
	pieces, need, adena, ok := botclient.ExchangeRow(src.ListName(), row, tm.Gear())
	if !ok || row.Products[0].ItemID != id {
		return Offer{}, blockNoRow
	}
	o = Offer{Item: id, Src: src, Gear: pieces, Crystals: need, Spend: adena}
	held := make(map[int32]int64, 2)
	for _, g := range pieces {
		if _, seen := held[g]; !seen {
			held[g] = view.CarriedLoose(m.d.World, g)
		}
		if held[g] > 0 {
			held[g]--
			continue
		}
		if p := tm.Cheapest()[g]; p > 0 && tm.SpawnedSold()[g] {
			o.Buy = append(o.Buy, g)
			o.Spend += int64(p)
			continue
		}
		p := m.marketPrice(g)
		if p <= 0 {
			return Offer{}, blockPiecesUnpriced
		}
		o.Store = append(o.Store, g)
		o.Spend += p
	}
	var forgone int64
	for i, n := range need {
		t := crystals[i]
		have := min(n, m.freeCrystals(t))
		forgone += have * m.heldCrystalCost(t)
		if short := n - have; short > 0 {
			p := m.marketPrice(t)
			if p <= 0 {
				return Offer{}, blockCrystalsUnpriced
			}
			o.Short[i] = short
			o.Spend += short * p
		}
	}
	o.Cost = o.Spend + forgone
	return o, ""
}

// heldCrystalCost is the opportunity cost of one carried crystal t an exchange takes
// (docs/multisell.md section 3, owner question 3): the sale the bot gives up, the higher
// of its market price and what a merchant pays for it, half its reference price (the
// server's sell price).
func (m *Multisell) heldCrystalCost(t int32) int64 {
	return max(m.marketPrice(t), view.MerchantPays(m.travel(), t))
}

// Via reports whether the bot gets gear template id at an exchange list: no merchant
// sells it, a row of a list is priced (OfferFor), and no store lists it for less
// (docs/multisell.md section 4: bought where cheaper). It is gear's Hooks.ViaExchange.
// Off: false.
func (m *Multisell) Via(id int32) bool {
	if !m.on() || m.travel() == nil || m.travel().Cheapest()[id] > 0 {
		return false
	}
	o, ok := m.OfferFor(id)
	market := m.marketPrice(id)
	return ok && (market <= 0 || o.Cost <= market)
}

// Planned is the offer of the first piece of the gear plan the bot gets at an exchange
// list (Via), else a workshop's Crystal C batch (Hooks.CrystalBatch, #982), false for
// none. While a plan is being made (Gear.Planning: the plan's inputs ask the keep set) it
// reads the last plan kept instead of planning again. While gear is asked what it holds
// to fall back to (KeepsFallback) none is planned. Off: false.
func (m *Multisell) Planned() (Offer, bool) {
	if !m.on() || m.asking {
		return Offer{}, false
	}
	if o, ok := m.gearExchange(); ok {
		return o, true
	}
	if m.hooks.CrystalBatch == nil {
		return Offer{}, false
	}
	return m.hooks.CrystalBatch()
}

// gearExchange is Planned's gear plan piece.
func (m *Multisell) gearExchange() (Offer, bool) {
	if !m.exchangeable() {
		return Offer{}, false
	}
	var ids []int32
	if m.d.Gear.Planning() {
		ids, _ = m.d.Gear.LastPlan()
	} else {
		ids, _ = m.d.Gear.Plan()
	}
	for _, id := range ids {
		if m.Via(id) {
			return m.OfferFor(id)
		}
	}
	return Offer{}, false
}

// exchangeable reports whether a piece of the gear plan may come from an exchange list:
// list 1001's duals are on (dualsOn), or a luxury list makes gear and a crystal, which
// every luxury row takes, is carried or listed. It spares the keep set's every read
// (Keeps) a plan for the bots no exchange serves.
func (m *Multisell) exchangeable() bool {
	tm := m.travel()
	if tm == nil || m.dualsOn() {
		return tm != nil
	}
	return len(tm.LuxuryGear()) > 0 && slices.ContainsFunc(crystals[:], func(t int32) bool {
		return m.marketPrice(t) > 0 || view.CarriedLoose(m.d.World, t) > 0
	})
}

// Keeps reports whether template id is an ingredient of the planned exchange (Planned):
// its gear and its crystals are in the keep set (docs/multisell.md section 4), never
// sold, listed, offered or stashed, from their purchase to the exchange. It is the shop's
// Hooks.ExchangeKeeps. Off: false.
func (m *Multisell) Keeps(id int32) bool {
	if !m.on() {
		return false
	}
	i := CrystalIndex(id)
	if i < 0 {
		if _, ok := m.gearItem(id); !ok {
			return false
		}
	}
	o, ok := m.Planned()
	switch {
	case !ok:
		return false
	case i >= 0:
		return o.Crystals[i] > 0
	}
	return slices.Contains(o.Gear, id)
}

// Wants are the gear ingredients of the planned exchange (Planned) the gear tier buys at
// merchants, a row a template: only once the bot holds the ones bought from a store (the
// market errand buys them first), and the adena past the gear tier's floor pays every one
// of them under the half-speed band (Gear.LoadFits), so the bot saves for the product
// rather than buy half of it. Each is bought whole, as an ingredient. Off: none.
func (m *Multisell) Wants() []needs.Want {
	if !m.on() {
		return nil
	}
	o, ok := m.Planned()
	if !ok || len(o.Buy) == 0 || o.FromStores() || o.Spend > m.left() {
		return nil
	}
	var rows []gear.BuyRow
	for _, g := range o.Buy {
		if i := slices.IndexFunc(rows, func(r gear.BuyRow) bool { return r.Item == g }); i >= 0 {
			rows[i].Count++
			continue
		}
		rows = append(rows, gear.BuyRow{Item: g, Count: 1})
	}
	if !m.d.Gear.LoadFits(rows) {
		return nil
	}
	out := make([]needs.Want, len(rows))
	for i, r := range rows {
		out[i] = needs.Want{Row: needs.Row{Item: r.Item, Count: r.Count}, Tier: needs.TierGear, Whole: true, Ingredient: true}
	}
	return out
}

// MerchantGoal is gear goal as merchants sell it: a piece got at an exchange list (Via)
// stands for the gear ingredients of its row merchants sell once the bot holds the ones
// bought from a store (Wants), else for nothing. It is gear's and the shop's
// Hooks.MerchantGoal. Off: goal as it is.
func (m *Multisell) MerchantGoal(goal []int32) []int32 {
	if !m.on() {
		return goal
	}
	var out []int32
	for _, id := range goal {
		if !m.Via(id) {
			out = append(out, id)
			continue
		}
		if o, _ := m.OfferFor(id); !o.FromStores() {
			out = append(out, o.Buy...)
		}
	}
	return out
}

// Refused are the rows the server refused, or dropped twice, or a received list lacked:
// the gear plan never ranks them again. It is gear's Hooks.ExchangeRefused, a snapshot
// the plan cache clones. Off: none.
func (m *Multisell) Refused() map[botclient.MultisellSource]bool {
	if m == nil {
		return nil
	}
	return m.ex.refused
}

// ready is the planned exchange the bot trades for now (Planned): every ingredient
// carried unworn, its crystals too (the Crystal C batch's Crystal D comes from the
// workshop's own sources, not a store), and the row's adena, when it takes any, paid from
// the adena past the gear tier's floor. A row taking no adena is ready whatever the bot
// carries: the floor guards spending, and the exchange spends none.
func (m *Multisell) ready() (Offer, bool) {
	o, ok := m.Planned()
	if !ok || len(o.Buy) > 0 || o.FromStores() || o.Spend > 0 && o.Spend > m.left() {
		return Offer{}, false
	}
	for i, n := range o.Crystals {
		if view.CarriedLoose(m.d.World, crystals[i]) < n {
			return Offer{}, false
		}
	}
	return o, true
}

// exchangeNPCs are the NPCs opening offer o's list that are not shunned at now.
func (m *Multisell) exchangeNPCs(o *Offer, now time.Time) []int32 {
	var npcs []int32
	for _, reach := range o.Src.ListReach() {
		if !m.ex.shunned.Held(reach.NPC(), now) {
			npcs = append(npcs, reach.NPC())
		}
	}
	return npcs
}

// ExchangeRule is rule "exchange", a rule 9 errand after the shop errand and the shadow
// rental (docs/multisell.md section 4: supplies and gear buys first, then the multisell
// trip): with the planned exchange's ingredients carried (ready) and an NPC opening its
// list within Shop.Reach (a blacksmith for 1001, Giran's luxury shop for the luxury
// lists), the bot walks there, talks, follows the page's links to the list and chooses
// the row making the piece from its gear and crystals. One exchange a visit; the gear
// errand wears the piece. Off: no action.
func (m *Multisell) ExchangeRule(now time.Time) (Action, bool) {
	if !m.runs() {
		return Action{}, false
	}
	r := &m.ex
	if m.d.World.Self.InCombat {
		return Action{}, false
	}
	if !r.v.Active() && !m.startExchange(now) {
		m.note(now)
		return Action{}, false
	}
	v, t := &r.v, &r.trip
	if t.Step() != None && t.Step() != Path {
		return m.exchangeTrade(now)
	}
	if v.Opened() {
		if t.Step() == None {
			i := slices.IndexFunc(r.offer.Src.ListReach(), func(x botclient.MultisellReach) bool { return x.NPC() == v.NPCID() })
			if i < 0 {
				m.giveUp(errand.Exchange, errand.StepPage, errand.ReasonNotOffered)
				r.shun(now)
				return Action{}, false
			}
			t.Start(v.Obj(), r.offer.Src.ListID(), r.offer.Src.ListReach()[i].Bypasses())
		}
		if cmd := t.Link(m.d.World.Dialog); cmd != "" {
			return errand.BypassTo(v.Obj(), errand.NPCBypass(v.Obj(), cmd)), true
		}
		// The page lacks the link.
		m.giveUp(errand.Exchange, errand.StepPage, errand.ReasonNoLink)
		r.shun(now)
		return Action{}, false
	}
	if t.hop > 0 {
		if v.Waiting(now) {
			return Action{}, true
		}
		m.giveUp(errand.Exchange, errand.StepLink, errand.ReasonUnanswered)
		r.shun(now)
		return Action{}, false
	}
	a, ok := m.d.Visitor.Approach(v, now)
	if !ok {
		m.giveUp(errand.Exchange, errand.StepTalk, v.Why())
		r.shun(now)
		return Action{}, false
	}
	return a, true
}

// startExchange starts a visit when an exchange is ready (ready) and the rest is over: to
// the nearest NPC opening its list, in sight or spawned within Shop.Reach
// (Visitor.Pick), its shunned ones left out. It reports whether it started one.
func (m *Multisell) startExchange(now time.Time) bool {
	r := &m.ex
	if now.Before(r.restUntil) {
		return false
	}
	offer, ok := m.ready()
	if !ok {
		return false
	}
	v, ok := m.d.Visitor.Pick(m.exchangeNPCs(&offer, now), m.d.Persona.Shop.Reach, now)
	if !ok {
		return false
	}
	r.v, r.offer, r.trip = v, offer, Trip{}
	return true
}

// exchangeTrade runs the trip once the list's link went out (shadowTrade): a confirmed
// choice ends the visit, the next due shopRetry later; a refusal, a second silent drop,
// or a list without the row refuses the row; a row the bot cannot pay shuns the NPC.
func (m *Multisell) exchangeTrade(now time.Time) (Action, bool) {
	r := &m.ex
	t := &r.trip
	if t.Waiting(now) {
		return Action{}, true
	}
	switch t.Step() {
	case Talk:
		if a, ok := m.talk(&r.v, now); ok {
			return a, true
		}
		m.giveUp(errand.Exchange, errand.StepList, errand.ReasonLost)
		r.shun(now)
		return Action{}, false
	case Listed:
		if t.Chooses() > 0 {
			m.exchangeDone()
			r.end(now, shopRetry)
			return Action{}, false
		}
		e := t.Entry([]int32{r.offer.Item}, r.offer.Ingredients())
		if e == nil {
			m.giveUp(errand.Exchange, errand.StepList, errand.ReasonNotOffered)
			r.refuse(now)
			return Action{}, false
		}
		if a, ok := m.exchangeChoose(e); ok {
			return a, true
		}
		m.giveUp(errand.Exchange, errand.StepList, errand.ReasonUnaffordable)
	case Refused:
		m.giveUp(errand.Exchange, errand.StepRequest, errand.ReasonRefused)
		r.refuse(now)
		return Action{}, false
	}
	r.shun(now)
	return Action{}, false
}

// exchangeChoose is the MultiSellChoose of one unit of received row e: only when the
// Crystal D and C it shows are no more than the plan's row takes and the adena it shows,
// the castle tax included, if any, is paid from the adena past the gear tier's floor, and
// its gear is carried past the weapon gear holds to fall back to (Spare; Trip.Choose
// checks every ingredient carried unworn).
func (m *Multisell) exchangeChoose(e *botclient.MultiSellEntry) (Action, bool) {
	r := &m.ex
	var adena int64
	var need [2]int64
	pieces := make(map[int32]int64, 2)
	for _, in := range e.Ingredients {
		if _, ok := m.gearItem(in.ItemID); ok {
			pieces[in.ItemID] += int64(in.Count)
		}
		if in.ItemID == adenaID {
			adena += int64(in.Count)
		} else if i := CrystalIndex(in.ItemID); i >= 0 {
			need[i] += int64(in.Count)
		}
	}
	if need[0] > r.offer.Crystals[0] || need[1] > r.offer.Crystals[1] || adena > 0 && adena > m.left() {
		return Action{}, false
	}
	for t, n := range pieces {
		if n > Spare(m.d.World, t, m.KeepsFallback) {
			return Action{}, false
		}
	}
	return r.trip.Choose(m.d.World, e, 1)
}

// ExchangeSent records a packet of the exchange's visit that went out at now (the sent
// hook exchangeSent).
func (m *Multisell) ExchangeSent(a Action, now time.Time) {
	if !m.on() {
		return
	}
	r := &m.ex
	if !r.v.Active() || r.v.Obj() == 0 || a.Object() != r.v.Obj() {
		return
	}
	r.trip.Sent(a, now)
	if a.Kind() != botclient.ActMultiSellChoose {
		r.v.Sent(a, now)
	}
}

// ExchangePage, ExchangeList, ExchangeInventory and ExchangeMessage take the NPC's page,
// a page of a multisell list, an InventoryUpdate and a SystemMessage for the exchange's
// visit and trip.
func (m *Multisell) ExchangePage(ev botclient.NpcHtmlMessage) {
	if m.on() && m.ex.v.Active() {
		m.ex.v.Page(ev)
	}
}

func (m *Multisell) ExchangeList(ev botclient.MultiSellList) {
	if m.on() && m.ex.v.Active() {
		m.ex.trip.Page(ev)
	}
}

func (m *Multisell) ExchangeInventory(ev botclient.InventoryUpdate) {
	if m.on() && m.ex.v.Active() {
		m.ex.trip.Inventory(ev)
	}
}

func (m *Multisell) ExchangeMessage(id int32) {
	if m.on() && m.ex.v.Active() {
		m.ex.trip.Message(id)
	}
}

// ExchangeTeleported drops the visit a loading-screen teleport cut short, its NPC not
// shunned and no rest following.
func (m *Multisell) ExchangeTeleported() {
	if m == nil {
		return
	}
	r := &m.ex
	r.v, r.offer, r.trip = errand.Visit{}, Offer{}, Trip{}
}
