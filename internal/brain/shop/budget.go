package shop

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Reserve is the adena a shop visit never spends: ShopPolicy.KeepAdena, and at
// least the trip home, one Scroll of Escape at a merchant's base price, plus a
// clan member's deposit fees and a merchant's valuables deposit fees (the
// hooks). Off: 0.
func (s *Shop) Reserve() int64 {
	if !s.on() {
		return 0
	}
	r := int64(s.d.Persona.Shop.KeepAdena)
	if s.d.Travel != nil {
		r = max(r, int64(s.cheapest()[scrollOfEscape]))
	}
	if h := s.d.Hooks.MemberFees; h != nil {
		r += h()
	}
	if h := s.d.Hooks.ValuableFees; h != nil {
		r += h()
	}
	return r
}

// Floor is the adena the purchases of tier t never spend: the reserve, and for
// every tier past the supplies (workshop, project, gear, chain and comfort) at
// least GearPolicy.KeepAdena, the reserve floor that pays the next trips'
// supplies. Off: 0.
func (s *Shop) Floor(t needs.Tier) int64 {
	if !s.on() {
		return 0
	}
	if t == needs.TierSupplies {
		return s.Reserve()
	}
	return max(s.Reserve(), int64(s.d.Persona.Gear.KeepAdena))
}

// asWants turns the rows a lower package gave into wants of tier t.
func asWants[R ~struct{ Item, Count int32 }](t needs.Tier, in []R) []needs.Want {
	out := make([]needs.Want, 0, len(in))
	for _, r := range in {
		out = append(out, needs.Want{Row: needs.Row(r), Tier: t})
	}
	return out
}

// Wants are the shop's planned purchases in budget order: the supplies tier
// (the Scrolls: Recovery that lift the death penalty, the wanted spellbooks it
// lacks, by id, the restocks of its class under their minimum, in persona order,
// then the shots, the HP potion, Scrolls of Escape and cures, the arrows, the
// reagents and the Extra supplies, then the rows the features above add to the
// supplies tier of the needs list, the party's raise scrolls as riders), then
// the list's workshop, project, gear and chain tiers, then, with comfort asked
// and ShopPolicy.Comfort on, the comfort tier (comfortWants) and the list's
// comfort rows. The order inside a
// tier past the supplies is the list's: by the provider's layer. Off: none.
func (s *Shop) Wants(comfort bool) []needs.Want {
	if !s.on() {
		return nil
	}
	p := &s.d.Persona.Shop
	w := s.d.World
	var out []needs.Want
	// Lifting the death penalty comes first (#491).
	out = append(out, asWants(needs.TierSupplies, s.d.Deathpenalty.Wants())...)
	if p.Books {
		var books []needs.Row
		for id := range s.books {
			if s.carried(id) == 0 {
				books = append(books, needs.Row{Item: id, Count: 1})
			}
		}
		slices.SortFunc(books, func(a, b needs.Row) int { return int(a.Item - b.Item) })
		out = append(out, asWants(needs.TierSupplies, books)...)
	}
	table := view.ShotTable(s.d.Travel)
	for _, r := range p.Restock {
		if _, shot := table[r.Item]; !r.For.Fits(w.Self.ClassID) || shot && !s.d.Shots.Usable(r.Item) {
			continue
		}
		if have := s.carried(r.Item); have < r.Min && r.Max > have {
			out = append(out, needs.Want{Row: needs.Row{Item: r.Item, Count: r.Max - have}, Tier: needs.TierSupplies})
		}
	}
	out = append(out, asWants(needs.TierSupplies, s.d.Shots.Wants())...)
	out = append(out, asWants(needs.TierSupplies, s.d.Meter.Wants())...)
	out = append(out, asWants(needs.TierSupplies, s.ArrowWants())...)
	out = append(out, asWants(needs.TierSupplies, s.ReagentWants())...)
	out = append(out, asWants(needs.TierSupplies, s.extraWants())...)
	// The list is sorted by tier: its supplies rows (the riders) follow the
	// shop's own, the tiers past them keep the list's order.
	listed := s.d.Needs.Wants()
	for _, x := range listed {
		if x.Tier < needs.TierComfort {
			out = append(out, x)
		}
	}
	if comfort && s.d.Persona.Shop.Comfort {
		out = append(out, asWants(needs.TierComfort, s.comfortWants())...)
		for _, x := range listed {
			if x.Tier == needs.TierComfort {
				out = append(out, x)
			}
		}
	}
	return out
}

