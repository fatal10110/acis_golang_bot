package botclient

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// What the new brain's shop takes from kept code that stays unexported here
// (docs/new-brain.md section 6, #1332): the buylists of a merchant, which
// TravelMap.Shops returns as shopList, and how many crystals a template
// crystallizes into. The types stay unexported; a caller reads a value through
// these accessors. Accessors, no logic.

// ID returns the buylist's id.
func (l shopList) ID() int32 { return l.id }

// Products returns the products the buylist sells, at their base prices.
func (l shopList) Products() []datapack.Product { return l.products }

// Sells reports whether the buylist sells item, and its base price.
func (l shopList) Sells(item int32) (int32, bool) { return l.sells(item) }

// EnchantScroll reports whether template id is an enchant scroll, and whether it
// is a weapon scroll and its crystal grade (datapack.Item.Grade: 1 for D up to 5
// for S), which the shop's keep set compares with the worn gear's.
func EnchantScroll(id int32) (weapon bool, grade int32, ok bool) {
	s, ok := enchantScrolls[id]
	return s.weapon, s.grade, ok
}

// Count returns how many crystals the template crystallizes into, 0 for none.
func (c crystalYield) Count() int32 { return c.count }
