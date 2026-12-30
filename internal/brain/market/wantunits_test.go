package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The units of a workshop's want of a material (#1595): what one craft lacks, and through them the
// count a seller posts and the workshop claims. The material is skinTpl.

// materialRig is the armor rig whose boots take boots of skinTpl and whose first dear piece takes
// dear of it, skinTpl the craft's shortfall, on a board of its own.
func materialRig(t *testing.T, boots, dear int32, edits ...func(*datapack.Datapack)) *rig {
	t.Helper()
	r := newArmorRigWith(t, func(dp *datapack.Datapack) {
		rcp := dp.Recipes[wsBootsRcp]
		rcp.Materials = []datapack.Ingredient{{ItemID: skinTpl, Count: boots}}
		dp.Recipes[wsBootsRcp] = rcp
		if dear > 0 {
			rcp = dp.Recipes[wsDearRcpA]
			rcp.Materials = []datapack.Ingredient{{ItemID: skinTpl, Count: dear}}
			dp.Recipes[wsDearRcpA] = rcp
		}
		// The pieces are worth their materials, or no target is planned.
		dp.Prices[skinTpl], dp.Prices[wsBoots] = 100, 20000
		for _, e := range edits {
			e(dp)
		}
	})
	r.cfg.Market = botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, r.tm, 5, 150)
	r.materialHooks()
	return r
}

// materialHooks has the market's hunt shortfall be skinTpl and its gear the armor rig's (a rebuilt
// market loses both).
func (r *rig) materialHooks() {
	r.wantPartHook()
	r.m.d.Hooks.HuntShortfall = func() map[int32]bool { return map[int32]bool{skinTpl: true} }
}

// TestSpecWantUnitsShortfall: a workshop publishes a material in the units one craft lacks of its
// stock, the most over the targets and not their sum, one unit before its warehouse was looked at;
// a seller posts those units and the workshop claims them.
func TestSpecWantUnitsShortfall(t *testing.T) {
	stored := func(n int32) func(r *rig) {
		return func(r *rig) {
			r.wh = nil
			r.useWarehouse()
			r.know(botclient.WarehouseItem{ObjectID: 701, TemplateID: skinTpl, Count: n})
		}
	}
	// A shot whose craft takes 90 of the material, planned only from a crystal the workshop holds.
	shot := func(dp *datapack.Datapack) {
		rcp := dp.Recipes[wsShotRcp]
		rcp.Materials = []datapack.Ingredient{{ItemID: crystalD, Count: 1}, {ItemID: skinTpl, Count: 90}}
		dp.Recipes[wsShotRcp], dp.Prices[spiritshotD] = rcp, 500
	}
	withShot := func(crystals int32) func(r *rig) {
		return func(r *rig) {
			r.w.Recipes.Dwarven = append(r.w.Recipes.Dwarven, wsShotRcp)
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000000), {ObjectID: 900, TemplateID: crystalD, Count: crystals}}}, t0)
		}
	}
	// The boots take a chain past the plan's work bound besides.
	deep := func(dp *datapack.Datapack) {
		bottomlessChain(dp)
		rcp := dp.Recipes[wsBootsRcp]
		rcp.Materials = append(rcp.Materials, datapack.Ingredient{ItemID: wsDeep + 1, Count: 1})
		dp.Recipes[wsBootsRcp] = rcp
	}
	tests := []struct {
		name        string
		boots, dear int32
		edits       []func(*datapack.Datapack)
		post        func(r *rig)
		carried     int32
		want        int32
		offered     int32
	}{
		{name: "one craft's lack", boots: 40, carried: 60, want: 40, offered: 40},
		{name: "the most over the targets", boots: 25, dear: 40, carried: 60, want: 40, offered: 40},
		{name: "less the stock", boots: 40, post: stored(10), carried: 60, want: 30, offered: 30},
		{name: "the seller carries fewer", boots: 40, carried: 12, want: 40, offered: 12},
		{name: "the warehouse was not looked at", boots: 40, post: func(r *rig) {
			r.wh = nil
			r.useWarehouse()
		}, carried: 60, want: 1, offered: 1},
		{name: "a shot with its crystal", boots: 40, edits: []func(*datapack.Datapack){shot}, post: withShot(1), carried: 100, want: 90, offered: 90},
		{name: "no crystal: the shot is no want", boots: 40, edits: []func(*datapack.Datapack){shot}, post: withShot(0), carried: 100, want: 40, offered: 40},
		{name: "a plan stopped at its work bound", boots: 40, edits: []func(*datapack.Datapack){deep}, post: func(r *rig) {
			for i := int32(1); i <= bottomlessDepth; i++ {
				r.w.Recipes.Dwarven = append(r.w.Recipes.Dwarven, 9500+i)
			}
		}, carried: 60, want: 1, offered: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := materialRig(t, tt.boots, tt.dear, tt.edits...)
			if tt.post != nil {
				tt.post(r)
				r.materialHooks()
				r.m.d.Hooks.WorkshopGear = func() map[int32]int64 {
					return map[int32]int64{wsBoots: 1, wsDearA: 1, spiritshotD: 1}
				}
			}
			reg := r.cfg.Market
			r.m.d.Trade = trade.New(trade.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Recorder: r.m.d.Recorder, Shop: r.shop})
			r.m.publishWants(t0)
			v, _ := reg.Snapshot(0, t0)
			wants := v.Wants()
			if len(wants) != 1 || wants[0].Item() != skinTpl || wants[0].Units() != tt.want {
				t.Fatalf("published %+v, want %d of the material", wants, tt.want)
			}

			h := newTradeRig(t, reg, holder, adena(1000), botclient.Item{ObjectID: holdObj, TemplateID: skinTpl, Count: tt.carried})
			h.tm.Prices()[skinTpl] = 100
			h.publishAt(workshopListing(selfID, 0), 0)
			h.arrive()
			if !h.m.PostItemSale(t0) {
				t.Fatal("no post")
			}
			id := h.tr.Hand().ID
			if got := postedUnits(reg, id, t0); got != tt.offered {
				t.Fatalf("posted %d, want %d", got, tt.offered)
			}
			if got := r.m.BuysUnits(handover(t, reg, id, t0)); got != tt.offered {
				t.Fatalf("the workshop takes %d, want %d", got, tt.offered)
			}
		})
	}
}