// ShopWants are the items the bot buys now and how many: the supplies, project,
// gear and chain tiers of Wants, in order. The comfort tier never makes a visit
// due nor opens a list: it only tops up what a window opened anyway sells
// (BuyRows). Unless anyAdena, only what the bot's adena past its tier's floor
// (for the project tier, its ProjectShare of it) buys one of at a merchant's
// base price is listed. Off: none.
func (s *Shop) ShopWants(anyAdena bool) []botwire.BuyRow {
	var out []botwire.BuyRow
	for _, w := range s.DueWants(anyAdena) {
		out = append(out, botwire.BuyRow{Item: w.Item, Count: w.Count})
	}
	return out
}

// DueWants are ShopWants with their tiers, in budget order; none when every one
// is a rider (a want that makes no visit due on its own). An item no merchant
// sells the bot (sold) is left out (#1640): the Sales Cat (31075) has no spawn, so
// what only its lists name, a recipe project's lacks among them, is no merchant's
// buy. So is one whose buy the server refused, while it is held (failed), and, unless
// anyAdena, one the bag has no load or slot for (room.takes). Off: none.
func (s *Shop) DueWants(anyAdena bool) []needs.Want {
	if !s.on() {
		return nil
	}
	adena := int64(s.carried(adenaID))
	var out []needs.Want
	room := s.room()
	for _, w := range s.Wants(false) {
		if s.d.Travel != nil && !s.sold(w.Item) || s.refused[w.Item].held(s.at) || !anyAdena && !room.takes(s, w) {
			continue
		}
		if !anyAdena && s.d.Travel != nil {
			price := s.cheapest()[w.Item]
			left := adena - s.Floor(w.Tier)
			if w.Tier == needs.TierProject {
				left = view.ProjectShare(s.d.Persona, left)
			}
			if int64(price) > left {
				continue
			}
		}
		out = append(out, w)
	}
	if !slices.ContainsFunc(out, func(w needs.Want) bool { return !w.Rider }) {
		return nil
	}
	return out
}

// sold reports whether a merchant sells the bot item: a spawned one
// (TravelMap.SpawnedSold), or one in sight, which start visits spawn or not.
func (s *Shop) sold(item int32) bool {
	if s.d.Travel.SpawnedSold()[item] {
		return true
	}
	shops := s.d.Travel.Shops()
	for _, o := range s.d.World.Objects {
		if o.Kind == botclient.KindNPC && !o.Dead && anySells(shops[o.NPCID], []int32{item}) {
			return true
		}
	}
	return false
}

// ListWanted reports whether buylist listID of merchant npcID sells an item the
// bot wants now. Off: false.
func (s *Shop) ListWanted(npcID, listID int32) bool {
	if !s.on() || s.d.Travel == nil {
		return false
	}
	want := s.ShopWants(true)
	for _, l := range s.d.Travel.Shops()[npcID] {
		if l.ID() == listID {
			return slices.ContainsFunc(want, func(r botwire.BuyRow) bool { _, ok := l.Sells(r.Item); return ok })
		}
	}
	return false
}

// Piece reports whether id is a weapon or armor template (wearable, or one that
// crystallizes), which never stacks: merchants sell it a row a unit (BuyRows).
// Off: false.
func (s *Shop) Piece(id int32) bool {
	if s == nil || s.d.Travel == nil {
		return false
	}
	m := s.d.Travel
	if m.Stackable()[id] {
		return false
	}
	_, gear := m.Gear()[id]
	return gear || m.Crystals()[id].Count() > 0
}

// gearSlot is the paperdoll slot a gear template fills: botclient's GearSlot
// (the gear package takes the same one, so the shop keeps no copy of its table).
type gearSlot = botclient.GearSlot

