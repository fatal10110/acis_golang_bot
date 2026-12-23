package shop

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Point is botclient's, named here for the signatures.
type Point = botclient.Point

// Action is botclient's, named here for the signatures.
type Action = botclient.Action

// Shop visit timing. Each is a second copy of botclient's (shop.go), the one the
// present brain keeps; the shun is errand.ShunFor.
const (
	// replyTimeout is how long a merchant link, a buy or a sell waits for its
	// answer. The server answers nothing to most refusals (an unreachable or
	// untargeted merchant, an item off the list, a stock overrun; every sale
	// refusal), and a purchase it refuses for weight, slots or adena answers a
	// system message and no item list (network/merchant.go requestBuyItem,
	// network/sell.go requestSellItem).
	replyTimeout = 5 * time.Second
	// retryGap is how long after a visit ends, or after no merchant was found for
	// one, the bot starts no other: a refused or short purchase is tried again
	// only then.
	retryGap = 5 * time.Minute
)

// step is the answer a visit waits for.
type step uint8

const (
	// stepIdle waits for nothing: the next step goes out from the merchant's page.
	stepIdle step = iota
	stepAskSell
	stepSelling
	stepAskBuy
	stepBuying
)

// visit is the bot's errand at a merchant (rule "shop"). The brain's goroutine
// owns it, inside the Shop. The zero visit is none.
type visit struct {
	v    errand.Visit
	step step
	// next is the step the action the rule returned starts once sent.
	next step
	// talked is set from a talk to the merchant until its page: only that page has
	// the merchant's links. One after a sale or a purchase (its -sold or -bought
	// page) may not.
	talked bool
	// sell is set while the visit is to sell junk; lists are the merchant's
	// buylists still to open, first first.
	sell  bool
	lists []int32
	// sellList and buyList are the window the server opened and the bot has not
	// answered yet.
	sellList *botwire.SellList
	buyList  *botwire.BuyList
	// sale is the rows of the last sale sent: the sale is answered once one of them
	// left the inventory (saleTaken).
	sale []botwire.SellRow
	// asked counts the windows the visit asked for.
	asked int
}

// dropList leaves the first buylist of the visit out of it.
func (vs *visit) dropList() {
	if len(vs.lists) > 0 {
		vs.lists = vs.lists[1:]
	}
}

// Active reports whether a visit is under way: what inspect, loot, party and the
// other errands read. Off: false.
func (s *Shop) Active() bool { return s != nil && s.vis.v.Active() }

// Rounds counts the visits ended and the searches that found no merchant: the
// town preparation gate opens on one. Off: 0.
func (s *Shop) Rounds() int {
	if s == nil {
		return 0
	}
	return s.rounds
}

// DueNow makes the next visit due at once (the town preparation's reset). Off:
// nothing.
func (s *Shop) DueNow() {
	if s != nil {
		s.nextAt = time.Time{}
	}
}

// ArmedBow lets the next visit start at once when the gear errand has just worn
// bow it and the bot carries too few of the arrows it shoots: the server refuses
// every attack of a bow without them (NotEnoughArrows), and the visit that bought
// the bow, ended or ending, would hold the next one off for retryGap. A visit in
// progress is armed (it ends with the next one due), else the next one is due now.
// The wear happens once per bow, so this adds at most one visit per bow worn. Off:
// nothing.
func (s *Shop) ArmedBow(it Item) {
	if !s.on() || s.d.Travel == nil {
		return
	}
	a, ok := s.d.Travel.Arrows()[it.TemplateID]
	if _, short := s.ArrowRow(a); !ok || !short {
		return
	}
	if s.vis.v.Active() {
		s.armed = true
		return
	}
	s.nextAt = time.Time{}
}

