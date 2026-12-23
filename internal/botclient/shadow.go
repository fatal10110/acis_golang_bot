package botclient

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The shadow weapon rental (MS3, docs/multisell.md section 3, D58): a bot
// with no permanent weapon upgrade affordable or within reach rents a
// shadow weapon from a merchant's Multisell_Shadow list (319463001-3 by
// the talker's level), wears it while its mana lasts, keeps the permanent
// weapon it replaced and wears that one again once the server destroys
// the shadow weapon at 0 mana (S/task/shadowitem.go). A shadow weapon is
// never sold, crystallized, saved for or bought into the reserve: it is
// paid from the adena past the gear tier's floor.
//
// Pacing: the talk goes through the visit's interact path (visitClicks);
// the two links through the bypass gate (gateBypass, bypassGap); the one
// MultiSellChoose of a visit through the multisell gate (gateMultiSell,
// multiSellGap above the server's MultisellDelay). A visit is shopRetry
// from the last, shadowRest after one that rented nothing.

// shadowRest is how long the rental rests after a visit that rented
// nothing (a refusal, a list that never came, a merchant not there): a
// supply trip it sent to town does not go again at once (gearTown).
const shadowRest = 30 * time.Minute

// shadowOffer is a shadow weapon the rental rents: the row of a
// Multisell_Shadow list the bot's level opens that makes it for adena
// alone, and the row's adena before the castle tax.
type shadowOffer struct {
	item  int32
	src   MultisellSource
	price int64
}

// shadowErrand is the rental's visit to a merchant opening a shadow list
// (rule 9 errand "shadow"). It is owned by the brain goroutine.
type shadowErrand struct {
	v     npcVisit
	offer shadowOffer
	// trip is the multisell trip to the offer's list, started on the
	// merchant's first page.
	trip multisellTrip
	// restUntil is when the next visit may start.
	restUntil time.Time
	// shunned are the merchants, by template id, not at their spawn or
	// whose page lacked the link, until a time.
	shunned holds[int32]
	// manaAt is when the ManaLeft of each carried shadow item, by object
	// id, was reported: the server sends no update while it ticks
	// (S/task/shadowitem.go), so the bot counts the minutes worn since.
	manaAt map[int32]time.Time
}

// end ends the visit; the next is due no sooner than rest from now.
func (r *shadowErrand) end(now time.Time, rest time.Duration) {
	r.v, r.offer, r.trip = npcVisit{}, shadowOffer{}, multisellTrip{}
	r.restUntil = now.Add(rest)
}

// shun ends the visit and leaves its merchant alone for visitShunFor.
func (r *shadowErrand) shun(now time.Time) {
	r.shunned.set(r.v.npcID, now.Add(visitShunFor))
	r.end(now, shadowRest)
}

// sent records a packet of the visit that went out at now: the trip
// moves on with it (multisellTrip.sent), and a talk or a link leaves the
// page behind.
func (r *shadowErrand) sent(a Action, now time.Time) {
	if !r.v.active() || r.v.obj == 0 || a.object != r.v.obj {
		return
	}
	r.trip.sent(a, now)
	if a.kind != ActMultiSellChoose {
		r.v.sent(a, now)
	}
}

// indexShadowWeapons are the shadow weapon templates (a mana Duration) of
// a type a class wields, as the gear errand weighs them (GearItem): they
// are left out of the gear index, which ranks permanent pieces only.
func indexShadowWeapons(items map[int32]datapack.Item) map[int32]GearItem {
	out := make(map[int32]GearItem)
	for id, it := range items {
		part, ok := bodyParts[it.BodyPart]
		if !ok || it.Duration <= 0 || it.Conditional || slotOf(part) != slotWeapon {
			continue
		}
		if kind, ok := weaponKind(it); ok {
			out[id] = GearItem{part: part, kind: kind, grade: int32(it.Grade), tmpl: it}
		}
	}
	return out
}