const (
	slotNone   = botclient.SlotNone
	slotWeapon = botclient.SlotWeapon
	slotShield = botclient.SlotShield
	slotBody   = botclient.SlotBody
	slotLegs   = botclient.SlotLegs
	slotHead   = botclient.SlotHead
	slotGloves = botclient.SlotGloves
	slotFeet   = botclient.SlotFeet
	slotNeck   = botclient.SlotNeck
	slotEar    = botclient.SlotEar
	slotFinger = botclient.SlotFinger
	slotCount  = botclient.SlotCount
)

// slotOf is the gear slot of body part mask part (botclient.SlotOf).
func slotOf(part int32) gearSlot { return botclient.SlotOf(part) }

// gearPart is the body part mask of wearable template id, if the travel map
// knows it.
func (s *Shop) gearPart(id int32) (int32, bool) {
	if s.d.Travel == nil {
		return 0, false
	}
	g, ok := s.d.Travel.Gear()[id]
	return g.Part(), ok
}

// BuyRows is the purchase from window l, the budget spent tier by tier: per
// wanted item it sells at a price, as many as the window's stock and the adena
// past the tier's floor allow, the project tier's rows together at most its
// ProjectShare percent of the adena past its floor when it starts; of the gear,
// the first piece per slot, a bow followed by its arrows (ArrowRow) unless
// already wanted, and a piece of the planned set (GearGoal) only with the rest
// of the set still paid at its cheapest base price, wherever it is sold (but for
// a piece of the slot the open project's product fills, Hooks.Unsaved); a whole
// row in full only, leaving its keep; a piece (a weapon or armor) a row a unit.
// The rows stay within the load and the slots the server allows the purchase
// (room), and name no item held after a refused buy (failed).
// The comfort tier is skipped while the visit saves for the gear goal, or in the
// grade jump's window for the jump goal (Hooks.JumpGoal), never for a piece of
// the slot the open project's product fills, and tops up nothing an earlier row
// bought. Off: none.
func (s *Shop) BuyRows(l botwire.BuyList) []botwire.BuyRow {
	if !s.on() {
		return nil
	}
	h := &s.d.Hooks
	var spent int64
	var rows []botwire.BuyRow
	var bought [slotCount]bool
	wants := s.Wants(true)
	var goal, set []int32
	if h.GearGoal != nil {
		goal, set = h.GearGoal()
	}
	if h.JumpGoal != nil {
		if jump := h.JumpGoal(); len(jump) > 0 {
			goal = jump
		}
	}
	// saved: the planned set's pieces the rest reserve holds.
	goal, saved := s.unsaved(goal), s.unsaved(set)
	share := int64(-1) // the project tier's adena left, set at its first row
	room := s.room()   // the load and slots the rows before this one leave
	checked, saving := false, false
	for i := 0; i < len(wants); i++ {
		w := wants[i]
		t := w.Tier
		if t == needs.TierComfort {
			if !checked {
				checked = true
				left := int64(l.Money) - spent - s.Floor(needs.TierComfort)
				saving = s.saves(goal, left, rows)
			}
			if saving || slices.ContainsFunc(rows, func(r botwire.BuyRow) bool { return r.Item == w.Item }) {
				continue
			}
		}
		slot := slotNone
		if part, ok := s.gearPart(w.Item); ok && !w.Ingredient {
			if slot = slotOf(part); bought[slot] {
				continue
			}
			t = max(t, needs.TierGear)
		}
		var rest int64 // the planned set's pieces still to buy after this one
		if slices.Contains(set, w.Item) {
			for _, id := range saved {
				if id != w.Item && !slices.ContainsFunc(rows, func(r botwire.BuyRow) bool { return r.Item == id }) {
					rest += int64(s.cheapest()[id])
				}
			}
		}
		j := slices.IndexFunc(l.Items, func(it botwire.ShopItem) bool { return it.TemplateID == w.Item })
		if j < 0 || l.Items[j].Price <= 0 || s.refused[w.Item].held(s.at) {
			continue
		}
		it := l.Items[j]
		n := int64(w.Count)
		if it.Count > 0 {
			n = min(n, int64(it.Count))
		}
		n = min(n, (int64(l.Money)-spent-s.Floor(t)-rest-w.Keep)/int64(it.Price))
		// The server refuses a row of more than one of a non-stackable item
		// (merchant.Service.Buy, BuyQuantityExceeded): a piece goes a row a
		// unit, as many as the request's rows still allow.
		piece := s.Piece(w.Item)
		if piece {
			n = min(n, int64(maxRows-len(rows)))
		}
		if w.Tier == needs.TierProject {
			if share < 0 {
				share = view.ProjectShare(s.d.Persona, int64(l.Money)-spent-s.Floor(needs.TierProject))
			}
			n = min(n, share/int64(it.Price))
		}
		n = room.fit(s, w.Item, n)
		if n < 1 || w.Whole && n < int64(w.Count) {
			continue
		}
		if w.Tier == needs.TierProject {
			share -= n * int64(it.Price)
		}
		bought[slot] = true
		spent += n * int64(it.Price)
		room.take(s, w.Item, n)
		if piece {
			for range n {
				rows = append(rows, botwire.BuyRow{Item: w.Item, Count: 1})
			}
		} else {
			rows = append(rows, botwire.BuyRow{Item: w.Item, Count: int32(n)})
		}
		if slot == slotWeapon {
			r, ok := s.ArrowRow(s.d.Travel.Arrows()[w.Item])
			if ok && !slices.ContainsFunc(wants, func(x needs.Want) bool { return x.Item == r.Item }) {
				wants = slices.Insert(wants, i+1, needs.Want{Row: r, Tier: needs.TierSupplies})
			}
		}
		if len(rows) == maxRows {
			break
		}
	}
	return rows
}