// end ends the visit; shun leaves its merchant alone for errand.ShunFor. No visit
// starts before retryGap, unless the visit is armed.
func (s *Shop) end(now time.Time, shun bool) {
	if shun {
		s.shun(s.vis.v.NPCID(), now.Add(errand.ShunFor))
	}
	next := now.Add(retryGap)
	if s.armed {
		next = now
	}
	s.vis, s.nextAt, s.armed = visit{}, next, false
	s.rounds++
}

// shun leaves merchant npcID alone until until.
func (s *Shop) shun(npcID int32, until time.Time) {
	if s.shunned == nil {
		s.shunned = make(map[int32]time.Time)
	}
	s.shunned.Set(npcID, until)
}

// Teleported drops the visit a loading-screen teleport cut short (a GM's recall,
// a restart in town, an escape): its merchant is left behind, through no fault of
// its own, so it is not shunned, and the next visit, to a merchant near the
// landing, is due at once instead of retryGap later (#732). The drop ends no
// round, the visit near the landing does: the town preparation gate stays as it
// was. A search that found no merchant waits retryGap too, and the landing is a
// new place, a new search: the teleport ends that wait, and only that one, not
// the wait of a visit that ended or gave up (#1451). Off: nothing.
func (s *Shop) Teleported(now time.Time) { s.teleported(now, false) }

// Landed is Teleported for the bot's own loading-screen teleport (the handler
// shopWarp, after supplyWarp): the landing of a supply trip that goes on, to the
// gatekeeper that takes the bot to the town of its goal, leaves the wait of a
// search that found no merchant in place (Hooks.SupplyActive), as a visit on the
// way would come before the hop (#1451). Off: nothing.
func (s *Shop) Landed(now time.Time) {
	if s == nil {
		return
	}
	s.teleported(now, s.d.Hooks.SupplyActive != nil && s.d.Hooks.SupplyActive())
}

func (s *Shop) teleported(now time.Time, tripOn bool) {
	if !s.Active() {
		if s.missed() && !tripOn {
			s.nextAt = now
		}
		return
	}
	s.vis, s.nextAt, s.armed = visit{}, now, false
}

// missed reports whether the wait in force is the one a search that found no
// merchant set, still unchanged.
func (s *Shop) missed() bool {
	return s != nil && !s.missAt.IsZero() && s.nextAt.Equal(s.missAt)
}

// Sent records a packet of the visit that went out at now (the sent hook
// shopSent): the clicks and links acting on the visited merchant, and the buy and
// sell requests. It ignores an action whose object is not the visit's. Off:
// nothing.
func (s *Shop) Sent(a Action, now time.Time) {
	if !s.Active() {
		return
	}
	vs := &s.vis
	v := &vs.v
	if v.Obj() == 0 || a.Object() != v.Obj() {
		return
	}
	v.Sent(a, now)
	switch a.Kind() {
	case botclient.ActTalk:
		vs.talked = true
	case botclient.ActBypass:
		vs.step, vs.talked = vs.next, false
		vs.asked++
		v.Await(now.Add(replyTimeout))
	case botclient.ActSellItem:
		vs.step, vs.sellList = stepSelling, nil
		v.Reopen(false)
		v.Await(now.Add(replyTimeout))
	case botclient.ActBuyItem:
		vs.step, vs.buyList = stepBuying, nil
		v.Reopen(false)
		v.Await(now.Add(replyTimeout))
	}
}

// sellCommand is the merchant page's sell link and buyCommand its link to
// buylist listID (bypass.go bypassNpc: npc_<object id>_<command>;
// model/actor/npc/folk_bypass.go merchantCommand).
func sellCommand(obj int32) string { return errand.NPCBypass(obj, "Sell") }

func buyCommand(obj, listID int32) string {
	return errand.NPCBypass(obj, "Buy "+strconv.Itoa(int(listID)))
}

