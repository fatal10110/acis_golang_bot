package project

import (
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPlanHuntsFoundOnly holds the project's hunt of a material only the unspawned Sales Cat's
// list names (#1640): hunted, and its units asked for, when a monster gives it; not when none
// does, nor when a spawned merchant sells it too.
func TestPlanHuntsFoundOnly(t *testing.T) {
	const salesCat, catMob = int32(31075), int32(20001)
	for _, tt := range []struct {
		name         string
		dropped      bool
		grocerToo    bool
		hunts, units bool
	}{
		{name: "found only", dropped: true, hunts: true},
		{name: "no monster gives it"},
		{name: "the grocer sells it too", dropped: true, grocerToo: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dp := datapackOf()
			dp.NPCs[salesCat] = datapack.NPC{Type: "Merchant"}
			dp.BuyLists = append(dp.BuyLists, datapack.BuyList{ID: 5720, NPCID: salesCat, Products: []datapack.Product{{ItemID: matB, Price: 50}}})
			if tt.grocerToo {
				dp.BuyLists[0].Products = append(dp.BuyLists[0].Products, datapack.Product{ItemID: matB, Price: 50})
			}
			if tt.dropped {
				dp.NPCs[catMob] = datapack.NPC{Type: "Monster", Drops: []datapack.DropCategory{{
					Kind: datapack.DropKindDrop, Chance: 100,
					Drops: []datapack.Drop{{ItemID: matB, Min: 1, Max: 1, Chance: 50}},
				}}}
			}
			r := newRigDP(t, dp, &botclient.Project{Recipe: rProd, Product: prod, Started: t0}, nil, adena(5000))
			r.tick(at(time.Second))
			// gem is on no list: hunted either way.
			hunt, units := map[int32]bool{gem: true}, map[int32]int32{gem: 2}
			if tt.hunts {
				hunt[matB], units[matB] = true, 1
			}
			if got := r.pj.Hunt(); !maps.Equal(got, hunt) {
				t.Errorf("hunt %v, want %v", got, hunt)
			}
			if got := r.pj.Units(); !maps.Equal(got, units) {
				t.Errorf("units %v, want %v", got, units)
			}
		})
	}
}