// WornTemplate is the template of item id as the gear model dresses a build
// with it: a gear piece's, or a shadow weapon's (a mana Duration, kept apart
// from the gear index which ranks permanent pieces), so a shadow weapon worn
// is valued as the weapon it is, not as bare hands.
func (t *TravelMap) WornTemplate(id int32) (datapack.Item, bool) {
	if g, ok := t.gear[id]; ok {
		return g.tmpl, true
	}
	g, ok := t.shadowWeapons[id]
	return g.tmpl, ok
}

// isShadow reports whether template id is a shadow item.
func (b *Brain) isShadow(id int32) bool {
	return b.cfg.Travel != nil && b.cfg.Travel.shadows[id]
}

// shadowGear is shadow weapon template id as the gear errand weighs it.
func (b *Brain) shadowGear(id int32) (GearItem, bool) {
	if b.cfg.Travel == nil {
		return GearItem{}, false
	}
	g, ok := b.cfg.Travel.shadowWeapons[id]
	return g, ok
}

// keptWeapon is the permanent weapon a worn shadow weapon replaced, the
// one the gear errand wears again at its expiry: the best carried weapon
// it would wear in an empty weapon slot (ruleGear's order), the zero Item
// for none. It is never junk, sold, listed or offered (fallsBack).
func (b *Brain) keptWeapon(w *Worn) Item {
	bare := *w
	bare[slotWeapon] = Item{}
	class := b.gearClass()
	var best Item
	var bestG GearItem
	for _, it := range b.world.Inventory.Items {
		g, ok := b.gearItem(it.TemplateID)
		if !ok || slotOf(g.part) != slotWeapon || !b.upgrade(it, &bare) {
			continue
		}
		if best.ObjectID == 0 || cmp.Or(cmp.Compare(b.pieceScore(&bare, &bestG, best), b.pieceScore(&bare, &g, it)), cmp.Compare(class.WeaponRank(g.kind), class.WeaponRank(bestG.kind)), cmp.Compare(it.ObjectID, best.ObjectID)) < 0 {
			best, bestG = it, g
		}
	}
	return best
}

// permanentWorn is w with a worn shadow weapon replaced by the permanent
// weapon it replaced (keptWeapon), unworn as it is.
func (b *Brain) permanentWorn(w *Worn) Worn {
	out := *w
	if b.isShadow(w[slotWeapon].TemplateID) {
		out[slotWeapon] = b.keptWeapon(w)
	}
	return out
}

// shadowWears reports whether the gear errand wears carried shadow weapon
// it over the permanent weapons in w (permanentWorn): not worn, of a type
// the class wields, of a grade it wears, never refused, and beating the
// permanent weapon by the gear errand's weighing (beatsAs).
func (b *Brain) shadowWears(it Item, w *Worn) bool {
	g, ok := b.shadowGear(it.TemplateID)
	if !ok || it.Equipped || !b.persona.Gear.Equip || !slices.Contains(b.gearClass().Weapons, g.kind) {
		return false
	}
	return b.beatsAs(it, g, w, true)
}

// shadowToWear is the carried shadow weapon the gear errand wears now
// (shadowNext), the zero Item for none or for a bow the bot carries no
// arrows of (bowWaits): it stays carried until the shop errand has bought
// them (arrowWants, nextBowArrows).
func (b *Brain) shadowToWear(w *Worn) Item {
	if it := b.shadowNext(w); it.ObjectID != 0 && !b.bowWaits(it) {
		return it
	}
	return Item{}
}