// unsaved is goal less its pieces of the slot the open project's product fills.
func (s *Shop) unsaved(goal []int32) []int32 {
	if s.d.Hooks.Unsaved == nil {
		return goal
	}
	return s.d.Hooks.Unsaved(goal)
}

// saves reports whether a visit that bought rows saves for gear goal, so it
// skips the comfort tier: part of the goal is not among rows and left, the adena
// past the reserve floor, has the adena that part still takes (Hooks.Spend)
// within reach (GearPolicy.SaveFrom).
func (s *Shop) saves(goal []int32, left int64, rows []botwire.BuyRow) bool {
	var rest []int32
	for _, id := range goal {
		if !slices.ContainsFunc(rows, func(r botwire.BuyRow) bool { return r.Item == id }) {
			rest = append(rest, id)
		}
	}
	if len(rest) == 0 {
		return false
	}
	var price int64
	if s.d.Hooks.Spend != nil {
		price = s.d.Hooks.Spend(rest)
	}
	return view.Reaches(s.d.Persona, price, left)
}

// extraWants are the Extra supplies (SupplyPolicy.Extra) the shop errand buys
// after the bot's own.
func (s *Shop) extraWants() []usemeter.Row {
	var out []usemeter.Row
	for _, sup := range s.d.Meter.Supplies() {
		if r, ok := s.d.Meter.RefillRow(sup); ok && sup.Extra {
			out = append(out, r)
		}
	}
	return out
}

// comfortWants are the comfort tier's purchases (ShopPolicy.Comfort): the bot's
// own supplies the use meter sizes (the HP potion, the Scrolls of Escape and
// shots without a ShotStock Max), each from a spawned merchant and topped up to
// its trip target where the supplies tier, buying only under Refill percent, left
// it short; then the build's buff potion.
func (s *Shop) comfortWants() []usemeter.Row {
	if !s.d.Persona.Shop.Comfort {
		return nil
	}
	fixedShots := view.ShotStock(s.d.World, s.d.Persona).Max != 0
	table := view.ShotTable(s.d.Travel)
	var out []usemeter.Row
	for _, sup := range s.d.Meter.Supplies() {
		if _, shot := table[sup.Item]; sup.Extra || shot && fixedShots {
			continue
		}
		if _, ok := view.RestockOf(s.d.World, s.d.Persona, sup.Item); ok || s.d.Travel != nil && !s.d.Travel.SpawnedSold()[sup.Item] {
			continue
		}
		if have := s.carried(sup.Item); have < sup.Count {
			out = append(out, usemeter.Row{Item: sup.Item, Count: sup.Count - have})
		}
	}
	if r, ok := s.d.Buffs.PotionRow(); ok {
		out = append(out, r)
	}
	return out
}