// TestSpecWantUnitsHunters: a material's want in units draws no more hunters than one of one unit,
// two a workshop's want; a bot that claims it already keeps it, and a part of the drive draws two a
// unit.
func TestSpecWantUnitsHunters(t *testing.T) {
	tests := []struct {
		name    string
		wants   int
		hunting []int32
		part    bool
		open    bool
	}{
		{name: "room for a second", wants: 1, hunting: []int32{holder + 1}, open: true},
		{name: "two hunt the one want", wants: 1, hunting: []int32{holder + 1, holder + 2}},
		{name: "two wants take four", wants: 2, hunting: []int32{holder + 1, holder + 2, holder + 3}, open: true},
		{name: "two wants are full at four", wants: 2, hunting: []int32{holder + 1, holder + 2, holder + 3, holder + 4}},
		{name: "a claim held stays open", wants: 1, hunting: []int32{holder + 1, holder}, open: true},
		{name: "a part of the drive", wants: 1, hunting: []int32{holder + 1, holder + 2}, part: true, open: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := twoTowns()
			h := newTradeRig(t, reg, holder, adena(1000))
			if tt.part {
				reg.SetDrive(&botclient.DriveBoard{Parts: []int32{skinTpl}})
			}
			// The claims are taken while the want has room for them all, then the want is as tested.
			for i := range 4 {
				wantedUnits(reg, selfID+int32(i), 80, 100)
			}
			for _, bot := range tt.hunting {
				if !reg.ClaimWant(bot, skinTpl, false, time.Hour, t0) {
					t.Fatalf("no claim for %d", bot)
				}
			}
			for i := tt.wants; i < 4; i++ {
				reg.SetWants(selfID+int32(i), nil)
			}
			totals := h.m.huntTotals(t0)
			if len(totals) != 1 || totals[0].open != tt.open {
				t.Fatalf("totals %+v, want open %v", totals, tt.open)
			}
		})
	}
}
