package botclient

import "testing"

// TestHealerTrait: the solo healer's margin goes by the preset's healer trait
// (#1127), whatever the preset is named; only with none filled by the support
// preset's name.
func TestHealerTrait(t *testing.T) {
	yes, no := true, false
	for _, tt := range []struct {
		name   string
		preset string
		trait  *bool
		solo   bool
	}{
		{"a healer preset of another name", "cleric", &yes, true},
		{"the support name without the trait", presetSupport, &no, false},
		{"no trait, support", presetSupport, nil, true},
		{"no trait, another name", "cleric", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := soloHealerSquire(t, tt.preset)
			b.cfg.SeatsHealer = tt.trait
			if got := b.soloSupportHealer(); got != tt.solo {
				t.Fatalf("solo support healer %v, want %v", got, tt.solo)
			}
		})
	}
}
