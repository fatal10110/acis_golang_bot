package workshop

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The weights of the unload tests' items: the sword is a learned target's
// product (sale stock), idleTpl what the bot keeps and does not use, ore a
// chain's material.
const (
	idleTpl     int32 = 9900
	swordWeight int32 = 5000
	idleWeight  int32 = 4000
	helmWeight  int32 = 6000
)

// unloadData puts the unload tests' weights in the fixture.
func unloadData(dp *datapack.Datapack) {
	dp.EtcItems = map[int32]datapack.EtcItem{idleTpl: {Weight: idleWeight}, wsOre: {Weight: 10}, botclient.CrystalD: {Weight: 10}}
	for id, weight := range map[int32]int32{wsSword: swordWeight, wsHelm: helmWeight} {
		it := dp.Items[id]
		it.Weight = weight
		dp.Items[id] = it
	}
}

// loaded is a workshop whose limit is 100000, at load, carrying items, the
// private warehouse known to hold stored; the errand's stash rows are idle.
// edits change the datapack past unloadData.
func loaded(t *testing.T, load int32, items []Item, stored []botclient.WarehouseItem, edits ...func(*datapack.Datapack)) *rig {
	t.Helper()
	r := newRigWith(t, func(dp *datapack.Datapack) {
		unloadData(dp)
		for _, edit := range edits {
			edit(dp)
		}
	}, items...)
	r.w.Self.Load, r.w.Self.MaxLoad = load, 100000
	r.wh.private = botclient.WarehouseStatus{Known: true, Contents: stored}
	for _, it := range items {
		if it.TemplateID == idleTpl {
			r.wh.stash = append(r.wh.stash, Row{TemplateID: idleTpl, Count: it.Count, Object: it.ObjectID})
		}
	}
	return r
}

// TestStockRequestUnloads checks a bag at unloadPercent of the weight limit or
// more, or near its slot limit, is unloaded until it is under both: what the bot
// does not use first, then the sale stock.
func TestStockRequestUnloads(t *testing.T) {
	bag := []Item{stack(20, idleTpl, 1), stack(11, wsSword, 1), stack(10, wsSword, 1), stack(12, wsSword, 1)}
	idle := Row{TemplateID: idleTpl, Count: 1, Object: 20}
	sword := func(obj int32) Row { return Row{TemplateID: wsSword, Count: 1, Object: obj} }
	worn := stack(10, wsSword, 1)
	worn.Equipped = true
	for _, tt := range []struct {
		name  string
		load  int32
		limit int32
		bag   []Item
		want  []Row
	}{
		{name: "past the band", load: 52000, bag: bag, want: []Row{idle, sword(10), sword(11)}},
		{name: "just under the band", load: 49900, bag: bag, want: []Row{idle, sword(10), sword(11)}},
		{name: "at the unload percent", load: 40000, bag: bag, want: []Row{idle}},
		{name: "under it", load: 39999, bag: bag},
		// Four items of eleven slots, five of them near the limit (view.FreeSlots):
		// three rows make five free.
		{name: "a full bag", load: 1000, limit: 11, bag: bag, want: []Row{idle, sword(10), sword(11)}},
		{name: "a worn piece stays", load: 90000, bag: []Item{worn}},
		{name: "the heaviest sale stock first", load: 44000, bag: []Item{stack(11, wsSword, 1), stack(13, wsHelm, 1)}, want: []Row{{TemplateID: wsHelm, Count: 1, Object: 13}}},
		{name: "the crystals are sale stock", load: 90000, bag: []Item{stack(14, botclient.CrystalD, 50)}, want: []Row{{TemplateID: botclient.CrystalD, Count: 50, Object: 14}}},
		// 1000 ore weigh 10000: the materials' own rows leave the bag under it.
		{name: "what the materials' rows take", load: 45000, bag: []Item{stack(30, wsOre, 1000), stack(11, wsSword, 1)}, want: []Row{{TemplateID: wsOre, Count: 998}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := loaded(t, tt.load, tt.bag, nil)
			r.w.Self.InvLimit = tt.limit
			got := r.ws.stockRequest(t0)
			if !slices.Equal(got.Deposit, tt.want) || len(got.Withdraw) != 0 {
				t.Fatalf("request = withdraw %v deposit %v, want the deposit %v", got.Withdraw, got.Deposit, tt.want)
			}
		})
	}
}