// sellLink is the sell link of merchant obj on the page d. The server reads the
// command in any case (folk_bypass.go) and some pages write "sell", while the
// bypass whitelist takes a link only as the page has it.
func sellLink(d botclient.Dialog, obj int32) (string, bool) {
	want := sellCommand(obj)
	i := slices.IndexFunc(d.Links, func(l string) bool { return strings.EqualFold(l, want) })
	if i < 0 {
		return "", false
	}
	return d.Links[i], true
}

// request is a buy or a sell request to merchant obj.
func request(kind botclient.ActionKind, payload []byte, obj int32) Action {
	var a Action
	a.SetKind(kind)
	a.SetPayload(payload)
	a.SetObject(obj)
	return a
}

// giveUp records that the visit stopped at st, and why.
func (s *Shop) giveUp(st errand.Step, why errand.Reason) {
	s.d.Recorder.GiveUp(errand.Shop, st, why)
}

// Rule is rule "shop", an errand: with junk to sell or items to restock, the bot
// walks to a merchant that sells them, talks to it, sells its junk through the
// page's sell link and buys through its buylist links, one request per window the
// server opened. Links pass the bypass gate; buy and sell requests have no reuse
// gate on the server and go out once per BuyList or SellList; legs and clicks pass
// the frame pacer, a visit spending at most the visit's clicks; visits are
// retryGap apart, but for one that leaves wants another merchant sells (endVisit).
// Off: no match.
func (s *Shop) Rule(now time.Time) (Action, bool) {
	if !s.on() || s.d.Visitor == nil {
		return Action{}, false
	}
	vs := &s.vis
	v := &vs.v
	if s.d.World.Self.InCombat || (!v.Active() && !s.start(now)) {
		return Action{}, false
	}
	if vs.step != stepIdle {
		if v.Waiting(now) {
			return Action{}, true
		}
		// Unanswered: the server refused in silence or for weight, slots or adena.
		// That part of the visit is not tried again.
		switch vs.step {
		case stepAskSell, stepSelling:
			vs.sell = false
		case stepAskBuy, stepBuying:
			vs.dropList()
		}
		at := errand.StepRequest
		if vs.step == stepAskSell || vs.step == stepAskBuy {
			at = errand.StepLink
		}
		s.giveUp(at, errand.ReasonUnanswered)
		vs.step = stepIdle
		v.Reopen(false)
		v.Await(time.Time{})
	}
	if l := vs.sellList; l != nil {
		if rows := s.SellRows(*l); len(rows) > 0 {
			vs.sale = rows
			return request(botclient.ActSellItem, botwire.EncodeRequestSellItem(l.ListID, rows), v.Obj()), true
		}
		vs.sellList, vs.sell = nil, false
	}
	if l := vs.buyList; l != nil {
		if rows := s.BuyRows(*l); len(rows) > 0 {
			if s.d.Hooks.NoteBuy != nil {
				s.d.Hooks.NoteBuy(rows)
			}
			return request(botclient.ActBuyItem, botwire.EncodeRequestBuyItem(l.ListID, rows), v.Obj()), true
		}
		vs.buyList = nil
		vs.dropList()
	}
	if !vs.sell && len(vs.lists) == 0 {
		s.endVisit(now, false)
		return Action{}, false
	}
	if v.Opened() {
		// missing is set once the page lacks a link the visit came for.
		missing := false
		dialog := s.d.World.Dialog
		if vs.sell {
			if cmd, ok := sellLink(dialog, v.Obj()); ok {
				vs.next = stepAskSell
				return errand.BypassTo(v.Obj(), cmd), true
			}
			// This merchant buys nothing.
			vs.sell, missing = false, true
		}
		for len(vs.lists) > 0 {
			// A list whose wants were met on the way or by an earlier purchase, or
			// that the page does not link, is left out.
			if s.ListWanted(v.NPCID(), vs.lists[0]) {
				if cmd := buyCommand(v.Obj(), vs.lists[0]); dialog.Has(cmd) {
					vs.next = stepAskBuy
					return errand.BypassTo(v.Obj(), cmd), true
				}
				missing = true
			}
			vs.dropList()
		}
		// A merchant whose page had none of the links the visit needed is left
		// alone. A visit nothing is wanted from any more just ends.
		failed := vs.asked == 0 && missing
		if failed {
			s.giveUp(errand.StepPage, errand.ReasonNoLink)
		}
		s.endVisit(now, failed)
		return Action{}, false
	}
	a, ok := s.d.Visitor.Approach(v, now)
	if !ok {
		// Not there, the clicks ran out or no route there holds: that merchant is
		// left alone.
		s.giveUp(errand.StepTalk, v.Why())
		s.end(now, true)
		return Action{}, false
	}
	return a, true
}

