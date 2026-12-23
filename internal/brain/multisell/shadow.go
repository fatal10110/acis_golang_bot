package multisell

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The shadow weapon rental (MS3, docs/multisell.md section 3, D58): a bot with no
// permanent weapon upgrade affordable or within reach rents a shadow weapon from a
// merchant's Multisell_Shadow list (319463001-3 by the talker's level), wears it while
// its mana lasts, keeps the permanent weapon it replaced and wears that one again once
// the server destroys the shadow weapon at 0 mana. A shadow weapon is never sold,
// crystallized, saved for or bought into the reserve: it is paid from the adena past
// the gear tier's floor. The port of botclient's shadow.go.
//
// Pacing: the talk goes through the visit's interact path (the frame pacer); the two
// links through the bypass gate; the one MultiSellChoose of a visit through the
// multisell gate. A visit is shopRetry from the last, shadowRest after one that rented
// nothing.

// shadowOffer is a shadow weapon the rental rents: the row of a Multisell_Shadow list
// the bot's level opens that makes it for adena alone, and the row's adena before the
// castle tax.
type shadowOffer struct {
	item  int32
	src   botclient.MultisellSource
	price int64
}

// shadowErrand is the rental's visit to a merchant opening a shadow list. The brain
// goroutine owns it.
type shadowErrand struct {
	v     errand.Visit
	offer shadowOffer
	// trip is the multisell trip to the offer's list, started on the merchant's first
	// page.
	trip Trip
	// restUntil is when the next visit may start.
	restUntil time.Time
	// shunned are the merchants, by template id, not at their spawn or whose page lacked
	// the link, until a time.
	shunned kit.Holds[int32]
	// manaAt is when the ManaLeft of each carried shadow item, by object id, was
	// reported: the server sends no update while it ticks, so the bot counts the minutes
	// worn since.
	manaAt map[int32]time.Time
}

// end ends the visit; the next is due no sooner than rest from now.
func (r *shadowErrand) end(now time.Time, rest time.Duration) {
	r.v, r.offer, r.trip = errand.Visit{}, shadowOffer{}, Trip{}
	r.restUntil = now.Add(rest)
}

// shun ends the visit and leaves its merchant alone for errand.ShunFor.
func (r *shadowErrand) shun(now time.Time) {
	r.shunned.Set(r.v.NPCID(), now.Add(errand.ShunFor))
	r.end(now, shadowRest)
}

// isShadow reports whether template id is a shadow item.
func (m *Multisell) isShadow(id int32) bool { return view.IsShadow(m.travel(), id) }

// shadowGear is shadow weapon template id as the gear errand weighs it.
func (m *Multisell) shadowGear(id int32) (botclient.GearItem, bool) {
	tm := m.travel()
	if tm == nil {
		return botclient.GearItem{}, false
	}
	g, ok := tm.ShadowWeapons()[id]
	return g, ok
}

// permanentWorn is w with a worn shadow weapon replaced by the permanent weapon it
// replaced (gear's KeptWeapon), unworn as it is.
func (m *Multisell) permanentWorn(w *Worn) Worn {
	out := *w
	if m.isShadow(w[botclient.SlotWeapon].TemplateID) {
		out[botclient.SlotWeapon] = m.d.Gear.KeptWeapon(w)
	}
	return out
}

// shadowWears reports whether the gear errand wears carried shadow weapon it over the
// permanent weapons in w (permanentWorn): not worn, of a type the class wields, of a
// grade it wears, never refused, and beating the permanent weapon by the gear errand's
// weighing (gear's BeatsAs).
func (m *Multisell) shadowWears(it Item, w *Worn) bool {
	g, ok := m.shadowGear(it.TemplateID)
	if !ok || it.Equipped || !m.d.Persona.Gear.Equip || !slices.Contains(m.class().Weapons, g.Kind()) {
		return false
	}
	return m.d.Gear.BeatsAs(it, g, w, true)
}

// ShadowToWear is the carried shadow weapon the gear errand wears now (shadowNext), the
// zero Item for none or for a bow the bot carries no arrows of: it stays carried until
// the shop errand has bought them. It is gear's Hooks.ShadowToWear. Off: the zero Item.
func (m *Multisell) ShadowToWear(w *Worn) Item {
	if !m.on() || w == nil {
		return Item{}
	}
	if it := m.shadowNext(w); it.ObjectID != 0 && !view.BowWaits(m.d.World, m.travel(), it) {
		return it
	}
	return Item{}
}

