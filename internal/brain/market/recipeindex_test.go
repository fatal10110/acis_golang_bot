package market

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/brain/recipeindex"
)

// TestMarketSharesRecipeScrolls holds that a market reads the process's scroll table and recipe id
// list, not copies of its own (#1733).
func TestMarketSharesRecipeScrolls(t *testing.T) {
	r := newWorkshopRig(t, nil)
	got, want := r.m.scrollRecipes(), recipeindex.Of(r.m.travel()).Scrolls
	if len(got) == 0 || reflect.ValueOf(got).Pointer() != reflect.ValueOf(want).Pointer() {
		t.Errorf("scroll table of %d rows, not the process's of %d", len(got), len(want))
	}
	book, ids := r.m.recipeBook(), recipeindex.Of(r.m.travel()).IDs
	if len(book) == 0 || &book[0] != &ids[0] {
		t.Errorf("recipe list of %d ids, not the process's of %d", len(book), len(ids))
	}
}
