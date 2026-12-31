package loot

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/brain/recipeindex"
)

// TestLootSharesRecipeScrolls holds that the loot tells a recipe scroll by the process's scroll
// table, not a set of its own (#1733), and that without a travel map nothing is one.
func TestLootSharesRecipeScrolls(t *testing.T) {
	l := newRig(t, nil).loot()
	if !l.isScroll(recipeTpl) || l.isScroll(adena) {
		t.Errorf("scroll %v, adena %v", l.isScroll(recipeTpl), l.isScroll(adena))
	}
	want := recipeindex.Of(l.cfg.Travel).Scrolls
	if reflect.ValueOf(l.scrolls).Pointer() != reflect.ValueOf(want).Pointer() {
		t.Errorf("scroll table of %d rows, not the process's of %d", len(l.scrolls), len(want))
	}

	bare := newRig(t, nil)
	bare.cfg.Travel = nil
	if bare.loot().isScroll(recipeTpl) {
		t.Error("a scroll with no travel map")
	}
}
