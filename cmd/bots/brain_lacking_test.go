package main

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// presetLacking is the name of withLackingPreset's preset.
const presetLacking = "lacking"

// withLackingPreset adds, for one test, a preset the new brain cannot play:
// its persona names a feature bit no feature has, which the new brain's
// constructor refuses as a feature it lacks (brain.Supports). The catalog's
// presets are all playable on the new brain since the recipe project landed,
// so the refusal at start (checkBrain, checkPanelPreset, checkRestoredBrains)
// is held by this preset. The tests of cmd/bots do not run in parallel.
func withLackingPreset(t *testing.T) {
	t.Helper()
	saved := presets
	presets = append(append([]preset{}, presets...), preset{
		name: presetLacking, help: "a preset the new brain lacks a feature of",
		persona: func() botclient.Persona {
			p := botclient.DefaultPersona()
			p.Features = 1 // bit 0 names no feature
			return p
		},
	})
	t.Cleanup(func() { presets = saved })
}