// shadowNext is the carried shadow weapon the gear errand wears next, its
// arrows aside, the zero Item for none: none while one is worn (its
// renewal waits for its expiry, and each equip after the first costs a
// minute of mana), else the best one that beats the worn permanent weapon
// (shadowWears).
func (b *Brain) shadowNext(w *Worn) Item {
	if b.isShadow(w[slotWeapon].TemplateID) {
		return Item{}
	}
	var best Item
	var bestScore float64
	for _, it := range b.world.Inventory.Items {
		if !b.shadowWears(it, w) {
			continue
		}
		g, _ := b.shadowGear(it.TemplateID)
		if s := b.pieceScore(w, &g, it); best.ObjectID == 0 || s > bestScore || s == bestScore && it.ObjectID < best.ObjectID {
			best, bestScore = it, s
		}
	}
	return best
}

// keptOverShadow is the permanent weapon kept for the expiry of the
// shadow weapon worn in w (keptWeapon) when it beats the shadow weapon
// itself, by score (pieceScore: each charged with the shot the bot can keep
// it charged with; without the model, the shot factor, shotValues), the
// zero Item otherwise:
// a permanent upgrade puts the rental away. One beating only the weapon it
// replaces is kept, worn at the expiry.
func (b *Brain) keptOverShadow(w *Worn) Item {
	cur := w[slotWeapon]
	sg, ok := b.shadowGear(cur.TemplateID)
	if !ok {
		return Item{}
	}
	k := b.keptWeapon(w)
	g, ok := b.gearItem(k.TemplateID)
	if !ok || b.bowWaits(k) {
		return Item{}
	}
	gs, cs := b.pieceScore(w, &g, k), b.pieceScore(w, &sg, cur)
	if gain, value := b.shotValues(k.TemplateID, cur.TemplateID, gs, cs, gs, cs, true); gain <= value {
		return Item{}
	}
	return k
}

// shadowsHeld counts the live shadow weapons the bot holds: the one worn
// and the carried ones the gear errand would wear over the permanent
// weapon (shadowWears). One a permanent upgrade put away stays carried,
// unsellable, and counts no more.
func (b *Brain) shadowsHeld(w *Worn) int {
	perm := b.permanentWorn(w)
	n := 0
	for _, it := range b.world.Inventory.Items {
		if it.Equipped && b.isShadow(it.TemplateID) && slotOf(it.BodySlot) == slotWeapon || b.shadowWears(it, &perm) {
			n++
		}
	}
	return n
}

// manaLeft is how many minutes of mana carried shadow item it has left at
// now: the ManaLeft last reported, less the minutes since while it is
// worn (the server decays it only then, one second a second).
func (b *Brain) manaLeft(it Item, now time.Time) int32 {
	at, ok := b.shadow.manaAt[it.ObjectID]
	if !ok || !it.Equipped || it.ManaLeft < 0 {
		return it.ManaLeft
	}
	return max(it.ManaLeft-int32(now.Sub(at)/time.Minute), 0)
}

// shadowSeen notes when the ManaLeft of each shadow item an ItemList or
// InventoryUpdate reports came (manaLeft).
func (b *Brain) shadowSeen(ev Event, now time.Time) {
	r := &b.shadow
	note := func(it Item) {
		if b.isShadow(it.TemplateID) && it.ManaLeft >= 0 {
			if r.manaAt == nil {
				r.manaAt = make(map[int32]time.Time)
			}
			r.manaAt[it.ObjectID] = now
		}
	}
	switch e := ev.(type) {
	case ItemList:
		clear(r.manaAt)
		for _, it := range e.Items {
			note(it)
		}
	case InventoryUpdate:
		for _, c := range e.Changes {
			if c.State == ItemRemoved {
				delete(r.manaAt, c.Item.ObjectID)
				continue
			}
			note(c.Item)
		}
	}
}

// renews reports whether a worn shadow weapon is due for renewal at now:
// its mana left (manaLeft) is under GearPolicy.ShadowRenew, the expected
// time until the bot's next visit.
func (b *Brain) renews(w *Worn, now time.Time) bool {
	cur := w[slotWeapon]
	return b.isShadow(cur.TemplateID) && b.manaLeft(cur, now) < b.persona.Gear.ShadowRenew
}

