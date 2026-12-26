package market

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The shipped Mithril Boots' intermediates (#1580): Crafted Leather (recipe 41, scroll 2148) and
// High Grade Suede (recipe 33, scroll 2140), and the materials of their recipes; under them (#1593)
// Cord (recipe 26, scroll 1817), Leather (25, 1814) and Coarse Bone Powder (31, 2138), and under
// Cord the Steel (scroll 2137), a third level.
const (
	cordRcp, leatherMatRcp       int32 = 26, 25
	boneRcp                      int32 = 31
	cordScroll, leatherMatScroll int32 = 1817, 1814
	boneScroll, steelScroll      int32 = 2138, 2137
	cordWorth, leatherMatWorth   int64 = 10400, 28800 // 325 and 900, each times the 32 lacked

	leatherRcp, suedeRcp         int32 = 41, 33
	leatherScroll, suedeScroll   int32 = 2148, 2140
	cord, plainLeather, coal     int32 = 1884, 1882, 1870
	bonePowder, suedeHide        int32 = 1881, 1866
	leatherWorth, suedeWorth     int64 = 45600, 2400 // the item's price (5700, 2400) times the count the boots lack (8, 1)
	cordLack, boneLack, hideLack int32 = 32, 1, 3
)

// intermediateScrolls are the plan's wants of the intermediates' scrolls: the other wants are
// the gear targets' scrolls, which the shipped datapack has many of.
func intermediateScrolls(c *workshopBuys) []needs.Want {
	var out []needs.Want
	for _, w := range c.scrolls {
		switch w.Item {
		case leatherScroll, suedeScroll, cordScroll, leatherMatScroll, boneScroll, steelScroll:
			out = append(out, w)
		}
	}
	return out
}

func scrollRow(item int32, most int64) needs.Want {
	return needs.Want{Row: needs.Row{Item: item, Count: 1}, Tier: needs.TierWorkshop, Most: most}
}

// TestPlanWorkshopWantsChainScroll plans the shipped Mithril Boots of a workshop of Create Item 4
// that lacks the recipes of the Crafted Leather and the High Grade Suede: it asks for the one
// scroll that unlocks the dearer lack (eight Crafted Leather), not both, and not one whose recipe
// would not unlock the lack (a craft level over the workshop's). With the recipe known the lack is
// the recipe's materials, whose scrolls are asked for the same way (#1593), and no deeper than
// those: with every recipe of two levels known the Steel of the Cord is a material (#1580).
func TestPlanWorkshopWantsChainScroll(t *testing.T) {
	tests := []struct {
		name   string
		book   []int32
		items  []botclient.Item
		edit   func(map[int32]datapack.Recipe)
		scroll []needs.Want
	}{
		{name: "neither known: the Crafted Leather's", scroll: []needs.Want{scrollRow(leatherScroll, leatherWorth)}},
		{
			name:   "the Crafted Leather's scroll carried: the suede's next",
			items:  []botclient.Item{{ObjectID: 31, TemplateID: leatherScroll, Count: 1}},
			scroll: []needs.Want{scrollRow(suedeScroll, suedeWorth)},
		},
		{
			name:   "the Crafted Leather's recipe over the craft level: it unlocks nothing",
			edit:   func(r map[int32]datapack.Recipe) { rc := r[leatherRcp]; rc.Level = 5; r[leatherRcp] = rc },
			scroll: []needs.Want{scrollRow(suedeScroll, suedeWorth)},
		},
		{name: "the Crafted Leather's known: its Leather's", book: []int32{leatherRcp}, scroll: []needs.Want{scrollRow(leatherMatScroll, leatherMatWorth)}},
		{
			name:   "the Leather's scroll carried: the Cord's next",
			book:   []int32{leatherRcp},
			items:  []botclient.Item{{ObjectID: 31, TemplateID: leatherMatScroll, Count: 1}},
			scroll: []needs.Want{scrollRow(cordScroll, cordWorth)},
		},
		{name: "two levels known: no Steel's", book: []int32{leatherRcp, suedeRcp, leatherMatRcp, cordRcp, boneRcp}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := shippedBootsRigWith(t, tt.edit, tt.items...)
			r.w.Recipes.Dwarven = append(r.w.Recipes.Dwarven, tt.book...)
			r.m.planWorkshopWants(t0)
			c := &r.m.buys
			if got := intermediateScrolls(c); !slices.Equal(got, tt.scroll) {
				t.Fatalf("intermediate scroll wants = %+v, want %+v", got, tt.scroll)
			}
			if len(tt.scroll) > 0 && c.chain != tt.scroll[0] || len(tt.scroll) == 0 && c.chain.Item != 0 {
				t.Fatalf("chain want = %+v, want %+v", c.chain, tt.scroll)
			}
		})
	}
}

