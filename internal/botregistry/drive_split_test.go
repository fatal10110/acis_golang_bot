package botregistry

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestDriveReadSplit: on a board of both brains only a workshop of the new brain is an asker, while
// both brains' workshops count as knowers (a recipe known is known, whoever crafts it, and a scroll
// sale sells to either): a recipe only present-brain workshops lack is on no board and plans nothing.
func TestDriveReadSplit(t *testing.T) {
	tests := []struct {
		name     string
		setup    func(r *botclient.StoreRegistry)
		knowers  int
		asks     int
		withDrop bool
	}{
		{name: "only a present-brain workshop lacks it", setup: func(r *botclient.StoreRegistry) {
			driveRosterOld(r, 1)
			driveRosterOld(r, 2)
			driveRoster(r, 3, driveRecipe)
		}},
		{name: "all on the present brain", setup: func(r *botclient.StoreRegistry) {
			driveRosterOld(r, 1)
			driveRosterOld(r, 2)
		}},
		{name: "a present-brain knower counts, the new brain's workshop asks", setup: func(r *botclient.StoreRegistry) {
			driveRosterOld(r, 1, driveRecipe)
			driveRoster(r, 2)
			driveRosterOld(r, 3)
		}, withDrop: true, knowers: 1, asks: 1},
		{name: "a new-brain knower counts, the new brain's workshop asks", setup: func(r *botclient.StoreRegistry) {
			driveRoster(r, 1, driveRecipe)
			driveRoster(r, 2)
			driveRosterOld(r, 3)
		}, withDrop: true, knowers: 1, asks: 1},
		{name: "both brains know it", setup: func(r *botclient.StoreRegistry) {
			driveRosterOld(r, 1, driveRecipe)
			driveRoster(r, 2, driveRecipe)
			driveRoster(r, 3)
		}},
		{name: "all on the new brain", setup: func(r *botclient.StoreRegistry) {
			driveRoster(r, 1)
			driveRoster(r, 2)
		}, withDrop: true, asks: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src, stores := driveSource(t)
			tt.setup(stores)
			var d driveState
			got := d.read(src, botparty.Drive{Bots: 3}, t0)
			if !tt.withDrop {
				if b := stores.Drive(); len(got) != 0 || (b != nil && len(b.Asks) != 0) {
					t.Fatalf("recipes %+v, board %+v, want none", got, b)
				}
				return
			}
			b := stores.Drive()
			if len(got) != 1 || got[0].Knowers != tt.knowers || b == nil || len(b.Asks) != 1 || b.Asks[0].Workshops != tt.asks {
				t.Fatalf("recipes %+v, board %+v, want one with %d knowers asked of %d workshops", got, b, tt.knowers, tt.asks)
			}
		})
	}
}