// weaponNear reports whether a permanent weapon upgrade is carried, or is
// affordable or within reach (reaches) from the adena past the gear
// tier's floor: a weapon of the gear plan (gearPlan) or of the grade
// jump's goal (jumpGoal), both weighed against the permanent weapon (a
// worn shadow weapon weighs as the one it replaced, beatsAs).
func (b *Brain) weaponNear(w *Worn) bool {
	for _, it := range b.world.Inventory.Items {
		if g, ok := b.gearItem(it.TemplateID); ok && slotOf(g.part) == slotWeapon && b.upgrade(it, w) {
			return true
		}
	}
	left := int64(b.carried(adenaID)) - b.floor(tierGear)
	ids, _ := b.gearPlan()
	for _, id := range slices.Concat(ids, b.jumpGoal()) {
		if g, ok := b.gearItem(id); ok && slotOf(g.part) == slotWeapon {
			if p, ok := b.pieceSpend(id); ok && (p <= left || b.reaches(p, left)) {
				return true
			}
		}
	}
	return false
}

// InBand reports whether reach r opens its list to a talker of level.
func (r MultisellReach) InBand(level int32) bool {
	return (r.minLevel == 0 || int(level) >= r.minLevel) && (r.maxLevel == 0 || int(level) <= r.maxLevel)
}

// rowAdena is the adena multisell row row takes before the castle tax, and
// whether it takes adena alone: the exchange lists that take coupons are
// left out (docs/multisell.md section 2).
func rowAdena(row datapack.MultisellRow) (int64, bool) {
	var price int64
	for _, in := range row.Ingredients {
		switch {
		case in.ItemID != adenaID:
			return 0, false
		case !in.TaxIngredient:
			price += int64(in.Count)
		}
	}
	return price, price > 0 && len(row.Products) == 1 && row.Products[0].Count == 1
}

// rental is the shadow weapon the bot rents now (docs/multisell.md section
// 3, D58), false for none: with GearPolicy.Shadow and Equip, holding no
// live shadow weapon (shadowsHeld), or only the worn one due for renewal
// (renews); with no permanent weapon upgrade near (weaponNear); the best
// shadow weapon, by score, that beats the permanent weapon (shadowWears)
// and is no bow the shop errand never buys the arrows of (unarmedBow),
// offered for adena alone on a list a spawned merchant opens at the bot's
// level, its price before the castle tax paid from the adena past the
// gear tier's floor and its weight under the half-speed band (loadFits).
// The cheapest row breaks a tie. It is never saved for.
func (b *Brain) rental(now time.Time) (shadowOffer, bool) {
	p, m := &b.persona.Gear, b.cfg.Travel
	if !p.Shadow || !p.Equip || m == nil || len(m.shadowWeapons) == 0 {
		return shadowOffer{}, false
	}
	w := b.worn()
	switch held := b.shadowsHeld(&w); {
	case held == 0:
	case held == 1 && b.renews(&w, now):
	default:
		return shadowOffer{}, false
	}
	perm := b.permanentWorn(&w)
	if b.weaponNear(&perm) {
		return shadowOffer{}, false
	}
	left := int64(b.carried(adenaID)) - b.floor(tierGear)
	level := b.world.Self.Level
	var best shadowOffer
	var bestScore float64
	for _, id := range slices.Sorted(maps.Keys(m.shadowWeapons)) {
		it := Item{TemplateID: id}
		if !b.shadowWears(it, &perm) || b.unarmedBow(id) || !b.loadFits(buyRow{Item: id, Count: 1}) {
			continue
		}
		g := m.shadowWeapons[id]
		score := b.pieceScore(&perm, &g, it)
		for _, src := range m.MultisellSources(id) {
			price, ok := rowAdena(src.list.rows[src.entry])
			if !ok || price > left || !slices.ContainsFunc(src.list.reach, func(r MultisellReach) bool { return r.InBand(level) }) {
				continue
			}
			if best.item == 0 || score > bestScore || score == bestScore && price < best.price {
				best, bestScore = shadowOffer{item: id, src: src, price: price}, score
			}
		}
	}
	return best, best.item != 0
}

