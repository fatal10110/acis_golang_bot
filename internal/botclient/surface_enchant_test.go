package botclient

import "testing"

// TestEnchantSurface holds the lookups the new brain's enchant package reads to the table
// they are: a plain, a crystal and a blessed scroll, a template that is no scroll, the
// templates the server leaves out and the safe levels.
func TestEnchantSurface(t *testing.T) {
	for _, tt := range []struct {
		id      int32
		blessed bool
	}{{955, false}, {956, false}, {957, false}, {6575, true}, {6576, true}, {6577, true}, {1060, false}, {0, false}} {
		if got := EnchantBlessed(tt.id); got != tt.blessed {
			t.Errorf("EnchantBlessed(%d) = %v, want %v", tt.id, got, tt.blessed)
		}
	}
	for _, tt := range []struct {
		id   int32
		want bool
	}{{126, true}, {6610, true}, {6611, false}, {6621, false}, {6622, true}, {6842, false}, {7821, true}, {7822, false}, {7831, false}, {7832, true}} {
		if got := Enchantable(tt.id); got != tt.want {
			t.Errorf("Enchantable(%d) = %v, want %v", tt.id, got, tt.want)
		}
	}
	if EnchantSafeMax != 3 || EnchantSafeMaxFull != 4 {
		t.Errorf("safe levels %d and %d, want 3 and 4", EnchantSafeMax, EnchantSafeMaxFull)
	}
}
