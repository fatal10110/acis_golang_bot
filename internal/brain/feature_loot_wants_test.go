package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
)

// TestLootWantsWired holds that the market and the project each set their own loot hook
// (#1555): two fields, so neither feature overwrites the other's.
func TestLootWantsWired(t *testing.T) {
	h := peek[*loot.Loot](scrollWeightRig(t, 1).b, "loot").Hooks()
	if h.ProjectWants == nil {
		t.Error("the project set no Hooks.ProjectWants")
	}
	if h.DemandWants == nil {
		t.Error("the market set no Hooks.DemandWants")
	}
}
