package main

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// TestMetricNamesPresets counts every catalog preset apart: none falls to
// "other".
func TestMetricNamesPresets(t *testing.T) {
	reg := botmetrics.NewRegistryWithNames(metricNames())
	b := reg.NewBot()
	for _, p := range presets {
		b.Rule(p.name, "idle")
	}
	s := reg.Collect(time.Time{})
	for _, p := range presets {
		if key := p.name + "/idle"; s.RulesByPreset[key] != 1 {
			t.Errorf("RulesByPreset[%q] = %d in %v, want 1", key, s.RulesByPreset[key], s.RulesByPreset)
		}
	}
}