// endVisit ends the visit (end). A visit that leaves a want the bot can afford
// that its merchant does not sell and another merchant does (wantsElsewhere: gear
// bought at the armorer, potions still due at the grocer) is followed at once by a
// visit to another merchant, and the merchant just visited is left alone for
// retryGap, so a chain of such visits passes each merchant once (#441).
func (s *Shop) endVisit(now time.Time, shun bool) {
	npcID := s.vis.v.NPCID()
	s.end(now, shun)
	if shun || !s.wantsElsewhere(npcID) {
		return
	}
	s.shun(npcID, now.Add(retryGap))
	s.nextAt = now
}

// wantsElsewhere reports whether the bot wants an item now, at a price its adena
// pays (ShopWants), that no list of merchant npcID sells and another merchant's
// does.
func (s *Shop) wantsElsewhere(npcID int32) bool {
	shops := s.d.Travel.Shops()
	sold := func(id, item int32) bool { return anySells(shops[id], []int32{item}) }
	for _, r := range s.ShopWants(false) {
		if sold(npcID, r.Item) {
			continue
		}
		for id := range shops {
			if id != npcID && sold(id, r.Item) {
				return true
			}
		}
	}
	return false
}

// buylist is a buylist as the travel map keeps it (botclient's shopList, which
// stays unexported).
type buylist interface {
	ID() int32
	Sells(item int32) (price int32, ok bool)
}

// listSells reports whether buylist l sells any of items.
func listSells[L buylist](l L, items []int32) bool {
	return slices.ContainsFunc(items, func(it int32) bool { _, ok := l.Sells(it); return ok })
}

// anySells reports whether any of lists sells any of items.
func anySells[L buylist](lists []L, items []int32) bool {
	return slices.ContainsFunc(lists, func(l L) bool { return listSells(l, items) })
}

// choice is a merchant a visit is picked for: its template, where it stands, and
// the buylists the visit opens.
type choice struct {
	npcID int32
	at    Point
	lists []int32
}