// NextShadow is shadowNext for what the bot wears now: the shop's Hooks.ShadowNext.
// Off: the zero Item.
func (m *Multisell) NextShadow() Item {
	if !m.on() {
		return Item{}
	}
	w := m.worn()
	return m.shadowNext(&w)
}

// shadowNext is the carried shadow weapon the gear errand wears next, its arrows aside,
// the zero Item for none: none while one is worn (its renewal waits for its expiry, and
// each equip after the first costs a minute of mana), else the best one that beats the
// worn permanent weapon (shadowWears).
func (m *Multisell) shadowNext(w *Worn) Item {
	if m.isShadow(w[botclient.SlotWeapon].TemplateID) {
		return Item{}
	}
	var best Item
	var bestScore float64
	for _, it := range m.d.World.Inventory.Items {
		if !m.shadowWears(it, w) {
			continue
		}
		g, _ := m.shadowGear(it.TemplateID)
		if s := m.d.Gear.PieceScore(w, &g, it); best.ObjectID == 0 || s > bestScore || s == bestScore && it.ObjectID < best.ObjectID {
			best, bestScore = it, s
		}
	}
	return best
}

// KeptOverShadow is the permanent weapon kept for the expiry of the shadow weapon worn
// in w (gear's KeptWeapon) when it beats the shadow weapon itself, by score (each
// charged with the shot the bot can keep it charged with; without the model, the shot
// factor), the zero Item otherwise: a permanent upgrade puts the rental away. One
// beating only the weapon it replaces is kept, worn at the expiry. It is gear's
// Hooks.KeptOverShadow. Off: the zero Item.
func (m *Multisell) KeptOverShadow(w *Worn) Item {
	if !m.on() || w == nil {
		return Item{}
	}
	cur := w[botclient.SlotWeapon]
	sg, ok := m.shadowGear(cur.TemplateID)
	if !ok {
		return Item{}
	}
	k := m.d.Gear.KeptWeapon(w)
	g, ok := m.gearItem(k.TemplateID)
	if !ok || view.BowWaits(m.d.World, m.travel(), k) {
		return Item{}
	}
	gs, cs := m.d.Gear.PieceScore(w, &g, k), m.d.Gear.PieceScore(w, &sg, cur)
	if gain, value := m.d.Gear.ShotValues(k.TemplateID, cur.TemplateID, gs, cs, gs, cs, true); gain <= value {
		return Item{}
	}
	return k
}

// gearItem is the wearable template id, if the travel map knows it.
func (m *Multisell) gearItem(id int32) (botclient.GearItem, bool) {
	tm := m.travel()
	if tm == nil {
		return botclient.GearItem{}, false
	}
	g, ok := tm.Gear()[id]
	return g, ok
}

// shadowsHeld counts the live shadow weapons the bot holds: the one worn and the
// carried ones the gear errand would wear over the permanent weapon (shadowWears). One a
// permanent upgrade put away stays carried, unsellable, and counts no more.
func (m *Multisell) shadowsHeld(w *Worn) int {
	perm := m.permanentWorn(w)
	n := 0
	for _, it := range m.d.World.Inventory.Items {
		if it.Equipped && m.isShadow(it.TemplateID) && botclient.SlotOf(it.BodySlot) == botclient.SlotWeapon || m.shadowWears(it, &perm) {
			n++
		}
	}
	return n
}

// manaLeft is how many minutes of mana carried shadow item it has left at now: the
// ManaLeft last reported, less the minutes since while it is worn (the server decays it
// only then, one second a second).
func (m *Multisell) manaLeft(it Item, now time.Time) int32 {
	at, ok := m.rent.manaAt[it.ObjectID]
	if !ok || !it.Equipped || it.ManaLeft < 0 {
		return it.ManaLeft
	}
	return max(it.ManaLeft-int32(now.Sub(at)/time.Minute), 0)
}

