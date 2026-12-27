package spots

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// TestHuntNoScrollFullBook (#1614): a workshop whose book has no place for a recipe names its scroll
// nowhere: not among the scrolls it posts (HuntScrolls), not among an intermediate's, not in the hunt's
// weights, which its published targets are (a party hands it no find of them). Nor one of a recipe two
// other workshops know.
func TestHuntNoScrollFullBook(t *testing.T) {
	for _, tt := range []struct {
		name      string
		book      []int32
		room      int32
		others    int
		wantPosts bool // the target's scroll among HuntScrolls (book empty)
		wantChain bool // the intermediate's among the hunt's weights (book holds the target)
	}{
		{name: "a place left", room: 2, wantPosts: true, wantChain: true},
		{name: "a full book", room: 0, wantPosts: false, wantChain: false},
		{name: "two others know both", room: 2, others: 2, wantPosts: false, wantChain: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rig := func(book ...int32) *Spots {
				r := chainHuntRig(t, book...)
				r.w.Self.StorageLimits.DwarfRecipe = 50
				if tt.room > 0 {
					r.w.Self.StorageLimits.DwarfRecipe = tt.room
				} else {
					// Full: one place, taken by a recipe that needs none of the scrolls'.
					r.w.Self.StorageLimits.DwarfRecipe = int32(max(len(book), 1))
					if len(book) == 0 {
						r.w.Recipes.Dwarven = []int32{chainDeepRcp}
					}
				}
				var roster []botclient.RosterEntry
				for i := range tt.others {
					var e botclient.RosterEntry
					e.SetOwner(int32(100 + i))
					e.SetBook([]int32{huntPlateRcp, chainPartRcp})
					roster = append(roster, e)
				}
				r.hooks.Shelf = func() view.Shelf { return view.NewShelf(r.w, r.cfg.Travel, roster) }
				return unpriced(r.spots())
			}
			posts := false
			for _, tg := range rig().HuntScrolls() {
				posts = posts || tg.Scroll == huntPlateScroll
			}
			if posts != tt.wantPosts {
				t.Errorf("HuntScrolls holds the target's scroll: %v, want %v", posts, tt.wantPosts)
			}
			if got := rig(huntPlateRcp).HuntWants(at(0))[chainPartScroll] > 0; got != tt.wantChain {
				t.Errorf("the intermediate's scroll hunted: %v, want %v", got, tt.wantChain)
			}
		})
	}
}