// start starts a visit when one is due: at the merchant in sight, else at the
// merchant spawn within Reach (of the bot, or in a town of its gatekeeper), nearest
// the bot that sells something of the first tier it wants (the budget's order,
// BuyRows, kept across merchants: supplies at the grocer before gear at the
// armorer, #441), the gear goal (Hooks.ShopGoal) first among the gear tier's,
// else something it wants, or for a visit only to sell, at any merchant. It
// reports whether it started one.
func (s *Shop) start(now time.Time) bool {
	d, p := &s.d, &s.d.Persona.Shop
	if d.Travel == nil || now.Before(s.nextAt) {
		return false
	}
	junk := len(s.Junk())
	due := s.DueWants(junk > 0 && p.SellAt > 0)
	var want, first []int32
	for _, w := range due {
		want = append(want, w.Item)
		if w.Tier == due[0].Tier {
			first = append(first, w.Item)
		}
	}
	// A bag at or near its slot limit sells what junk it has (#528), and so does a
	// load that sends the bot home (Hooks.LoadSendsHome): the load trip sheds that
	// junk, and the half-speed stash leaves it to the visit (#449).
	loadHome := d.Hooks.LoadSendsHome != nil && d.Hooks.LoadSendsHome()
	sellDue := p.SellAt > 0 && (junk >= p.SellAt || junk > 0 && (view.BagFull(d.World) || loadHome))
	sell := sellDue || (p.SellAt > 0 && len(want) > 0 && junk > 0)
	if len(want) == 0 && !sell {
		return false
	}
	shops, noSell, from := d.Travel.Shops(), d.Travel.NoSell(), d.World.Self.Position(now)
	// lists returns the lists of merchant npcID the visit opens; ok is false for a
	// merchant the visit has no use for: one selling none of need, unless
	// anyMerchant and selling is due on its own.
	lists := func(npcID int32, need []int32, anyMerchant bool) (ids []int32, ok bool) {
		if s.shunned.Held(npcID, now) {
			return nil, false
		}
		for _, l := range shops[npcID] {
			if listSells(l, want) {
				ids = append(ids, l.ID())
			}
			ok = ok || listSells(l, need)
		}
		return ids, ok || (anyMerchant && sellDue && len(shops[npcID]) > 0 && !noSell[npcID])
	}
	// within reports whether a merchant spawned at at is in the visit's reach:
	// within Reach of the bot, or, in a town, of its gatekeeper, the reach the gear
	// goal's town was picked by (view.SoldWithin), and one a member of a player's
	// party may walk to (Visitor.SpawnWalk).
	reach := int64(p.Reach) * int64(p.Reach)
	town, inTown := s.townOf(from)
	walk := d.Visitor.SpawnWalk(now)
	within := func(at Point) bool {
		return (dist2(from, at) <= reach || inTown && dist2(town, at) <= reach) && walk(at)
	}
	pick := func(need []int32, anyMerchant bool) (best choice) {
		bestDist := int64(math.MaxInt64)
		for _, o := range d.World.Objects {
			if o.Kind != botclient.KindNPC || o.Dead {
				continue
			}
			at := o.Position(now)
			if dd := dist2(from, at); dd < bestDist {
				if ids, ok := lists(o.NPCID, need, anyMerchant); ok {
					best, bestDist = choice{npcID: o.NPCID, at: at, lists: ids}, dd
				}
			}
		}
		if best.npcID != 0 {
			return best
		}
		for npcID := range shops {
			for _, at := range d.Travel.Spawns()[npcID] {
				if dd := dist2(from, at); within(at) && dd < bestDist {
					if ids, ok := lists(npcID, need, anyMerchant); ok {
						best, bestDist = choice{npcID: npcID, at: at, lists: ids}, dd
					}
				}
			}
		}
		return best
	}
	// The gear goal's merchant first when the gear tier is first: the piece the trip
	// came for before the tier's others.
	var best choice
	if g := s.merchantGoal(s.shopGoal()); len(g) > 0 {
		if goal := slices.DeleteFunc(slices.Clone(first), func(it int32) bool { return !slices.Contains(g, it) }); len(goal) > 0 {
			best = pick(goal, false)
		}
	}
	if best.npcID == 0 {
		best = pick(first, false)
	}
	if best.npcID == 0 {
		best = pick(want, true)
	}
	if best.npcID == 0 {
		s.nextAt = now.Add(retryGap)
		s.missAt = s.nextAt
		s.rounds++
		return false
	}
	s.vis = visit{v: errand.NewVisit(best.npcID, best.at), lists: best.lists, sell: sell && !noSell[best.npcID]}
	return true
}

// shopGoal is Hooks.ShopGoal's, none when off.
func (s *Shop) shopGoal() []int32 {
	if s.d.Hooks.ShopGoal == nil {
		return nil
	}
	return s.d.Hooks.ShopGoal()
}

// merchantGoal is Hooks.MerchantGoal's answer for goal, goal as it is when off.
func (s *Shop) merchantGoal(goal []int32) []int32 {
	if s.d.Hooks.MerchantGoal == nil {
		return goal
	}
	return s.d.Hooks.MerchantGoal(goal)
}