// ShadowSeen notes when the ManaLeft of each shadow item an ItemList or InventoryUpdate
// reports came (manaLeft): the handler of the inventory arm, after the inspect's answer
// that reads the stamps before they are restamped. Any other event is none of its
// business.
func (m *Multisell) ShadowSeen(ev any, now time.Time) {
	if !m.on() {
		return
	}
	r := &m.rent
	note := func(it Item) {
		if m.isShadow(it.TemplateID) && it.ManaLeft >= 0 {
			if r.manaAt == nil {
				r.manaAt = make(map[int32]time.Time)
			}
			r.manaAt[it.ObjectID] = now
		}
	}
	switch e := ev.(type) {
	case botclient.ItemList:
		clear(r.manaAt)
		for _, it := range e.Items {
			note(it)
		}
	case botclient.InventoryUpdate:
		for _, c := range e.Changes {
			if c.State == botclient.ItemRemoved {
				delete(r.manaAt, c.Item.ObjectID)
				continue
			}
			note(c.Item)
		}
	}
}

// renews reports whether a worn shadow weapon is due for renewal at now: its mana left
// (manaLeft) is under GearPolicy.ShadowRenew, the expected time until the bot's next
// visit.
func (m *Multisell) renews(w *Worn, now time.Time) bool {
	cur := w[botclient.SlotWeapon]
	return m.isShadow(cur.TemplateID) && m.manaLeft(cur, now) < m.d.Persona.Gear.ShadowRenew
}

// weaponNear reports whether a permanent weapon upgrade is carried, or is affordable or
// within reach from the adena past the gear tier's floor: a weapon of the gear plan or
// of the grade jump's goal, both weighed against the permanent weapon (a worn shadow
// weapon weighs as the one it replaced).
func (m *Multisell) weaponNear(w *Worn) bool {
	for _, it := range m.d.World.Inventory.Items {
		if g, ok := m.gearItem(it.TemplateID); ok && botclient.SlotOf(g.Part()) == botclient.SlotWeapon && m.d.Gear.Upgrade(it, w) {
			return true
		}
	}
	left := m.left()
	ids, _ := m.d.Gear.Plan()
	for _, id := range slices.Concat(ids, m.d.Gear.Jump()) {
		if g, ok := m.gearItem(id); ok && botclient.SlotOf(g.Part()) == botclient.SlotWeapon {
			if p, ok := m.d.Gear.PieceSpend(id); ok && (p <= left || view.Reaches(m.d.Persona, p, left)) {
				return true
			}
		}
	}
	return false
}

// rental is the shadow weapon the bot rents now (docs/multisell.md section 3, D58),
// false for none: with GearPolicy.Shadow and Equip, holding no live shadow weapon
// (shadowsHeld), or only the worn one due for renewal (renews); with no permanent
// weapon upgrade near (weaponNear); the best shadow weapon, by score, that beats the
// permanent weapon (shadowWears) and is no bow the shop errand never buys the arrows of
// (view.UnarmedBow), offered for adena alone on a list a spawned merchant opens at the
// bot's level, its price before the castle tax paid from the adena past the gear tier's
// floor and its weight under the half-speed band (Gear.LoadFits). The cheapest row
// breaks a tie. It is never saved for.
func (m *Multisell) rental(now time.Time) (shadowOffer, bool) {
	p, tm := &m.d.Persona.Gear, m.travel()
	if !p.Shadow || !p.Equip || tm == nil || len(tm.ShadowWeapons()) == 0 {
		return shadowOffer{}, false
	}
	w := m.worn()
	switch held := m.shadowsHeld(&w); {
	case held == 0:
	case held == 1 && m.renews(&w, now):
	default:
		return shadowOffer{}, false
	}
	perm := m.permanentWorn(&w)
	if m.weaponNear(&perm) {
		return shadowOffer{}, false
	}
	left := m.left()
	level := m.d.World.Self.Level
	var best shadowOffer
	var bestScore float64
	for _, id := range slices.Sorted(maps.Keys(tm.ShadowWeapons())) {
		it := Item{TemplateID: id}
		if !m.shadowWears(it, &perm) || view.UnarmedBow(m.d.World, m.d.Persona, tm, id) || !m.d.Gear.LoadFits([]gear.BuyRow{{Item: id, Count: 1}}) {
			continue
		}
		g := tm.ShadowWeapons()[id]
		score := m.d.Gear.PieceScore(&perm, &g, it)
		for _, src := range tm.MultisellSources(id) {
			price, ok := botclient.RowAdena(src.Row())
			if !ok || price > left || !slices.ContainsFunc(src.ListReach(), func(r botclient.MultisellReach) bool { return r.InBand(level) }) {
				continue
			}
			if best.item == 0 || score > bestScore || score == bestScore && price < best.price {
				best, bestScore = shadowOffer{item: id, src: src, price: price}, score
			}
		}
	}
	return best, best.item != 0
}

