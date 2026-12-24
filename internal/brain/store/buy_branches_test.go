package store

import (
	"math"
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The buy session's branches the walk tests leave to a narrower table: each case is one rule of the
// rows, the shortfall or the work predicate, with a fixture that tells the rule from its absence.

const (
	swordBT, swordBRcp = int32(9104), int32(9124)
	shotRcp            = int32(9125)
	soulshotD          = int32(1463)
)

// extraRecipes adds a second sword (swordBT, 2 ore, not in the book) and a Soulshot D recipe
// (3 ore and a Crystal D) to the fixture.
func extraRecipes(dp *datapack.Datapack) {
	dp.Recipes[swordBRcp] = datapack.Recipe{
		ID: swordBRcp, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 40,
		Materials: []datapack.Ingredient{{ItemID: oreT, Count: 2}}, Product: datapack.Ingredient{ItemID: swordBT, Count: 1},
	}
	dp.Recipes[shotRcp] = datapack.Recipe{
		ID: shotRcp, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 10,
		Materials: []datapack.Ingredient{{ItemID: oreT, Count: 3}, {ItemID: crystalD, Count: 1}}, Product: datapack.Ingredient{ItemID: soulshotD, Count: 1},
	}
	dp.Items[swordBT] = datapack.Item{ID: swordBT, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 40000}
	dp.Prices[swordBT], dp.Prices[soulshotD] = 40000, 100
}

func TestBuyNeedsBranches(t *testing.T) {
	base := map[int32]int64{oreT: 1, gemT: 2}
	tests := []struct {
		name  string
		edit  func(dp *datapack.Datapack)
		setup func(s *srig)
		want  map[int32]int64
	}{
		{
			name:  "a recipe outside the book is no target",
			edit:  extraRecipes,
			setup: func(s *srig) { s.gear[swordBT] = 1 },
			want:  base,
		},
		{
			name: "a learned second sword lacks its ore",
			edit: extraRecipes,
			setup: func(s *srig) {
				s.gear[swordBT] = 1
				s.w.Recipes.Dwarven = append(s.w.Recipes.Dwarven, swordBRcp)
			},
			want: map[int32]int64{oreT: 3, gemT: 2},
		},
		{
			name: "a shot lacking its crystal is no target",
			edit: extraRecipes,
			setup: func(s *srig) {
				s.gear[soulshotD] = 1
				s.w.Recipes.Dwarven = append(s.w.Recipes.Dwarven, shotRcp)
			},
			want: base,
		},
		{
			name: "adena is never a material",
			edit: func(dp *datapack.Datapack) {
				r := dp.Recipes[swordRcp]
				r.Materials = append(r.Materials, datapack.Ingredient{ItemID: adenaID, Count: 5000})
				dp.Recipes[swordRcp] = r
			},
			want: base,
		},
		{
			name: "the next target takes what the first left of the carried and the stock",
			edit: extraRecipes,
			setup: func(s *srig) {
				s.gear[swordBT] = 1
				s.w.Recipes.Dwarven = append(s.w.Recipes.Dwarven, swordBRcp)
				s.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{TemplateID: oreT, Count: 2}}}
			},
			want: map[int32]int64{oreT: 1, gemT: 2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newBuyRig(t, tt.edit)
			if tt.setup != nil {
				tt.setup(s)
			}
			if got := s.ss.BuyNeeds(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("BuyNeeds = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBuyWorkBranches(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		setup func(s *srig)
		want  bool
	}{
		{
			name: "the unit is priced at BuyMarkupMax, not the lowest draw", items: []botclient.Item{adena(650), ore1},
			setup: func(s *srig) { s.cfg.Persona.Workshop.BuyMarkupMin = 50 },
		},
		{
			name: "the unit at BuyMarkupMax is covered", items: []botclient.Item{adena(710), ore1}, want: true,
			setup: func(s *srig) { s.cfg.Persona.Workshop.BuyMarkupMin = 50 },
		},
		{name: "gear to crystallize needs a travel map as well", setup: func(s *srig) { s.cfg.Travel, s.gearWork = nil, true }},
		{name: "gear work with no unit of a material held", items: []botclient.Item{adena(1000)}, setup: func(s *srig) { s.gearWork = true }, want: true},
		{name: "no gear read, no gear work", items: []botclient.Item{adena(1000)}, setup: func(s *srig) { s.ss.r.GearWork = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newBuyRig(t, nil, tt.items...)
			if tt.setup != nil {
				tt.setup(s)
			}
			if got := s.ss.BuyWork(); got != tt.want {
				t.Fatalf("BuyWork = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBuyListRowsBranches(t *testing.T) {
	enchanted := []botwire.BuyStoreItem{{TemplateID: oreT, Count: 1, Enchant: 2}}
	tests := []struct {
		name   string
		items  []botclient.Item
		edit   func(dp *datapack.Datapack)
		manage []botwire.BuyStoreItem
		want   []botwire.BuyListRow
	}{
		{
			name: "a priced candidate the shortfall does not lack is never listed",
			edit: func(dp *datapack.Datapack) { dp.Prices[stoneT] = 100 },
			want: []botwire.BuyListRow{buyRow(gemT, 1, 280), buyRow(oreT, 1, 210)},
		},
		{
			name:   "the same price: the lower template first, whatever the manage list's order",
			items:  []botclient.Item{adena(2000), ore1, gem1},
			edit:   func(dp *datapack.Datapack) { dp.Prices[gemT] = 300 },
			manage: []botwire.BuyStoreItem{{TemplateID: gemT, Count: 1}, {TemplateID: oreT, Count: 1}},
			want:   []botwire.BuyListRow{buyRow(oreT, 1, 210), buyRow(gemT, 2, 210)},
		},
		{
			name:   "the candidate's enchant is the row's",
			manage: enchanted,
			want:   []botwire.BuyListRow{{TemplateID: oreT, Enchant: 2, Count: 1, Price: 210}},
		},
		{
			name:  "the adena a row took is off the next row's",
			items: []botclient.Item{adena(1000), gem1},
			want:  []botwire.BuyListRow{buyRow(gemT, 1, 280), buyRow(oreT, 1, 210)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newBuyRig(t, tt.edit, tt.items...)
			if tt.manage != nil {
				s.ss.buy.candidates = tt.manage
			}
			got := s.ss.buyListRows()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rows %+v, want %+v", got, tt.want)
			}
			var total int64
			for _, r := range got {
				total += int64(r.Count) * int64(r.Price)
			}
			if budget := s.ss.buyBudget(); total > budget {
				t.Fatalf("total %d over the budget %d", total, budget)
			}
		})
	}
}

// TestBuyListGearBranches: the gear rows' own rules, over the materials' rows (gem 2 at 280, ore 1
// at 210, 770 in all) and a floor of 500.
func TestBuyListGearBranches(t *testing.T) {
	cands := append([]botwire.BuyStoreItem{
		{TemplateID: helmT, Count: 1, ReferencePrice: 3000},
		{TemplateID: swordT, Count: 1, ReferencePrice: 50000},
	}, buyCands...)
	mats := []botwire.BuyListRow{buyRow(gemT, 2, 280), buyRow(oreT, 1, 210)}
	helm, sword := buyRow(helmT, 1, 2100), buyRow(swordT, 1, 35000)
	const floorAndMats = 500 + 770
	tests := []struct {
		name  string
		adena int32
		setup func(s *srig)
		cands []botwire.BuyStoreItem
		want  []botwire.BuyListRow
	}{
		{name: "the most valuable first", adena: 100000, want: append(slicesClone(mats), sword, helm)},
		{name: "cut to the row limit after the first", adena: 100000, setup: func(s *srig) { s.w.Self.StorageLimits.BuyStore = 3 }, want: append(slicesClone(mats), sword)},
		{name: "a budget that covers the row to the unit", adena: floorAndMats + 2100, want: append(slicesClone(mats), helm)},
		{name: "a budget one short of the row", adena: floorAndMats + 2099, want: mats},
		{name: "what a row took is off the next", adena: floorAndMats + 36000, want: append(slicesClone(mats), sword)},
		{
			name: "a candidate of no units", adena: 20000, want: mats,
			cands: []botwire.BuyStoreItem{{TemplateID: helmT}, buyCands[0], buyCands[2]},
		},
		{
			name: "a template the shortfall lacks is no gear row", adena: 20000, want: append(slicesClone(mats), helm),
			setup: func(s *srig) { s.buyGear[oreT] = true },
		},
		{name: "no reading of Crystal D's shortage", adena: 20000, setup: func(s *srig) { s.ss.r.CrystalDShort = nil }, want: mats},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newBuyRig(t, nil, adena(tt.adena), ore1, gem1)
			s.short, s.buyGear = true, map[int32]bool{swordT: true, helmT: true}
			s.ss.buy.candidates = cands
			if tt.cands != nil {
				s.ss.buy.candidates = tt.cands
			}
			if tt.setup != nil {
				tt.setup(s)
			}
			got := s.ss.buyListRows()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rows %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestBuyListRowsAgain: a second list of the same session replaces the rows kept for the board and
// the held objects of the first.
func TestBuyListRowsAgain(t *testing.T) {
	s := newBuyRig(t, nil, adena(20000), ore1, gem1, botclient.Item{ObjectID: 9601, TemplateID: helmT, Count: 1})
	s.short, s.buyGear = true, map[int32]bool{helmT: true}
	s.ss.buy.candidates = append([]botwire.BuyStoreItem{{TemplateID: helmT, Count: 1}}, buyCands...)
	first := s.ss.buyListRows()
	if s.ss.buy.held == nil || len(s.ss.buy.rows) != len(first) {
		t.Fatalf("first list: held %v rows %d, want the gear noted and %d rows", s.ss.buy.held, len(s.ss.buy.rows), len(first))
	}
	s.short = false
	second := s.ss.buyListRows()
	if s.ss.buy.held != nil || len(s.ss.buy.rows) != len(second) || len(second) >= len(first) {
		t.Errorf("second list: held %v rows %d of %d, want no held objects and its own rows", s.ss.buy.held, len(s.ss.buy.rows), len(second))
	}
}

func TestBuyPriceClamp(t *testing.T) {
	s := newBuyRig(t, func(dp *datapack.Datapack) { dp.Prices[oreT] = math.MaxInt32 })
	if got := s.ss.buyPrice(oreT, 200); got != math.MaxInt32 {
		t.Errorf("buyPrice over int32 = %d, want the largest int32", got)
	}
	if got := s.ss.buyPrice(oreT, 100); got != math.MaxInt32 {
		t.Errorf("buyPrice at the reference = %d, want the largest int32", got)
	}
}

// TestBuyMarkupFloor: a persona with no markup draws one percent at least.
func TestBuyMarkupFloor(t *testing.T) {
	mine := botclient.PrivateStoreManageListBuy{OwnerID: selfID, Candidates: buyCands}
	for _, rand := range []bool{true, false} {
		s := newBuyRig(t, nil)
		s.cfg.Persona.Workshop.BuyMarkupMin, s.cfg.Persona.Workshop.BuyMarkupMax = 0, 0
		if !rand {
			s.rig.s.d.Rand = nil
		}
		s.rig.s.setStep(askManage)
		s.ss.BuyManageList(mine)
		if s.ss.buy.markup != 1 {
			t.Errorf("random source %v: markup %d, want 1", rand, s.ss.buy.markup)
		}
	}
}

func TestBuyWanted(t *testing.T) {
	l := buyListed{row: buyRow(oreT, 2, 210), atList: 1}
	for _, c := range []struct {
		carried int64
		want    int32
	}{{0, 2}, {1, 2}, {2, 1}, {3, 0}, {9, 0}} {
		if got := l.wanted(c.carried); got != c.want {
			t.Errorf("wanted(%d) = %d, want %d", c.carried, got, c.want)
		}
	}
}

// TestBuyMarketRows: each listed row with its units and the units still wanted.
func TestBuyMarketRows(t *testing.T) {
	s := newBuyRig(t, nil)
	s.ss.buyListRows()
	row := func(item, count, price, wanted int32) botclient.MarketBuyRow {
		var r botclient.MarketBuyRow
		r.SetItem(item)
		r.SetCount(count)
		r.SetPrice(price)
		r.SetWanted(wanted)
		return r
	}
	want := []botclient.MarketBuyRow{row(gemT, 1, 280, 1), row(oreT, 1, 210, 1)}
	if got := s.ss.buyMarketRows(); !reflect.DeepEqual(got, want) {
		t.Errorf("rows %+v, want %+v", got, want)
	}
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000), ore1, {ObjectID: 9502, TemplateID: gemT, Count: 2}}}, t0)
	want[0] = row(gemT, 1, 280, 0)
	if got := s.ss.buyMarketRows(); !reflect.DeepEqual(got, want) {
		t.Errorf("rows %+v after a gem sold, want %+v", got, want)
	}
}

// TestBuyCountBought: a session counts what it took in once, and only while its store is open.
func TestBuyCountBought(t *testing.T) {
	s := newBuyRig(t, nil)
	s.ss.buyListRows()
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000), ore1, {ObjectID: 9502, TemplateID: gemT, Count: 2}}}, t0)
	s.rig.s.setStep(manage)
	s.ss.countBought()
	if s.rig.s.Bought() != 0 || s.rig.s.Spent() != 0 || s.ss.buy.rows != nil {
		t.Fatalf("a store not listed counted %d for %d, rows %v, want none and the rows spent", s.rig.s.Bought(), s.rig.s.Spent(), s.ss.buy.rows)
	}
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000), ore1, gem1}}, t0)
	s.ss.buyListRows()
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000), ore1, {ObjectID: 9502, TemplateID: gemT, Count: 2}}}, t0)
	s.rig.s.setStep(open)
	s.ss.countBought()
	s.ss.countBought()
	if s.rig.s.Bought() != 1 || s.rig.s.Spent() != 280 {
		t.Errorf("bought %d spent %d, want the one gem for 280 counted once", s.rig.s.Bought(), s.rig.s.Spent())
	}
}

