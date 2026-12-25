package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// scrollWeightRig is a brain of the places that decide what a recipe scroll
// becomes (#1560): loot (its shed and its last places of the bag), the shop
// (its junk) and the market (the sale scrolls it keeps), over a table where
// the scroll weighs 30 as Infos gives it: the one scroll of the one recipe, a
// stack of a material nobody keeps, and a sale grade of sellGrade.
func scrollWeightRig(t *testing.T, sellGrade int32) *rig {
	t.Helper()
	places := []string{
		"orders", "status", "inspect", "spots", "trip", "shots", "loot", "shop", "supplytrip", "warehouse", "gear",
		"party", "trade", "market", "clan", "valuables", "project",
	}
	var cfg botclient.BrainConfig
	for _, f := range []botclient.Feature{
		botclient.FeaturePanelOrders, botclient.FeatureSpots, botclient.FeatureGatekeeperTrip, botclient.FeatureShots, botclient.FeatureLoot,
		botclient.FeatureShop, botclient.FeatureSupplyTrip, botclient.FeatureWarehouse, botclient.FeatureGear, botclient.FeatureParty,
		botclient.FeatureTrade, botclient.FeatureMarket, botclient.FeatureClanMember, botclient.FeatureValuables, botclient.FeatureRecipeProject,
	} {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Persona.Project = botclient.DefaultProjectPolicy()
	cfg.Persona.Project.SellScrolls, cfg.Persona.Project.SellGrade = true, sellGrade
	dp := &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		Infos: map[int32]datapack.ItemInfo{
			projScroll: {Name: "Recipe: Test", Weight: 30},
			projMat:    {Name: "Material", Weight: 1},
			projProd:   {Name: "Product", Weight: 1},
		},
		Grades: map[int32]int{projProd: 1},
		Prices: map[int32]int32{projProd: 500000, projMat: 100, projScroll: 9000},
		Recipes: map[int32]datapack.Recipe{
			projRecipe: {ID: projRecipe, ScrollID: projScroll, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: projMat, Count: 2}}, Product: datapack.Ingredient{ItemID: projProd, Count: 1}},
		},
		Stackable: map[int32]bool{projMat: true},
	}
	cfg.Travel = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	cfg.Market = botclient.NewStoreRegistry([]botclient.Point{{}, {X: 20000}}, cfg.Travel, 5, 150)
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains(places, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: self, Name: "Bot", Level: 15, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Apply(botclient.TeleportToLocation{ObjectID: self, Fast: true}, t0)
	w.Apply(botclient.ItemList{Items: []botclient.Item{
		{ObjectID: 1, TemplateID: 57, Count: 5000},
		{ObjectID: 15, TemplateID: projScroll, Count: 1, SubCategory: 5},
		{ObjectID: 16, TemplateID: projMat, Count: 5, SubCategory: 5},
	}}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// TestScrollKeptByTheShopAndTheLoot holds that the new brain reads a recipe
// scroll that a workshop buys as kept, in the loot's shed (Hooks.Keeps, the
// shop's answer) and in the shop's junk, and a scroll under the sale grade as
// junk, now that the scroll weighs 30 where the table had none (#1560): the
// shed drops the heaviest stack the bot would sell, so a kept scroll must
// never be the one, and the unkept one may.
func TestScrollKeptByTheShopAndTheLoot(t *testing.T) {
	for _, tt := range []struct {
		name      string
		sellGrade int32
		kept      bool
	}{
		{name: "a D-grade product, the sale from D", sellGrade: 1, kept: true},
		{name: "a D-grade product, the sale from C", sellGrade: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := scrollWeightRig(t, tt.sellGrade).b
			scroll := botclient.Item{ObjectID: 15, TemplateID: projScroll, Count: 1}
			if got := b.cfg.Travel.Weights()[projScroll]; got != 30 {
				t.Fatalf("the scroll weighs %d in the table, want 30", got)
			}
			keeps := peek[*loot.Loot](b, "loot").Hooks().Keeps
			if got := keeps(scroll); got != tt.kept {
				t.Errorf("loot keeps the scroll = %v, want %v", got, tt.kept)
			}
			_, junk := peek[*shop.Shop](b, "shop").Junk()[scroll.ObjectID]
			if junk == tt.kept {
				t.Errorf("the shop's junk holds the scroll = %v, want %v", junk, !tt.kept)
			}
			if _, mat := peek[*shop.Shop](b, "shop").Junk()[16]; !mat {
				t.Error("the shop's junk lacks the material stack nobody keeps")
			}
		})
	}
}
