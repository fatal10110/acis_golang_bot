package main

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPresetsNameLoot holds #1421 for the sets a bot really plays: every
// preset's persona names loot, so the new brain writes the ground-pile line at
// each of its decisions as the present one does. A preset composed without the
// hunting part fails here (the sets themselves are internal/brain's
// TestEverySetNamesLoot).
func TestPresetsNameLoot(t *testing.T) {
	for _, p := range presets {
		if !p.persona().Features.Has(botclient.FeatureLoot) {
			t.Errorf("preset %s: its persona does not name loot", p.name)
		}
	}
}
