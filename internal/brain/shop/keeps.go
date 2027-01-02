package shop

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// reads are the two answers of Uses that no item changes and that each scan the
// bag: the arrows of the bow worn next (NextBowArrows) and the use meter's
// supplies. Each is read at the first item that gets that far. A reads serves one
// question, or one pass over the bag (Junk, KeepPass), and is dropped with it:
// nothing is kept between passes. The zero value has read nothing.
type reads struct {
	arrows       int32
	supplies     []usemeter.Supply
	arrowsRead   bool
	suppliesRead bool
}

// nextArrows is s.NextBowArrows, read once.
func (r *reads) nextArrows(s *Shop) int32 {
	if !r.arrowsRead {
		r.arrows, r.arrowsRead = s.NextBowArrows(), true
	}
	return r.arrows
}

// supplied reports whether template id is one of the use meter's supplies, read once.
func (r *reads) supplied(s *Shop, id int32) bool {
	if !r.suppliesRead {
		r.supplies, r.suppliesRead = s.d.Meter.Supplies(), true
	}
	return slices.ContainsFunc(r.supplies, func(sup usemeter.Supply) bool { return sup.Item == id })
}

// Junk are the stacks the bot would sell (ShopPolicy SellAt), by object id: what
// it carries unequipped, but for quest items, augmented items, what Keeps and the
// persona's keep hook keep (KeepsItem), the templates a sell window left out, a
// piece the gear errand wears next (Hooks.WearsNext), a weapon it falls back to
// (Hooks.FallsBack), a piece of the set it buys towards (Hooks.KeepsForSet) and a
// valuable (Hooks.Valuable); the piece it replaced otherwise is junk. Off: none.
func (s *Shop) Junk() map[int32]Item {
	out := make(map[int32]Item)
	if !s.on() {
		return out
	}
	h := &s.d.Hooks
	var r reads
	for id, it := range s.d.World.Inventory.Items {
		if it.Equipped || it.SubCategory == subCategoryQuest || it.Augmentation != 0 || s.keepsItem(it, &r) || s.unsellable[it.TemplateID] ||
			h.WearsNext != nil && h.WearsNext(it) || h.FallsBack != nil && h.FallsBack(it) ||
			h.KeepsForSet != nil && h.KeepsForSet(it) || h.Valuable != nil && h.Valuable(it) {
			continue
		}
		out[id] = it
	}
	return out
}

// Keeps reports whether the bot keeps item template id rather than sell it:
// adena, Shop.Keep, what it uses (Uses), and what a feature above keeps through
// the needs list: the open recipe project's scroll and chain materials, which so
// win over a valuable (D57 Q9), the workshop chain's materials, the recipe
// scrolls kept for a sale to a workshop, the crafting items kept aside for a
// party's workshop, and an item a buyer posts more for than a merchant pays
// (DH6), which so waits for its customer sale. Off: false.
func (s *Shop) Keeps(id int32) bool { return s.keeps(id, &reads{}) }

// KeepPass is Keeps for one pass over the bag: its Keeps answers as Shop.Keeps,
// reading the next bow's arrows and the supplies once for all the templates it is
// asked about. It is dropped with the pass: nothing Keeps reads may change while
// one is used.
type KeepPass struct {
	s *Shop
	r reads
}

// KeepPass is a new pass, which has read nothing.
func (s *Shop) KeepPass() *KeepPass { return &KeepPass{s: s} }

// Keeps is Shop.Keeps within the pass.
func (p *KeepPass) Keeps(id int32) bool { return p.s.keeps(id, &p.r) }

func (s *Shop) keeps(id int32, r *reads) bool {
	return s.on() && (id == adenaID || slices.Contains(s.d.Persona.Shop.Keep, id) || s.uses(id, r) || s.d.Needs.Keeps(id))
}

// Uses reports whether the bot keeps item template id for its own use: Keeps but
// adena, Shop.Keep and the list's keeps, which it keeps with no use of its own
// (the half-speed stash deposits those). It is the keep set (the Scroll of
// Escape, the resurrection scrolls, the build's buff potion, the dyes of the
// symbols drawn next, the Scroll: Recovery of its level band, the planned
// exchange's gear and crystals), the shots kept, shadow items, Potions, Shots,
// the wanted and held spellbooks, the Restock items, the arrows of the bow wielded
// and the one worn next, the enchant scrolls of a grade the bot wears, the PvP
// cures and CP potions, the reagents of its skills and the supplies of the use
// meter. Off: false.
func (s *Shop) Uses(id int32) bool { return s.uses(id, &reads{}) }

