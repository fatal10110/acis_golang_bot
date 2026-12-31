package clan

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/brain/recipeindex"
)

// TestClanSharesRecipeScrolls holds that a clan member reads the process's scroll table, not a copy
// of its own (#1733).
func TestClanSharesRecipeScrolls(t *testing.T) {
	r := newRig(t)
	got, want := r.c.RecipeScrolls(), recipeindex.Of(r.cfg.Travel).Scrolls
	if len(got) == 0 || reflect.ValueOf(got).Pointer() != reflect.ValueOf(want).Pointer() {
		t.Errorf("scroll table of %d rows, not the process's of %d", len(got), len(want))
	}
}