// TestStockRequestUnloadKeeps checks what the unload leaves carried whatever the
// load: what the persona's own hook keeps and a stack the crafts take.
func TestStockRequestUnloadKeeps(t *testing.T) {
	r := loaded(t, 90000, []Item{stack(10, wsSword, 1), stack(30, wsOre, 2)}, nil)
	r.ws.holds = func(_ *botclient.World, it Item) Hold { return Hold{Keep: it.TemplateID == wsSword} }
	if got := r.ws.stockRequest(t0); len(got.Deposit) != 0 {
		t.Fatalf("deposit %v, want the held sword and the chain's ore carried", got.Deposit)
	}
}

// TestStockRequestUnloadTakes checks the unload leaves a stack the request's
// crafts take, an idle one that weighs nothing while the slots are enough, and
// counts the slot a withdrawal fills.
func TestStockRequestUnloadTakes(t *testing.T) {
	r := loaded(t, 90000, []Item{stack(10, wsSword, 1), stack(11, wsHelm, 1), stack(20, idleTpl, 1)}, nil)
	r.wh.stash = []Row{{TemplateID: 9901, Count: 1, Object: 20}}
	req := Request{}
	r.ws.unload(&req, r.ws.keepSets(t0), map[int32]int64{wsHelm: 1})
	if want := []Row{{TemplateID: wsSword, Count: 1, Object: 10}}; !slices.Equal(req.Deposit, want) {
		t.Fatalf("deposit %v, want %v", req.Deposit, want)
	}
	r = loaded(t, 1000, []Item{stack(11, wsSword, 1)}, nil)
	r.w.Self.InvLimit = 11
	req = Request{Withdraw: []Row{{TemplateID: wsOre, Count: 1}}}
	r.ws.unload(&req, r.ws.keepSets(t0), nil)
	if want := []Row{{TemplateID: wsSword, Count: 1, Object: 11}}; !slices.Equal(req.Deposit, want) {
		t.Fatalf("deposit %v, want %v: the withdrawal fills the fifth free slot", req.Deposit, want)
	}
}

// TestStockRequestUnloadCrystalGear checks sale stock the craft step
// crystallizes is not banked by the unload.
func TestStockRequestUnloadCrystalGear(t *testing.T) {
	r := loaded(t, 90000, []Item{stack(10, wsSword, 1), stack(11, wsSword, 1)}, nil, dGear)
	r.w.Skills[skillCrystallize] = botclient.KnownSkill{ID: skillCrystallize, Level: 1}
	r.ws.MarkBought(10)
	if got, want := r.ws.stockRequest(t0).Deposit, []Row{{TemplateID: wsSword, Count: 1, Object: 11}}; !slices.Equal(got, want) {
		t.Fatalf("deposit %v, want %v: the piece bought to crystallize stays", got, want)
	}
}

// TestLogLoadAtCraftStep checks the craft step logs the load the stock request
// left.
func TestLogLoadAtCraftStep(t *testing.T) {
	r := loaded(t, 1000, nil, nil)
	var log bytes.Buffer
	r.ws.d.Log = slog.New(slog.NewTextHandler(&log, nil))
	r.ws.Rotate(t0)
	r.ws.step = stepCraft
	r.ws.Rule(t0)
	if n := strings.Count(log.String(), "workshop town spell load"); n != 1 {
		t.Fatalf("%d load lines at the craft step, want one: %s", n, log.String())
	}
}

// TestStockRequestSaleStockBack checks stored sale stock comes back while the
// bag stays under unloadPercent with it.
func TestStockRequestSaleStockBack(t *testing.T) {
	stored := []botclient.WarehouseItem{{ObjectID: 700, TemplateID: wsSword, Count: 1}, {ObjectID: 701, TemplateID: wsSword, Count: 1}}
	for _, tt := range []struct {
		name  string
		load  int32
		limit int32
		want  []Row
	}{
		{name: "room for one", load: 30000, want: []Row{{TemplateID: wsSword, Count: 1, Object: 700}}},
		{name: "room for both", load: 1000, want: []Row{{TemplateID: wsSword, Count: 1, Object: 700}, {TemplateID: wsSword, Count: 1, Object: 701}}},
		{name: "no room", load: 35000},
		{name: "a valuable", load: 1000},
		{name: "no slot to spare", load: 1000, limit: 10},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := loaded(t, tt.load, nil, stored)
			r.w.Self.InvLimit = tt.limit
			if tt.name == "a valuable" {
				r.wh.kept = map[int32]bool{wsSword: true}
			}
			if got := r.ws.stockRequest(t0); !slices.Equal(got.Withdraw, tt.want) {
				t.Fatalf("withdraw %v, want %v", got.Withdraw, tt.want)
			}
		})
	}
}

