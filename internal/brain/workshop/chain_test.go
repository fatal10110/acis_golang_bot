package workshop

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The intermediate chain's fixture (#1580): a C-grade boots made of two Crafted Leathers (the
// intermediate) and a Gemstone, the intermediate made of three skins.
const (
	chBoots, chLeather, chSkin int32 = 9241, 9242, 9243
	chBootsRcp, chLeatherRcp   int32 = 9251, 9252
)

func chainData(dp *datapack.Datapack) {
	dp.Recipes[chBootsRcp] = datapack.Recipe{
		ID: chBootsRcp, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: chLeather, Count: 2}, {ItemID: armGem, Count: 9}}, Product: datapack.Ingredient{ItemID: chBoots, Count: 1},
	}
	dp.Recipes[chLeatherRcp] = datapack.Recipe{
		ID: chLeatherRcp, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: chSkin, Count: 3}}, Product: datapack.Ingredient{ItemID: chLeather, Count: 1},
	}
	dp.Items[chBoots] = datapack.Item{ID: chBoots, Type: "Armor", BodyPart: "feet", Grade: 2, Price: 126000}
	dp.Prices[chBoots], dp.Prices[chLeather], dp.Prices[chSkin] = 126000, 5700, 100
	armorData(dp)
}

// TestKeepsIntermediateInputs: the keep hook keeps the inputs of an intermediate once its recipe
// is known (the skins of the Crafted Leather: the demand ledger's lacks, bought, hunted and kept),
// and keeps the intermediate itself as a base lack while it is not (#1580).
func TestKeepsIntermediateInputs(t *testing.T) {
	tests := []struct {
		name    string
		book    []int32
		leather bool
		skin    bool
	}{
		{name: "the recipe unknown: the leather is the lack", book: []int32{chBootsRcp}, leather: true},
		{name: "the recipe known: the skins are", book: []int32{chBootsRcp, chLeatherRcp}, skin: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigWith(t, chainData)
			r.w.Recipes.Dwarven = tt.book
			r.w.Recipes.MaxMP = 400
			r.w.Self.MaxMP = 400
			k := r.ws.keepSets(t0)
			if k.base[chLeather] != tt.leather || k.base[chSkin] != tt.skin {
				t.Fatalf("base lacks: leather %v skin %v, want %v %v", k.base[chLeather], k.base[chSkin], tt.leather, tt.skin)
			}
			if got := r.ws.hold(Item{TemplateID: chSkin}); got != tt.skin {
				t.Errorf("hold(skin) = %v, want %v", got, tt.skin)
			}
		})
	}
}