// TestPlanWorkshopWantsChainScrollManaged: a scroll the drive manages is no chain want, the
// workshop it assigned asks for it (docs/recipe-drive.md), so the next intermediate's is.
func TestPlanWorkshopWantsChainScrollManaged(t *testing.T) {
	r := shippedBootsRig(t)
	reg := botclient.NewStoreRegistry([]Point{{}}, r.tm, 5, 150)
	r.cfg.Market = reg
	reg.SetDrive(&botclient.DriveBoard{Asks: []botclient.DriveAsk{{Scroll: leatherScroll, Recipe: leatherRcp, Level: 4, Workshops: 2, Worth: 100_000}}})
	r.m.planWorkshopWants(t0)
	if want, got := []needs.Want{scrollRow(suedeScroll, suedeWorth)}, intermediateScrolls(&r.m.buys); !slices.Equal(got, want) {
		t.Fatalf("intermediate scroll wants = %+v, want %+v", got, want)
	}
}

// TestPlanWorkshopWantsChainMaterials: with the Crafted Leather's and the suede's recipes known
// the chain's lacks are the recipes' base materials, which the demand ledger asks for like any
// other lack: 32 Cord, Leather and Coal for the eight Crafted Leather and the bone powder and
// suede for the High Grade Suede, and neither intermediate (#1580).
func TestPlanWorkshopWantsChainMaterials(t *testing.T) {
	r := shippedBootsRig(t)
	r.w.Recipes.Dwarven = append(r.w.Recipes.Dwarven, leatherRcp, suedeRcp)
	r.m.planWorkshopWants(t0)
	got := make(map[int32]int32)
	for _, g := range r.m.buys.lacks {
		got[g.ItemID] = g.Count
	}
	for item, n := range map[int32]int32{cord: cordLack, plainLeather: cordLack, coal: cordLack, bonePowder: boneLack, suedeHide: hideLack} {
		if got[item] != n {
			t.Errorf("lack of %d = %d, want %d (lacks %v)", item, got[item], n, r.m.buys.lacks)
		}
	}
	if got[leather] != 0 || got[suede] != 0 {
		t.Errorf("lacks %v still hold an intermediate", r.m.buys.lacks)
	}
	wanted := make(map[int32]bool)
	for _, w := range r.m.workshopWants() {
		wanted[w.Item] = true
	}
	for _, item := range []int32{cord, plainLeather, coal, bonePowder, suedeHide} {
		if !wanted[item] {
			t.Errorf("the workshop tier does not want item %d", item)
		}
	}
}

// TestChainScrollWantPieces: the intermediate scroll of the plan is posted on the market board
// at its capped worth, and no longer once the workshop carries it.
func TestChainScrollWantPieces(t *testing.T) {
	r := shippedBootsRig(t)
	r.m.planWorkshopWants(t0)
	price := func() map[int32]int64 {
		out := make(map[int32]int64)
		for _, w := range r.m.wantPieces() {
			out[w.Item()] = w.Price()
		}
		return out
	}
	if got := price()[leatherScroll]; got != leatherWorth {
		t.Fatalf("the board's price for scroll %d = %d, want %d", leatherScroll, got, leatherWorth)
	}
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 31, TemplateID: leatherScroll, Count: 1}}}}, t0)
	if _, ok := price()[leatherScroll]; ok {
		t.Fatalf("scroll %d posted while carried", leatherScroll)
	}
}

// TestChainIntermediatesBought: a workshop that lacks the intermediates' recipes lists them among
// the lacks the market errand and the buy store look for, as another workshop's or a player's
// intermediate for sale: each has a reference price and no spawned merchant sells it (the buy
// store's rows, store.BuyListable), so no new store kind is needed (#1580).
func TestChainIntermediatesBought(t *testing.T) {
	r := shippedBootsRig(t)
	r.m.planWorkshopWants(t0)
	got := make(map[int32]int32)
	for _, g := range r.m.buys.lacks {
		got[g.ItemID] = g.Count
	}
	for item, n := range map[int32]int32{leather: 8, suede: 1} {
		if got[item] != n {
			t.Errorf("lack of %d = %d, want %d (lacks %v)", item, got[item], n, r.m.buys.lacks)
		}
		if r.tm.Prices()[item] <= 0 || r.tm.SpawnedSold()[item] {
			t.Errorf("item %d: price %d, spawned merchant sells it %v: the buy store would not list it", item, r.tm.Prices()[item], r.tm.SpawnedSold()[item])
		}
	}
}

// TestPlanWorkshopWantsChainScrollPage: with one place left on the dwarven page the intermediate's
// scroll takes it, so no scroll of a target the workshop has not begun is planned beside it.
func TestPlanWorkshopWantsChainScrollPage(t *testing.T) {
	r := shippedBootsRig(t)
	r.w.Self.StorageLimits.DwarfRecipe = int32(len(r.w.Recipes.Dwarven)) + 1
	r.m.planWorkshopWants(t0)
	if want := []needs.Want{scrollRow(leatherScroll, leatherWorth)}; !slices.Equal(r.m.buys.scrolls, want) {
		t.Fatalf("scroll wants = %+v, want %+v", r.m.buys.scrolls, want)
	}
}
