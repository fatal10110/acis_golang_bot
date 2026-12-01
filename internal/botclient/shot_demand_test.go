package botclient

import (
	"maps"
	"slices"
	"testing"
	"time"
)

// TestDemandShots (#948): a customer asks the workshops for the D-grade
// shots of the weapon it wields, at its market cap and with the recipe
// making them, the way it asks for its gear goal; never for a shot a
// spawned merchant sells (the no-grade ones, or the D-grade ones once the
// Sales Cat spawns) nor for one no recipe makes.
func TestDemandShots(t *testing.T) {
	tests := []struct {
		name     string
		weapon   int32
		cat      bool
		noRecipe bool
		want     []demandPiece
	}{
		{name: "D-grade sword", weapon: dSword, want: []demandPiece{{item: dSoulshot, most: 15, recipe: 20}}},
		{name: "D-grade blade", weapon: dBlade, want: []demandPiece{{item: dSoulshot, most: 15, recipe: 20}}},
		{name: "no-grade sword", weapon: ngSword},
		{name: "the Sales Cat spawned", weapon: dSword, cat: true},
		{name: "no recipe makes the shot", weapon: dSword, noRecipe: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newShotBrain(t, classHumanFight, tt.cat, wielded(1, tt.weapon))
			m := b.cfg.Travel
			m.prices = map[int32]int32{dSoulshot: 10, dSpiritshot: 18, soulshotNoGrade: 7}
			if !tt.noRecipe {
				m.recipes = maps.Clone(shotRecipes)
			}
			b.persona.Market.MaxOverReference = 150
			var got []demandPiece
			for _, p := range b.demandPieces() {
				if _, shot := b.shotTable()[p.item]; shot {
					got = append(got, p)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("shot demand %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestShotDemandRecipeWorth (#948): a workshop without the Soulshot D
// recipe values its scroll (1804) by the customers asking for the shot on
// the market board: one craft's 156 shots (1560) times one plus their
// count, up to RecipeValueMax, both as the market want's most and as the
// hunt's worth; with no customer it stays one craft's.
func TestShotDemandRecipeWorth(t *testing.T) {
	const scroll int32 = 1804
	tests := []struct {
		name      string
		customers int
		want      int64
	}{
		{name: "no customer", want: 1560},
		{name: "three customers", customers: 3, want: 1560 * 4},
		{name: "past RecipeValueMax", customers: 500, want: 200_000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newShotWorkshopBrain(t, nil)
			b.world.Recipes.Dwarven = []int32{wsSwordRcp, 317}
			b.persona.Spots.RecipeValueMax, b.persona.Spots.HuntWeight = 200_000, 1
			for i := range tt.customers {
				b.board.demand = append(b.board.demand, marketDemand{customer: int32(5000 + i), demandPiece: demandPiece{item: soulshotD, most: 15, recipe: 20}})
			}
			b.planWorkshopWants(t0.Add(time.Second))
			i := slices.IndexFunc(b.ws.buys.scrolls, func(w want) bool { return w.Item == scroll })
			if i < 0 {
				t.Fatalf("scroll wants %+v, want the Soulshot D recipe's", b.ws.buys.scrolls)
			}
			if got := b.ws.buys.scrolls[i].most; got != tt.want {
				t.Errorf("scroll want most %d, want %d", got, tt.want)
			}
			if got := b.huntWants()[scroll]; got != float64(tt.want) {
				t.Errorf("hunt worth %v, want %d", got, tt.want)
			}
		})
	}
}