func (s *Shop) uses(id int32, r *reads) bool {
	if !s.on() {
		return false
	}
	w, p := s.d.World, s.d.Persona
	if _, shot := view.ShotTable(s.d.Travel)[id]; shot && s.d.Shots.Keeps(id) {
		return true
	}
	return s.inKeepSet(id) || view.IsShadow(s.d.Travel, id) || slices.Contains(p.Potions, id) ||
		slices.Contains(p.Shots, id) || s.books[id] || s.held[id] ||
		slices.ContainsFunc(p.Shop.Restock, func(r botclient.Restock) bool { return r.Item == id }) ||
		id == s.BowArrows() || id == r.nextArrows(s) || s.keepsScroll(id) ||
		view.KeepsPvPItem(w, p, id) || s.UsesReagent(id) || r.supplied(s, id)
}

// inKeepSet reports whether template id is in the loadout's keep set: what the
// bot buys beyond its trip targets and never sells. The Scroll of Escape is, the
// trip home, the resurrection scrolls (view.RaiseScroll), the build's buff
// potion (GearClass.BuffPotion), the dyes of the symbols the bot draws next
// until they are drawn (Hooks.PlannedDye), the Scroll: Recovery of its level
// band, and the planned exchange's gear and crystals (Hooks.ExchangeKeeps).
func (s *Shop) inKeepSet(id int32) bool {
	h := &s.d.Hooks
	return id == scrollOfEscape || view.RaiseScroll(id) ||
		id != 0 && id == view.GearClass(s.build()).BuffPotion ||
		h.PlannedDye != nil && h.PlannedDye(id) || view.KeepsRecovery(s.d.World, s.d.Persona, id) ||
		h.ExchangeKeeps != nil && h.ExchangeKeeps(id)
}

// keepsScroll reports whether template id is an enchant scroll of a grade the bot
// wears: a weapon scroll for its worn weapon's grade, an armor scroll for a worn
// armor piece's. Those are not junk, whether or not the persona enchants (botclient's
// keepsScroll reads no feature either).
func (s *Shop) keepsScroll(id int32) bool {
	weapon, grade, ok := botclient.EnchantScroll(id)
	if !ok || s.d.Travel == nil {
		return false
	}
	gear := s.d.Travel.Gear()
	for _, it := range s.d.World.Inventory.Items {
		if g, known := gear[it.TemplateID]; it.Equipped && known && g.Grade() == grade && (slotOf(it.BodySlot) == slotWeapon) == weapon {
			return true
		}
	}
	return false
}

// KeepsItem reports whether the bot keeps carried item it rather than sell, list
// or offer it: its template is kept (Keeps) or the persona's keep hook keeps it
// (Persona.Holds). It is loot's Hooks.Keeps, a superset of its own. Off: false.
func (s *Shop) KeepsItem(it Item) bool { return s.keepsItem(it, &reads{}) }

func (s *Shop) keepsItem(it Item, r *reads) bool {
	return s.on() && (s.keeps(it.TemplateID, r) || view.Hold(s.d.World, s.d.Persona, it).Keep)
}

// SellRows is the sale from window l: every junk stack it lists, whole. Junk it
// leaves out is not sellable and stays junk no more (MarkUnsellable). Off: none.
func (s *Shop) SellRows(l botwire.SellList) []botwire.SellRow {
	if !s.on() {
		return nil
	}
	junk := s.Junk()
	var rows []botwire.SellRow
	for _, it := range l.Items {
		if j, ok := junk[it.ObjectID]; ok && len(rows) < maxRows {
			rows = append(rows, botwire.SellRow{Object: it.ObjectID, Item: j.TemplateID, Count: it.Count})
			delete(junk, it.ObjectID)
		}
	}
	if len(rows) < maxRows {
		s.MarkUnsellable(junk)
	}
	return rows
}