// dist2 is the squared horizontal distance between a and b.
func dist2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

// townOf is the town at lies in: the town of the travel map (a gatekeeper's
// place) whose town zone holds at's ground plan, else the one nearest to at within
// StoreTownRadius; false outside every town. The zone carries a town past the
// circle where it reaches farther (Gludio's west part: its gates stand 4,000 and
// more from its gatekeeper, #974); the circle still holds where it reaches past
// the zone, and for a town with no zone or a map loaded with none. A private copy
// of party's townOf, which the shop reads for its reach until party lands.
func (s *Shop) townOf(at Point) (Point, bool) {
	m := s.d.Travel
	if m == nil {
		return Point{}, false
	}
	if s.towns == nil {
		s.towns = m.Towns()
	}
	for _, z := range m.Zones().Towns {
		if !z.HoldsXY(at.X, at.Y) {
			continue
		}
		var best Point
		found := false
		for _, t := range s.towns {
			if z.HoldsXY(t.X, t.Y) && (!found || botclient.Dist2D(at, t) < botclient.Dist2D(at, best)) {
				best, found = t, true
			}
		}
		if found {
			return best, true
		}
	}
	var nearest *Point
	for i := range s.towns {
		if nearest == nil || botclient.Dist2D(at, s.towns[i]) < botclient.Dist2D(at, *nearest) {
			nearest = &s.towns[i]
		}
	}
	if nearest == nil || botclient.Dist2D(at, *nearest) > botclient.StoreTownRadius {
		return Point{}, false
	}
	return *nearest, true
}

// Event moves the visit on with the server's answer ev (the handler shop: the
// merchant's page, a buy or sell window, the item list and the inventory update),
// and reports whether a spellbook the bot waited for arrived, which makes the
// trainer's visit due again (the caller emits it). Off: nothing, false.
func (s *Shop) Event(ev botclient.Event) bool {
	if !s.on() {
		return false
	}
	vs := &s.vis
	v := &vs.v
	switch e := ev.(type) {
	case botclient.NpcHtmlMessage:
		if !v.Active() || v.Obj() == 0 || e.ObjectID != v.Obj() {
			return false
		}
		switch {
		case vs.step == stepAskSell:
			// The merchant's -empty page: nothing is sellable.
			s.MarkUnsellable(s.Junk())
			vs.sell, vs.step = false, stepIdle
			v.Await(time.Time{})
		case vs.talked:
			vs.talked = false
			v.Page(e)
		}
	case botclient.SellList:
		if vs.step == stepAskSell {
			vs.sellList, vs.step = &e, stepIdle
			v.Await(time.Time{})
		}
	case botclient.BuyList:
		if vs.step == stepAskBuy && len(vs.lists) > 0 && e.ListID == vs.lists[0] {
			vs.buyList, vs.step = &e, stepIdle
			v.Await(time.Time{})
		}
	case botclient.ItemList:
		if vs.step == stepBuying {
			vs.dropList()
			vs.step = stepIdle
			v.Await(time.Time{})
		}
		s.saleTaken()
		return s.BooksArrived()
	case botclient.InventoryUpdate:
		s.saleTaken()
		return s.BooksArrived()
	}
	return false
}

// saleTaken ends the wait for a sale once one of its stacks is gone from the
// inventory or holds less than the row sold. Adena does not tell: a sale may pay
// none (the server pays half the reference price, rounded down), and it adds what
// it pays only after taking the rows (inventory/sell.go Sell). The server skips a
// row it will not take on its own, so one row is enough.
func (s *Shop) saleTaken() {
	vs := &s.vis
	if vs.step != stepSelling || !slices.ContainsFunc(vs.sale, func(r botwire.SellRow) bool {
		return s.d.World.Inventory.Items[r.Object].Count < r.Count
	}) {
		return
	}
	vs.sell, vs.step = false, stepIdle
	vs.v.Await(time.Time{})
}
