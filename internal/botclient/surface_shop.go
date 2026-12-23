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

// Count returns how many crystals the template crystallizes into, 0 for none.
func (c crystalYield) Count() int32 { return c.count }
