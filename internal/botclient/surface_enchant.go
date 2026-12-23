package botclient

// What the new brain's enchant package takes from kept code that stays unexported here
// (docs/new-brain/enchant.md, #1161): the rest of the scroll table and the server's
// safe levels. Constants and a lookup; no logic of their own.

// The server's default safe enchant levels (enchantSafeMax, enchantSafeMaxFull): the last
// safe use ends at +3, +4 for full-body armor.
const (
	EnchantSafeMax     = enchantSafeMax
	EnchantSafeMaxFull = enchantSafeMaxFull
)

// EnchantBlessed reports whether template id is a blessed enchant scroll, which a failure
// sets back to +0 instead of breaking the piece (enchantScroll.blessed). false for a
// template that is no scroll.
func EnchantBlessed(id int32) bool { return enchantScrolls[id].blessed }

// Enchantable reports whether the server enchants template id at all (enchantable): hero
// items and the weapons 7822-7831 are left out.
func Enchantable(id int32) bool { return enchantable(id) }
