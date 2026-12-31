package market

import (
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestIntermediatesShipped (#1733): over the shipped datapack the process's table of the ungraded
// intermediates' scrolls is what a bot built for itself from the recipes, the grades and the
// equipment.
func TestIntermediatesShipped(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	r := newRigDP(t, dp, nil)
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	want := make(map[int32]bool)
	for s, ids := range r.m.scrollRecipes() {
		if len(ids) > 0 && !slices.ContainsFunc(ids, func(id int32) bool {
			p := tm.Recipes()[id].Product.ItemID
			_, graded := tm.Grades()[p]
			return graded || tm.Equipment()[p]
		}) {
			want[s] = true
		}
	}
	if len(want) < 3 || len(want) == len(r.m.scrollRecipes()) {
		t.Fatalf("%d of %d scrolls: too little to compare", len(want), len(r.m.scrollRecipes()))
	}
	if got := r.m.intermediates(); !maps.Equal(got, want) {
		t.Fatalf("intermediates %v, want %v", got, want)
	}
}
