package botmetrics

import (
	"maps"
	"testing"
)

// TestMetricsRestCauses checks the rest cause counter: by preset and cause,
// every cause name present in the totals, a preset or cause the registry was
// not given as "other", kept once the bot that counted is removed, and safe on
// a nil Bot.
func TestMetricsRestCauses(t *testing.T) {
	names := Names{Presets: []string{"farmer", "town"}, Rules: []string{"rest"}, RestCauses: []string{"hp", "mp"}}
	r := NewRegistryWithNames(names)
	b := r.NewBot()
	b.RestCause("farmer", "mp")
	b.RestCause("farmer", "mp")
	b.RestCause("town", "hp")
	b.RestCause("pvp", "hp")    // a preset not given
	b.RestCause("town", "band") // a cause not given
	b.RestCause("town", "")     // no cause: not counted
	wantTotal := map[string]uint64{"hp": 2, "mp": 2, "other": 1}
	wantBy := map[string]uint64{"farmer/mp": 2, "town/hp": 1, "other/hp": 1, "town/other": 1}
	check := func(when string) {
		t.Helper()
		s := r.Collect(t0)
		if !maps.Equal(s.RestCauses, wantTotal) {
			t.Errorf("%s: RestCauses = %v, want %v", when, s.RestCauses, wantTotal)
		}
		if !maps.Equal(s.RestCausesByPreset, wantBy) {
			t.Errorf("%s: RestCausesByPreset = %v, want %v", when, s.RestCausesByPreset, wantBy)
		}
	}
	check("live")
	r.Remove(b)
	check("after the bot's removal")
	var none *Bot
	none.RestCause("farmer", "hp")
}