// TestStockRequestCrystalsBack checks stored crystals come back as many as the
// weight left takes.
func TestStockRequestCrystalsBack(t *testing.T) {
	r := loaded(t, 39000, nil, []botclient.WarehouseItem{{ObjectID: 700, TemplateID: botclient.CrystalD, Count: 5000}})
	want := []Row{{TemplateID: botclient.CrystalD, Count: 99, Object: 700}}
	if got := r.ws.stockRequest(t0); !slices.Equal(got.Withdraw, want) {
		t.Fatalf("withdraw %v, want %v", got.Withdraw, want)
	}
}

// TestStockRequestWaitingChainFits checks a chain that waits for a purchase
// keeps its parts carried only while they leave the bag under the half-speed
// band.
func TestStockRequestWaitingChainFits(t *testing.T) {
	heavy := func(dp *datapack.Datapack) {
		armorData(dp)
		if dp.EtcItems == nil {
			dp.EtcItems = map[int32]datapack.EtcItem{}
		}
		dp.EtcItems[armPart] = datapack.EtcItem{Weight: 100}
		dp.EtcItems[idleTpl] = datapack.EtcItem{Weight: idleWeight}
	}
	for _, tt := range []struct {
		name string
		load int32
		want []Row
	}{
		{name: "they fit", load: 29000, want: []Row{{TemplateID: armPart, Count: 2}}},
		// Not taken: one unit of its base material is still carried to list.
		{name: "they do not", load: 49900, want: []Row{{TemplateID: armPart, Count: 1}}},
		// The unload takes the idle stack out first: the parts fit what stays.
		{name: "they fit once unloaded", load: 52000, want: []Row{{TemplateID: armPart, Count: 2}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigWith(t, heavy)
			r.w.Recipes.Dwarven = []int32{armBootsRcp}
			r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 2}
			r.w.Self.Load, r.w.Self.MaxLoad = tt.load, 100000
			r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{ObjectID: 700, TemplateID: armPart, Count: 2}}}
			if tt.load > 50000 {
				r.w.Apply(botclient.ItemList{Items: []botclient.Item{stack(20, idleTpl, 1)}}, t0)
				r.wh.stash = []Row{{TemplateID: idleTpl, Count: 1, Object: 20}}
			}
			if got := r.ws.stockRequest(t0); !slices.Equal(got.Withdraw, tt.want) {
				t.Fatalf("withdraw %v, want %v", got.Withdraw, tt.want)
			}
		})
	}
}

// TestSheds checks the shop errand is told to sell the junk only in a town spell
// whose bag wants unloading.
func TestSheds(t *testing.T) {
	r := loaded(t, 45000, nil, nil)
	if r.ws.Sheds() {
		t.Error("Sheds before a town spell")
	}
	r.ws.Rotate(t0)
	if !r.ws.Sheds() {
		t.Error("no Sheds in a town spell over the unload percent")
	}
	r.w.Self.Load = 1000
	if r.ws.Sheds() {
		t.Error("Sheds under the unload percent")
	}
}

// TestLogLoad checks the town spell's load line: the band, the load and the
// slots, and the heaviest stacks while the bag still wants unloading.
func TestLogLoad(t *testing.T) {
	for _, tt := range []struct {
		load int32
		want []string
	}{
		{load: 52000, want: []string{`msg="workshop town spell load"`, "band=1", "load=52000", "max_load=100000", "slots=2", `heaviest="9101x1=5000 9900x1=4000"`}},
		{load: 1000, want: []string{"band=0", `heaviest=""`}},
	} {
		r := loaded(t, tt.load, []Item{stack(20, idleTpl, 1), stack(10, wsSword, 1)}, nil)
		var log bytes.Buffer
		r.ws.d.Log = slog.New(slog.NewTextHandler(&log, nil))
		r.ws.logLoad()
		for _, want := range tt.want {
			if !strings.Contains(log.String(), want) {
				t.Errorf("load %d: line %q lacks %s", tt.load, log.String(), want)
			}
		}
	}
}
