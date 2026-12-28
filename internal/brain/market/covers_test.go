package market

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestWorkshopCoversShelf (#1614): a project's hand-over names no workshop that will not learn the
// scroll, by its roster entry as the sellers read it; one with a place left is named whatever its
// skips hold.
func TestWorkshopCoversShelf(t *testing.T) {
	const ws = int32(0x10000e31)
	for _, tt := range []struct {
		name  string
		room  int32
		knows bool
		reads bool
		skips bool
		none  bool
		want  bool
	}{
		{name: "full, present brain", room: 1},
		{name: "full, new brain that skips it", room: 1, reads: true, skips: true},
		{name: "full, new brain that makes room", room: 1, reads: true, want: true},
		{name: "a place, skipped", room: 2, reads: true, skips: true, want: true},
		{name: "a place, present brain", room: 2, want: true},
		{name: "has the recipe", room: 2, knows: true, reads: true},
		{name: "no roster entry", room: 1, none: true, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, adena(100000))
			reg := botclient.NewStoreRegistry([]Point{{}}, r.cfg.Travel, 5, 150)
			r.cfg.Market = reg
			r.w.Self.StorageLimits.DwarfRecipe, r.w.Self.StorageLimits.CommonRecipe = tt.room, tt.room
			recipe := r.cfg.Travel.Recipes()[chainTop]
			// Another workshop's entry, full and never deleting, is not this one's.
			knownBy(reg, chainLow, ws+1)
			if !tt.none {
				var e botclient.RosterEntry
				e.SetOwner(ws)
				book := []int32{chainLow}
				if tt.knows {
					book = []int32{chainTop}
				}
				e.SetBook(book)
				e.SetReadsDrive(tt.reads)
				if tt.skips {
					e.SetSkip([]int32{recipe.ScrollID})
				}
				reg.SetRoster(ws, &e)
			}
			l := workshopListing(ws, chainTop, chainLow, chainMid, chainTop)
			inv := map[int32]int64{chainX: 2, chainY: 1, chainZ: 1, adenaID: 100000}
			if got := r.m.WorkshopCovers(l, chainTop, inv, nil); got != tt.want {
				t.Fatalf("WorkshopCovers = %v, want %v", got, tt.want)
			}
		})
	}
}
