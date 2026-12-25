package workshop

import (
	"math"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestInspectSourceRates (#1549): the scroll sources the inspection lists
// carry the server's drop rates, the percent of scrolls a kill and the order
// by it: a drop source's chance times the item rolls, a spoil source's times
// the spoil rolls; at the stock rates the spoil source's 50 % leads a drop
// source's 10 %, at the live server's the drop source's 1,000 % does.
func TestInspectSourceRates(t *testing.T) {
	for _, tt := range []struct {
		name  string
		rates botclient.DropRates
		want  [2]botclient.ScrollSource
	}{
		{"stock", botclient.DefaultDropRates(), [2]botclient.ScrollSource{{NPC: 8001, Chance: 50, Spoil: true}, {NPC: 8000, Chance: 10}}},
		{"the live server's", botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}, [2]botclient.ScrollSource{{NPC: 8000, Chance: 1000}, {NPC: 8001, Chance: 50, Spoil: true}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigWith(t, func(dp *datapack.Datapack) {
				dp.NPCs[8000] = datapack.NPC{
					ID: 8000, Name: "drop", Type: "Monster", Level: 10,
					Drops: []datapack.DropCategory{{Kind: datapack.DropKindDrop, Chance: 100, Drops: []datapack.Drop{{ItemID: wsHelmScroll, Min: 1, Max: 1, Chance: 10}}}},
				}
				dp.NPCs[8001] = datapack.NPC{
					ID: 8001, Name: "spoil", Type: "Monster", Level: 10,
					Drops: []datapack.DropCategory{{Kind: datapack.DropKindSpoil, Chance: 100, Drops: []datapack.Drop{{ItemID: wsHelmScroll, Min: 1, Max: 1, Chance: 50}}}},
				}
			})
			r.w.Recipes.Dwarven = []int32{wsSwordRcp}
			r.cfg.Persona.Spots.HuntWeight, r.cfg.Persona.Spots.RecipeValueMax = 1, 100000
			r.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
			r.cfg.Spots.SetDropRates(tt.rates)
			r.ws.d.Spots = spots.New(spots.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
			got, _ := r.ws.Inspect(t0)
			for _, tg := range got.Targets {
				if tg.Product != wsHelm {
					continue
				}
				if len(tg.Sources) != 2 {
					t.Fatalf("sources %+v, want two", tg.Sources)
				}
				for i, w := range tt.want {
					g := tg.Sources[i]
					if g.NPC != w.NPC || g.Spoil != w.Spoil || math.Abs(g.Chance-w.Chance) > 1e-9 {
						t.Errorf("source %d is %+v, want npc %d chance %v spoil %v", i, g, w.NPC, w.Chance, w.Spoil)
					}
				}
				return
			}
			t.Fatalf("targets %+v, want the helm", got.Targets)
		})
	}
}
