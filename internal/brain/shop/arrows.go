package shop

import (
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// BowArrows is the arrow template the bow the bot wields shoots; 0 when it
// wields none, or the travel map knows no arrow of its grade. The bot only
// carries them: the server arms the bow with them by itself, when the bow is
// equipped or at the next attack (itemcontainer/inventory.go pullOffHandLocked,
// attack/controller.go CheckAndEquipArrows), and answers a UseItem of arrows
// with ActionFailed (network/inventory.go useOffHandItem). Off: 0.
func (s *Shop) BowArrows() int32 {
	if !s.on() || s.d.Travel == nil {
		return 0
	}
	for _, it := range s.d.World.Inventory.Items {
		if !it.Equipped {
			continue
		}
		if id, ok := s.d.Travel.Arrows()[it.TemplateID]; ok {
			return id
		}
	}
	return 0
}

// NextBowArrows is the arrow template of the bow the gear errand wears next,
// when it is a bow; 0 otherwise. A carried shadow weapon it wears
// (Hooks.ShadowNext) goes before a permanent one (Hooks.NextWeapon), as in the
// gear errand's rule. Off: 0.
func (s *Shop) NextBowArrows() int32 {
	if !s.on() || s.d.Travel == nil {
		return 0
	}
	var next Item
	if s.d.Hooks.ShadowNext != nil {
		next = s.d.Hooks.ShadowNext()
	}
	if next.ObjectID == 0 {
		next = s.NextWeapon()
	}
	return s.d.Travel.Arrows()[next.TemplateID]
}

// ArrowWants is the arrow purchase of the shop errand (ShopPolicy.ArrowsMin,
// ArrowsMax): the arrows the wielded bow shoots, then the ones of the bow the
// gear errand wears next (NextBowArrows), each up to ArrowsMax once fewer than
// ArrowsMin are carried, worn or not. Off: none.
func (s *Shop) ArrowWants() []needs.Row {
	if !s.on() {
		return nil
	}
	var out []needs.Row
	worn, next := s.BowArrows(), s.NextBowArrows()
	if r, ok := s.ArrowRow(worn); ok {
		out = append(out, r)
	}
	if r, ok := s.ArrowRow(next); ok && next != worn {
		out = append(out, r)
	}
	return out
}

// ArrowRow is the purchase of arrow template id: up to ShopPolicy.ArrowsMax once
// fewer than ArrowsMin are carried; ok false for none or id 0. Off: none.
func (s *Shop) ArrowRow(id int32) (needs.Row, bool) {
	if !s.on() {
		return needs.Row{}, false
	}
	p := &s.d.Persona.Shop
	if have := s.carried(id); id != 0 && have < p.ArrowsMin && p.ArrowsMax > have {
		return needs.Row{Item: id, Count: p.ArrowsMax - have}, true
	}
	return needs.Row{}, false
}