// ruleShadow is a rule 9 errand after the shop errand (docs/multisell.md
// section 4: supplies and gear buys first, then the multisell trip): with
// a rental due (rental) and a merchant opening its list within Shop.Reach,
// the bot walks there, talks, follows the page's links to the list
// (Multisell_Shadow, then the list of its level), and chooses the row
// making the weapon for adena alone, the castle tax included in what it
// pays from the adena past the gear tier's floor. One rental a visit; the
// gear errand wears it (shadowToWear).
func (b *Brain) ruleShadow(now time.Time) (Action, bool) {
	r := &b.shadow
	if b.world.Self.InCombat || (!r.v.active() && !b.startShadow(now)) {
		return Action{}, false
	}
	v, t := &r.v, &r.trip
	if t.step != msNone && t.step != msPath {
		return b.shadowTrade(now)
	}
	if v.opened {
		if t.step == msNone {
			reach, ok := b.shadowReach(v.npcID)
			if !ok {
				b.giveUp(errandShadow, stepPage, reasonNotOffered, now)
				r.shun(now)
				return Action{}, false
			}
			t.start(v.obj, r.offer.src.list.id, reach.bypasses)
		}
		if cmd := t.link(b.world.Dialog); cmd != "" {
			return bypassTo(v.obj, npcBypass(v.obj, cmd)), true
		}
		// The page lacks the link: the merchant does not rent to this
		// bot (a level the list's page left behind, another page).
		b.giveUp(errandShadow, stepPage, reasonNoLink, now)
		r.shun(now)
		return Action{}, false
	}
	if t.hop > 0 {
		if now.Before(v.waitUntil) {
			return Action{}, true
		}
		b.giveUp(errandShadow, stepLink, reasonUnanswered, now)
		r.shun(now)
		return Action{}, false
	}
	a, ok := b.approach(v, now)
	if !ok {
		b.giveUp(errandShadow, stepTalk, v.why, now)
		r.shun(now)
		return Action{}, false
	}
	return a, true
}

// shadowReach is how merchant npcID opens the offer's list at the bot's
// level.
func (b *Brain) shadowReach(npcID int32) (MultisellReach, bool) {
	level := b.world.Self.Level
	for _, r := range b.shadow.offer.src.list.reach {
		if r.npc == npcID && r.InBand(level) {
			return r, true
		}
	}
	return MultisellReach{}, false
}