// TestBuyGearBoughtOnly: a bot with no mark reader notes nothing; a bought object of a material row
// is no gear.
func TestBuyGearBoughtOnly(t *testing.T) {
	helm := botclient.Item{ObjectID: 9601, TemplateID: helmT, Count: 1}
	s := newBuyRig(t, nil, adena(20000), ore1, gem1, helm)
	s.short, s.buyGear = true, map[int32]bool{helmT: true}
	s.ss.buy.candidates = append([]botwire.BuyStoreItem{{TemplateID: helmT, Count: 1}}, buyCands...)
	s.ss.buyListRows()
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(20000), ore1, gem1, {ObjectID: 9610, TemplateID: gemT, Count: 1}, helm}}, t0)
	s.ss.noteBought()
	if s.marked != nil {
		t.Errorf("marked %v for a bought gem, want none", s.marked)
	}
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(20000), ore1, gem1, helm, {ObjectID: 9611, TemplateID: helmT, Count: 1}}}, t0)
	s.ss.r.MarkBought = nil
	s.ss.noteBought()
}

// TestBuyInventoryGear: the gear a fighter sold is noted before the shortfall is checked, and a
// filled gear row ends the session only while Crystal D is short no more or the row is filled.
func TestBuyInventoryGear(t *testing.T) {
	helm := botclient.Item{ObjectID: 9601, TemplateID: helmT, Count: 1}
	tests := []struct {
		name  string
		short bool
		// helms is the objects of helmT carried after the sale; metal the materials met.
		extra []botclient.Item
		ends  bool
	}{
		{name: "the gear row filled, Crystal D short: the session ends", short: true, extra: []botclient.Item{{ObjectID: 9602, TemplateID: helmT, Count: 1}}, ends: true},
		{name: "the gear row still wanted, Crystal D short", short: true},
		{name: "the gear row still wanted, Crystal D not short", ends: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newBuyRig(t, nil, adena(20000), ore1, gem1, helm)
			s.short, s.buyGear = true, map[int32]bool{helmT: true}
			s.ss.buy.candidates = append([]botwire.BuyStoreItem{{TemplateID: helmT, Count: 1}}, buyCands...)
			s.ss.buyListRows()
			s.rig.s.setStep(open)
			s.w.Self.StoreType = typeBuy
			s.short = tt.short
			items := append([]botclient.Item{adena(20000), {ObjectID: 9501, TemplateID: oreT, Count: 2}, {ObjectID: 9502, TemplateID: gemT, Count: 3}, helm}, tt.extra...)
			s.w.Apply(botclient.ItemList{Items: items}, t0)
			s.ss.BuyInventory()
			if got := s.rig.s.step == quit; got != tt.ends {
				t.Errorf("step %d, want the session ended %v", s.rig.s.step, tt.ends)
			}
			if len(tt.extra) > 0 && !reflect.DeepEqual(s.marked, []int32{9602}) {
				t.Errorf("marked %v, want the helm bought", s.marked)
			}
		})
	}
}

// TestBuyPacketsNoRows: a buy store with no row to list writes no list.
func TestBuyPacketsNoRows(t *testing.T) {
	s := newBuyRig(t, nil, adena(500))
	if got := s.ss.buyPackets().List(); got != nil {
		t.Errorf("list %x with nothing to buy, want none", got)
	}
	s = newBuyRig(t, nil)
	if got := s.ss.buyPackets().List(); got == nil {
		t.Error("no list with rows to buy")
	}
}