// ShadowRule is rule "shadow", a rule 9 errand after the shop errand (docs/multisell.md
// section 4: supplies and gear buys first, then the multisell trip): with a rental due
// (rental) and a merchant opening its list within Shop.Reach, the bot walks there,
// talks, follows the page's links to the list (Multisell_Shadow, then the list of its
// level), and chooses the row making the weapon for adena alone, the castle tax
// included in what it pays from the adena past the gear tier's floor. One rental a
// visit; the gear errand wears it (ShadowToWear). Off: no action.
func (m *Multisell) ShadowRule(now time.Time) (Action, bool) {
	if !m.runs() {
		return Action{}, false
	}
	r := &m.rent
	if m.d.World.Self.InCombat || (!r.v.Active() && !m.startShadow(now)) {
		return Action{}, false
	}
	v, t := &r.v, &r.trip
	if t.Step() != None && t.Step() != Path {
		return m.shadowTrade(now)
	}
	if v.Opened() {
		if t.Step() == None {
			reach, ok := m.shadowReach(v.NPCID())
			if !ok {
				m.giveUp(errand.Shadow, errand.StepPage, errand.ReasonNotOffered)
				r.shun(now)
				return Action{}, false
			}
			t.Start(v.Obj(), r.offer.src.ListID(), reach.Bypasses())
		}
		if cmd := t.Link(m.d.World.Dialog); cmd != "" {
			return errand.BypassTo(v.Obj(), errand.NPCBypass(v.Obj(), cmd)), true
		}
		// The page lacks the link: the merchant does not rent to this bot (a level the
		// list's page left behind, another page).
		m.giveUp(errand.Shadow, errand.StepPage, errand.ReasonNoLink)
		r.shun(now)
		return Action{}, false
	}
	if t.hop > 0 {
		if v.Waiting(now) {
			return Action{}, true
		}
		m.giveUp(errand.Shadow, errand.StepLink, errand.ReasonUnanswered)
		r.shun(now)
		return Action{}, false
	}
	a, ok := m.d.Visitor.Approach(v, now)
	if !ok {
		m.giveUp(errand.Shadow, errand.StepTalk, v.Why())
		r.shun(now)
		return Action{}, false
	}
	return a, true
}

// shadowReach is how merchant npcID opens the offer's list at the bot's level.
func (m *Multisell) shadowReach(npcID int32) (botclient.MultisellReach, bool) {
	level := m.d.World.Self.Level
	for _, r := range m.rent.offer.src.ListReach() {
		if r.NPC() == npcID && r.InBand(level) {
			return r, true
		}
	}
	return botclient.MultisellReach{}, false
}

// shadowNPCs are the merchants opening the offer's list at the bot's level that are not
// shunned at now.
func (m *Multisell) shadowNPCs(offer shadowOffer, now time.Time) []int32 {
	level := m.d.World.Self.Level
	var npcs []int32
	for _, reach := range offer.src.ListReach() {
		if reach.InBand(level) && !m.rent.shunned.Held(reach.NPC(), now) {
			npcs = append(npcs, reach.NPC())
		}
	}
	return npcs
}

// startShadow starts a visit when a rental is due (rental) and its rest is over: to the
// nearest merchant opening the offer's list at the bot's level, in sight or spawned
// within Shop.Reach (Visitor.Pick), its shunned merchants left out. It reports whether
// it started one.
func (m *Multisell) startShadow(now time.Time) bool {
	r := &m.rent
	if now.Before(r.restUntil) {
		return false
	}
	offer, ok := m.rental(now)
	if !ok {
		return false
	}
	v, ok := m.d.Visitor.Pick(m.shadowNPCs(offer, now), m.d.Persona.Shop.Reach, now)
	if !ok {
		return false
	}
	r.v, r.offer, r.trip = v, offer, Trip{}
	return true
}

