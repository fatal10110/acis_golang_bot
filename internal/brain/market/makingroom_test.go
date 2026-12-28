package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// TestScrollWantMakesRoom (#1614): a full page takes one scroll a plan when the workshop's own shelf
// may delete a recipe for it, and none without that shelf (Hooks.Shelf).
func TestScrollWantMakesRoom(t *testing.T) {
	const scroll int32 = 9100
	for _, tt := range []struct {
		name    string
		shelf   bool
		planned int
		want    bool
	}{
		{name: "a recipe may go", shelf: true, want: true},
		{name: "one scroll planned already", shelf: true, planned: 1},
		{name: "no shelf of the workshop's"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dp := datapackOf()
			rc := dp.Recipes[chainLow]
			rc.ScrollID = scroll
			dp.Recipes[chainLow], dp.Prices = rc, map[int32]int32{shirt: 2000, scroll: 500}
			r := newRigDP(t, dp, func(p *botclient.Persona) {
				p.Features |= 1 << botclient.FeatureWorkshop
				p.Workshop.TownMax = time.Hour
				p.Spots.RecipeValueMax = 700
			}, adena(1_000_000))
			r.m.d.Now = func() time.Time { return t0 }
			reg := botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
			r.cfg.Market = reg
			r.w.Recipes.Dwarven = []int32{chainTop}
			r.w.Self.StorageLimits.DwarfRecipe = 1
			r.w.Skills[172] = botclient.KnownSkill{ID: 172, Level: 9}
			knownBy(reg, chainTop, selfID+1, selfID+2)
			if tt.shelf {
				r.m.d.Hooks.Shelf = func() view.Shelf {
					return view.NewShelf(r.w, r.tm, r.m.Board(t0).Roster()).MakingRoom(func(int32) bool { return false }, nil)
				}
			}
			got := r.m.scrollWant(craftplan.Target{Recipe: chainLow, Scroll: scroll, Value: 1000}, nil, map[bool]int{true: tt.planned})
			if (got.Count > 0) != tt.want {
				t.Fatalf("scroll want %+v, want one: %v", got, tt.want)
			}
		})
	}
}