// startShadow starts a visit when a rental is due (rental) and its rest is
// over: to the nearest merchant opening the offer's list at the bot's
// level, in sight or spawned within Shop.Reach (pickVisit), its shunned
// merchants left out. It reports whether it started one.
func (b *Brain) startShadow(now time.Time) bool {
	r := &b.shadow
	if now.Before(r.restUntil) {
		return false
	}
	offer, ok := b.rental(now)
	if !ok {
		return false
	}
	level := b.world.Self.Level
	var npcs []int32
	for _, reach := range offer.src.list.reach {
		if reach.InBand(level) && !r.shunned.held(reach.npc, now) {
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

// shadowTrade runs the trip once the list's link went out: awaiting the
// list and the answer (multisellTrip.waiting), a talk to re-open the list
// after a silent drop, then the one MultiSellChoose of the offer's row
// (shadowChoose). A confirmed choice ends the visit, the next due
// shopRetry later; a refusal, a second silent drop or a row the bot cannot
// pay ends it with the merchant shunned.
func (b *Brain) shadowTrade(now time.Time) (Action, bool) {
	r := &b.shadow
	t := &r.trip
	if t.waiting(now) {
		return Action{}, true
	}
	switch t.step {
	case msTalk:
		o := b.world.Object(r.v.obj)
		if o == nil || o.Dead || b.world.Target != r.v.obj {
			b.giveUp(errandShadow, stepList, reasonLost, now)
			r.shun(now)
			return Action{}, false
		}
		b.walk.talking(o.Position(now), now)
		return talkAction(r.v.obj, b.world.Self.Position(now)), true
	case msListed:
		if t.chooses > 0 {
			b.rentalDone()
			r.end(now, shopRetry)
			return Action{}, false
		}
		if a, ok := b.shadowChoose(); ok {
			return a, true
		}
		why := reasonUnaffordable
		if t.entry([]int32{r.offer.item}, []int32{adenaID}) == nil {
			why = reasonNotOffered
		}
		b.giveUp(errandShadow, stepList, why, now)
	case msRefused:
		b.giveUp(errandShadow, stepRequest, reasonRefused, now)
	}
	r.shun(now)
	return Action{}, false
}

// shadowChoose is the MultiSellChoose of one unit of the offer's row on
// the received list, matched by its product and its ingredients, adena
// aside (multisellTrip.entry): only when the adena the list shows, the
// castle tax included, is paid from the adena past the gear tier's floor.
func (b *Brain) shadowChoose() (Action, bool) {
	r := &b.shadow
	e := r.trip.entry([]int32{r.offer.item}, []int32{adenaID})
	if e == nil {
		return Action{}, false
	}
	var adena int64
	for _, in := range e.Ingredients {
		if in.ItemID == adenaID {
			adena += int64(in.Count)
		}
	}
	if adena > int64(b.carried(adenaID))-b.floor(tierGear) {
		return Action{}, false
	}
	return b.tripChoose(&r.trip, e, 1)
}

// shadowPage, shadowList, shadowInventory and shadowMessage take the
// merchant's page, a page of a multisell list, an InventoryUpdate and a
// SystemMessage for the rental's visit and trip.
func (b *Brain) shadowPage(ev NpcHtmlMessage) {
	if r := &b.shadow; r.v.active() {
		r.v.page(ev)
	}
}

func (b *Brain) shadowList(ev MultiSellList) {
	if r := &b.shadow; r.v.active() {
		r.trip.page(ev)
	}
}

func (b *Brain) shadowInventory(ev InventoryUpdate) {
	if r := &b.shadow; r.v.active() {
		r.trip.inventory(ev)
	}
}

func (b *Brain) shadowMessage(id int32) {
	if r := &b.shadow; r.v.active() {
		r.trip.message(id)
	}
}

// shadowTeleported drops the visit a loading-screen teleport cut short:
// its merchant is left behind through no fault of its own, so it is not
// shunned, and no rest follows.
func (b *Brain) shadowTeleported() {
	r := &b.shadow
	r.v, r.offer, r.trip = npcVisit{}, shadowOffer{}, multisellTrip{}
}

// ShadowInspection is a bot's shadow weapon rental (docs/multisell.md
// section 3) as an inspect read it: the shadow weapon worn, its mana left
// in minutes, the permanent weapon kept for its expiry (0 for none), and
// whether the next visit renews it.
type ShadowInspection struct {
	TemplateID int32
	ManaLeft   int32
	Kept       int32
	Renews     bool
}

// shadowInspection is the worn shadow weapon's rental, false for none.
func (b *Brain) shadowInspection(now time.Time) (ShadowInspection, bool) {
	w := b.worn()
	cur := w[slotWeapon]
	if !b.isShadow(cur.TemplateID) {
		return ShadowInspection{}, false
	}
	return ShadowInspection{
		TemplateID: cur.TemplateID, ManaLeft: b.manaLeft(cur, now),
		Kept: b.keptWeapon(&w).TemplateID, Renews: b.persona.Gear.Shadow && b.renews(&w, now),
	}, true
}