// shadowTrade runs the trip once the list's link went out: awaiting the list and the
// answer (Trip.Waiting), a talk to re-open the list after a silent drop, then the one
// MultiSellChoose of the offer's row (shadowChoose). A confirmed choice ends the visit,
// the next due shopRetry later; a refusal, a second silent drop or a row the bot cannot
// pay ends it with the merchant shunned.
func (m *Multisell) shadowTrade(now time.Time) (Action, bool) {
	r := &m.rent
	t := &r.trip
	if t.Waiting(now) {
		return Action{}, true
	}
	switch t.Step() {
	case Talk:
		if a, ok := m.talk(&r.v, now); ok {
			return a, true
		}
		m.giveUp(errand.Shadow, errand.StepList, errand.ReasonLost)
		r.shun(now)
		return Action{}, false
	case Listed:
		if t.Chooses() > 0 {
			m.rentalDone()
			r.end(now, shopRetry)
			return Action{}, false
		}
		if a, ok := m.shadowChoose(); ok {
			return a, true
		}
		why := errand.ReasonUnaffordable
		if t.Entry([]int32{r.offer.item}, []int32{adenaID}) == nil {
			why = errand.ReasonNotOffered
		}
		m.giveUp(errand.Shadow, errand.StepList, why)
	case Refused:
		m.giveUp(errand.Shadow, errand.StepRequest, errand.ReasonRefused)
	}
	r.shun(now)
	return Action{}, false
}

// shadowChoose is the MultiSellChoose of one unit of the offer's row on the received
// list, matched by its product and its ingredients, adena aside (Trip.Entry): only when
// the adena the list shows, the castle tax included, is paid from the adena past the
// gear tier's floor.
func (m *Multisell) shadowChoose() (Action, bool) {
	r := &m.rent
	e := r.trip.Entry([]int32{r.offer.item}, []int32{adenaID})
	if e == nil {
		return Action{}, false
	}
	var adena int64
	for _, in := range e.Ingredients {
		if in.ItemID == adenaID {
			adena += int64(in.Count)
		}
	}
	if adena > m.left() {
		return Action{}, false
	}
	return r.trip.Choose(m.d.World, e, 1)
}

// ShadowSent records a packet of the rental's visit that went out at now (the sent hook
// shadowSent): the trip moves on with it, and a talk or a link leaves the page behind.
func (m *Multisell) ShadowSent(a Action, now time.Time) {
	if !m.on() {
		return
	}
	r := &m.rent
	if !r.v.Active() || r.v.Obj() == 0 || a.Object() != r.v.Obj() {
		return
	}
	r.trip.Sent(a, now)
	if a.Kind() != botclient.ActMultiSellChoose {
		r.v.Sent(a, now)
	}
}

// ShadowPage, ShadowList, ShadowInventory and ShadowMessage take the merchant's page, a
// page of a multisell list, an InventoryUpdate and a SystemMessage for the rental's
// visit and trip.
func (m *Multisell) ShadowPage(ev botclient.NpcHtmlMessage) {
	if m.on() && m.rent.v.Active() {
		m.rent.v.Page(ev)
	}
}

func (m *Multisell) ShadowList(ev botclient.MultiSellList) {
	if m.on() && m.rent.v.Active() {
		m.rent.trip.Page(ev)
	}
}

func (m *Multisell) ShadowInventory(ev botclient.InventoryUpdate) {
	if m.on() && m.rent.v.Active() {
		m.rent.trip.Inventory(ev)
	}
}

func (m *Multisell) ShadowMessage(id int32) {
	if m.on() && m.rent.v.Active() {
		m.rent.trip.Message(id)
	}
}

// ShadowTeleported drops the visit a loading-screen teleport cut short: its merchant is
// left behind through no fault of its own, so it is not shunned, and no rest follows.
func (m *Multisell) ShadowTeleported() {
	if m == nil {
		return
	}
	r := &m.rent
	r.v, r.offer, r.trip = errand.Visit{}, shadowOffer{}, Trip{}
}

// Inspection is the worn shadow weapon's rental as an inspect read it, false for none:
// the shadow weapon worn, its mana left in minutes, the permanent weapon kept for its
// expiry (0 for none), and whether the next visit renews it. It is inspect's
// Hooks.Shadow. Off: false.
func (m *Multisell) Inspection(now time.Time) (botclient.ShadowInspection, bool) {
	if !m.on() {
		return botclient.ShadowInspection{}, false
	}
	w := m.worn()
	cur := w[botclient.SlotWeapon]
	if !m.isShadow(cur.TemplateID) {
		return botclient.ShadowInspection{}, false
	}
	return botclient.ShadowInspection{
		TemplateID: cur.TemplateID, ManaLeft: m.manaLeft(cur, now),
		Kept: m.d.Gear.KeptWeapon(&w).TemplateID, Renews: m.d.Persona.Gear.Shadow && m.renews(&w, now),
	}, true
}
