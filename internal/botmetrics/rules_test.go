package botmetrics

import (
	"maps"
	"testing"
)

// TestMetricsRulesByPreset counts the rules of bots of different presets
// apart, under the preset each hit was made with, and keeps the sum by rule.
func TestMetricsRulesByPreset(t *testing.T) {
	type hit struct {
		bot          int
		preset, rule string
	}
	tests := []struct {
		name             string
		hits             []hit
		remove           bool // the first bot, before the collection
		byRule, byPreset map[string]uint64
	}{
		{
			name:     "two bots of two presets",
			hits:     []hit{{0, "farmer", "rest"}, {0, "farmer", "rest"}, {1, "town", "rest"}, {1, "town", "idle"}},
			byRule:   map[string]uint64{"rest": 3, "idle": 1, "other": 0},
			byPreset: map[string]uint64{"farmer/rest": 2, "town/rest": 1, "town/idle": 1},
		},
		{
			name:     "a slot whose next run plays another preset",
			hits:     []hit{{0, "town", "rest"}, {0, "farmer", "rest"}},
			byRule:   map[string]uint64{"rest": 2, "idle": 0, "other": 0},
			byPreset: map[string]uint64{"town/rest": 1, "farmer/rest": 1},
		},
		{
			name:     "names not given, and no rule",
			hits:     []hit{{0, "", "rest"}, {0, "pirate", "idle"}, {1, "town", "dance"}, {1, "town", ""}},
			byRule:   map[string]uint64{"rest": 1, "idle": 1, "other": 1},
			byPreset: map[string]uint64{"other/rest": 1, "other/idle": 1, "town/other": 1},
		},
		{
			name:     "a removed bot's counts stay",
			hits:     []hit{{0, "farmer", "rest"}, {1, "town", "idle"}},
			remove:   true,
			byRule:   map[string]uint64{"rest": 1, "idle": 1, "other": 0},
			byPreset: map[string]uint64{"farmer/rest": 1, "town/idle": 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewRegistryWithNames(Names{Presets: []string{"farmer", "town"}, Rules: []string{"rest", "idle"}})
			bots := []*Bot{r.NewBot(), r.NewBot()}
			for _, h := range tt.hits {
				bots[h.bot].Rule(h.preset, h.rule)
			}
			if tt.remove {
				r.Remove(bots[0])
			}
			s := r.Collect(t0)
			if !maps.Equal(s.Rules, tt.byRule) {
				t.Errorf("Rules = %v, want %v", s.Rules, tt.byRule)
			}
			if !maps.Equal(s.RulesByPreset, tt.byPreset) {
				t.Errorf("RulesByPreset = %v, want %v", s.RulesByPreset, tt.byPreset)
			}
		})
	}
}
