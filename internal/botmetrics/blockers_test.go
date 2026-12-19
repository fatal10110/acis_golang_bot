package botmetrics

import (
	"maps"
	"testing"
)

// TestMetricsExchangeBlocked checks the exchange blocker counter: by name, a
// name the registry was not given as "other", and kept once the bot that
// counted is removed.
func TestMetricsExchangeBlocked(t *testing.T) {
	names := []string{"crystals_unpriced", "swords_to_buy"}
	tests := []struct {
		name  string
		names []string
		seen  []string
		want  map[string]uint64
	}{
		{"none", names, nil, map[string]uint64{}},
		{"each name apart", names, []string{"crystals_unpriced", "swords_to_buy", "crystals_unpriced"}, map[string]uint64{"crystals_unpriced": 2, "swords_to_buy": 1}},
		{"a name not given", names, []string{"resting"}, map[string]uint64{"other": 1}},
		{"no names", nil, []string{"crystals_unpriced"}, map[string]uint64{"other": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewRegistryWithNames(Names{ExchangeBlockers: tt.names})
			b := r.NewBot()
			for _, s := range tt.seen {
				b.ExchangeBlocked(s)
			}
			if got := r.Collect(t0).ExchangeBlocked; !maps.Equal(got, tt.want) {
				t.Errorf("blockers = %v, want %v", got, tt.want)
			}
			r.Remove(b)
			if got := r.Collect(t0).ExchangeBlocked; !maps.Equal(got, tt.want) {
				t.Errorf("blockers after the bot's removal = %v, want %v", got, tt.want)
			}
		})
	}
	var none *Bot
	none.ExchangeBlocked("resting")
}
