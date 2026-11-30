package main

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPresetClasses checks the presets that fix a class give their line to
// the supervisor and their class to the panel, the crafter line's Dwarven
// Fighter for the crafter and the workshop, and the others give neither
// (#846).
func TestPresetClasses(t *testing.T) {
	for _, p := range presets {
		fixes := p.name == "crafter" || p.name == presetWorkshop
		line := presetClasses(p.name)
		if fixes != (line != nil) || fixes && !slices.Equal(line, botclient.CrafterLine()) {
			t.Fatalf("presetClasses(%q) = %v", p.name, line)
		}
		if (p.class == nil) != (p.line == nil) || p.class != nil && p.line[0] != p.class.ID {
			t.Fatalf("preset %s: class %v, line %v: want the class first on its line", p.name, p.class, p.line)
		}
	}
	if line := presetClasses("nope"); line != nil {
		t.Fatalf("presetClasses of an unknown preset = %v", line)
	}
	for _, bp := range offeredPresets("dp", true) {
		fixes := bp.Name == "crafter" || bp.Name == presetWorkshop
		if fixes != (bp.Class != nil) || fixes && *bp.Class != botclient.DwarvenFighter.ID {
			t.Fatalf("offered preset %s class %v", bp.Name, bp.Class)
		}
	}
}
