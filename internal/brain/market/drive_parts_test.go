package market

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// wsPart is the boots' own part in the fixture: no merchant sells it, price 500.
const wsPart int32 = 9350

// partRig is the armor rig whose boots take eight of wsPart and the materials mats (chainX is the
// one a spawned merchant sells, wsOre one none sells), the part wanted by HuntShortfall, on a board
// whose drive holds the part (drive) or none.
func partRig(t *testing.T, mats []datapack.Ingredient, drive bool, edits ...func(*datapack.Datapack)) *rig {
	t.Helper()
	r := newArmorRigWith(t, func(dp *datapack.Datapack) {
		for _, e := range edits {
			e(dp)
		}
		rcp := dp.Recipes[wsBootsRcp]
		rcp.Materials = append([]datapack.Ingredient{{ItemID: wsPart, Count: 8}}, mats...)
		dp.Recipes[wsBootsRcp] = rcp
		dp.Prices[wsPart] = 500
	})
	reg := botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, r.tm, 5, 150)
	r.cfg.Market = reg
	if drive {
		reg.SetDrive(&botclient.DriveBoard{Parts: []int32{wsPart}})
	}
	r.wantPartHook()
	return r
}

// wantPartHook has the market's hunt shortfall be the part and its gear the armor rig's (a rebuilt
// market loses both).
func (r *rig) wantPartHook() {
	r.m.d.Hooks.WorkshopGear = func() map[int32]int64 {
		return map[int32]int64{wsBoots: 1, wsDearA: 1, wsDearB: 1, wsDearC: 1}
	}
	r.m.d.Hooks.HuntShortfall = func() map[int32]bool { return map[int32]bool{wsPart: true} }
}

// TestSpecWantPiecesPart: with the drive's board holding a part, a workshop wants it only when its
// target's chain lacks the part and nothing a merchant does not sell (the shop errand buys the
// rest): a part nobody can craft with is worth no hunt. With no board, or a board that holds no such
// part, it wants it as it did.
func TestSpecWantPiecesPart(t *testing.T) {
	sold := []datapack.Ingredient{{ItemID: chainX, Count: 3}}
	bottomless := []datapack.Ingredient{{ItemID: wsDeep + 1, Count: 1}}
	unsold := []datapack.Ingredient{{ItemID: wsOre, Count: 5}}
	// Another learned target that lacks a merchant's item only is no chain of the part's.
	other := func(dp *datapack.Datapack) {
		rcp := dp.Recipes[wsDearRcpA]
		rcp.Materials = []datapack.Ingredient{{ItemID: chainX, Count: 3}}
		dp.Recipes[wsDearRcpA] = rcp
	}
	tests := []struct {
		name  string
		mats  []datapack.Ingredient
		drive bool
		edits []func(*datapack.Datapack)
		// post changes the rig after it was built (the warehouse, the book).
		post func(r *rig)
		want bool
	}{
		{name: "the rest is a merchant's", mats: sold, drive: true, want: true},
		{name: "the rest no merchant sells", mats: unsold, drive: true},
		{name: "another target lacks only a merchant's item", mats: unsold, drive: true, edits: []func(*datapack.Datapack){other}},
		{name: "no drive: the want as it was", mats: unsold, want: true},
		{name: "the private warehouse was not looked at", mats: sold, drive: true, post: func(r *rig) {
			r.wh = nil
			r.useWarehouse()
		}},
		{name: "the recipe is not learned", mats: sold, drive: true, post: func(r *rig) {
			r.w.Recipes.Dwarven = []int32{wsDearRcpA, wsDearRcpB, wsDearRcpC}
		}},
		{name: "the warehouse holds the rest", mats: unsold, drive: true, post: func(r *rig) {
			r.wh = nil
			r.useWarehouse()
			r.know(ore(5))
		}, want: true},
		{name: "the plan stopped at its work bound", mats: bottomless, drive: true, edits: []func(*datapack.Datapack){bottomlessChain}, post: func(r *rig) {
			for i := int32(1); i <= bottomlessDepth; i++ {
				r.w.Recipes.Dwarven = append(r.w.Recipes.Dwarven, 9500+i)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := partRig(t, tt.mats, tt.drive, tt.edits...)
			if tt.post != nil {
				tt.post(r)
				r.wantPartHook()
			}
			var got bool
			for _, w := range r.m.wantPieces() {
				got = got || w.Item() == wsPart
			}
			if got != tt.want {
				t.Fatalf("part wanted = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestSpecDriveHuntPart: the claim's pack reading is a gate of every hunt that carries a recipe of
// the board or a part of it.
func TestSpecDriveHuntPart(t *testing.T) {
	r := partRig(t, nil, true)
	reg := r.cfg.Market
	reg.SetDrive(&botclient.DriveBoard{Parts: []int32{wsPart}, Asks: []botclient.DriveAsk{{Scroll: 2203}}})
	for item, want := range map[int32]bool{wsPart: true, 2203: true, 1: false} {
		if got := r.m.driveHunt(&botclient.PartyHunt{Items: []int32{item}}); got != want {
			t.Errorf("driveHunt(%d) = %v, want %v", item, got, want)
		}
	}
}

// bottomlessDepth is the levels of bottomlessChain.
const bottomlessDepth = 7

// wsDeep is the first of the intermediates of bottomlessChain.
const wsDeep int32 = 9400

// bottomlessChain edits the datapack so that the item wsDeep+1 is made from ten of the next one,
// listed ten times over, seven levels down to the item a merchant sells: ten million nodes, far past the plan's work bound.
func bottomlessChain(dp *datapack.Datapack) {
	for i := int32(1); i <= bottomlessDepth; i++ {
		rid := 9500 + i
		next := datapack.Ingredient{ItemID: wsDeep + i + 1, Count: 1}
		if i == bottomlessDepth {
			next.ItemID = chainX
		}
		dp.Recipes[rid] = datapack.Recipe{ID: rid, Level: 1, SuccessRate: 100, Dwarven: true, Materials: slices.Repeat([]datapack.Ingredient{next}, 10), Product: datapack.Ingredient{ItemID: wsDeep + i, Count: 1}}
	}
}
