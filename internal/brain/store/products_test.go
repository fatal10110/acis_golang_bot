package store

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

var (
	sword1  = botclient.Item{ObjectID: 9701, TemplateID: swordT, Count: 1}
	helm1   = botclient.Item{ObjectID: 9702, TemplateID: helmT, Count: 1}
	crysD   = botclient.Item{ObjectID: 9703, TemplateID: crystalD, Count: 10}
	crysC   = botclient.Item{ObjectID: 9704, TemplateID: crystalC, Count: 4}
	scroll1 = botclient.Item{ObjectID: 9705, TemplateID: scrollT, Count: 1}
)

func cand(it botclient.Item) botclient.StoreItem {
	return botclient.StoreItem{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count}
}

// newProductsRig is a workshop carrying products and adena, the sell store of its products picked
// as the town spell does; the candidates are the carried items.
func newProductsRig(t testing.TB, edit func(dp *datapack.Datapack), items ...botclient.Item) *srig {
	t.Helper()
	s := newSessionRig(t, edit, items...)
	s.rig.s.SetProducts(true)
	s.scroll = map[int32][]int32{scrollT: {swordRcp}}
	for _, it := range items {
		if it.TemplateID != adenaID {
			s.rig.s.candidates = append(s.rig.s.candidates, cand(it))
		}
	}
	return s
}

// merchant makes a spawned merchant sell template t at price.
func merchant(t, price int32) func(dp *datapack.Datapack) {
	return func(dp *datapack.Datapack) {
		dp.NPCs = map[int32]datapack.NPC{30001: {Type: "Merchant"}}
		dp.Spawnlist = &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{{NPCID: 30001, Positions: []datapack.Position{{X: 100}}}}}}}
		dp.BuyLists = append(dp.BuyLists, datapack.BuyList{ID: 1, NPCID: 30001, Products: []datapack.Product{{ItemID: t, Price: price}}})
	}
}

// TestProductItem: what the sell store of the workshop's products lists.
func TestProductItem(t *testing.T) {
	tests := []struct {
		name  string
		it    botclient.Item
		edit  func(dp *datapack.Datapack)
		setup func(s *srig)
		want  bool
	}{
		{name: "a learned target's product", it: sword1, want: true},
		{name: "equipped", it: func() botclient.Item { i := sword1; i.Equipped = true; return i }()},
		{name: "the one weapon fallen back to", it: sword1, setup: func(s *srig) { s.rig.s.d.KeepsFallback = func(it Item) bool { return it.ObjectID == sword1.ObjectID } }},
		{name: "a quest item", it: func() botclient.Item { i := sword1; i.SubCategory = botclient.SubCategoryQuest; return i }()},
		{name: "augmented", it: func() botclient.Item { i := sword1; i.Augmentation = 7; return i }()},
		{name: "worn next", it: sword1, setup: func(s *srig) { s.rig.s.d.WearsNext = func(botclient.Item) bool { return true } }},
		{name: "no reference price", it: botclient.Item{ObjectID: 9706, TemplateID: stoneT, Count: 1}},
		{name: "a product no target makes", it: botclient.Item{ObjectID: 9707, TemplateID: shieldT, Count: 1}},
		{name: "a product a chain takes as a material", it: sword1, setup: func(s *srig) { s.keep.Materials[swordT] = true }},
		{name: "released to crystallize", it: sword1, setup: func(s *srig) { s.released = map[int32]bool{sword1.ObjectID: true} }},
		{name: "crystal D", it: crysD, want: true},
		{name: "crystal C", it: crysC, want: true},
		{name: "a recipe scroll of a recipe not in the book", it: scroll1, setup: func(s *srig) { s.w.Recipes.Dwarven = []int32{helmRcp} }},
		{name: "a recipe scroll of a recipe in the book", it: scroll1, want: true},
		{name: "a recipe scroll the server refused", it: scroll1, setup: func(s *srig) { s.w.Recipes.Dwarven = []int32{helmRcp}; s.refused = map[int32]bool{scrollT: true} }, want: true},
		{name: "no workshop", it: sword1, setup: func(s *srig) { s.cfg.Persona.Features &^= 1 << botclient.FeatureWorkshop }},
		{name: "no recipes on the travel map", it: sword1, edit: func(dp *datapack.Datapack) { dp.Recipes = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newProductsRig(t, func(dp *datapack.Datapack) {
				dp.Prices[scrollT] = 100
				if tt.edit != nil {
					tt.edit(dp)
				}
			})
			s.w.Recipes.Dwarven = []int32{swordRcp, helmRcp}
			if tt.setup != nil {
				tt.setup(s)
			}
			if got := s.ss.productItem(tt.it); got != tt.want {
				t.Errorf("productItem = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestProductPrice: the markup percent of the reference price, under the base price of a spawned
// merchant that sells it, none when the price comes to nothing.
func TestProductPrice(t *testing.T) {
	s := newProductsRig(t, merchant(helmT, 2500))
	for _, c := range []struct {
		name   string
		t      int32
		markup int
		want   int32
	}{
		{"at the reference price", swordT, 100, 50000},
		{"over it", swordT, 120, 60000},
		{"under a merchant's base price", helmT, 100, 2499},
		{"a merchant's base price is no cap while under it", helmT, 80, 2400},
		{"no reference price", stoneT, 100, 0},
		{"a price that rounds to nothing", oreT, 0, 0},
	} {
		if got := s.ss.productPrice(c.t, c.markup); got != c.want {
			t.Errorf("%s: productPrice(%d, %d) = %d, want %d", c.name, c.t, c.markup, got, c.want)
		}
	}
	s2 := newProductsRig(t, func(dp *datapack.Datapack) { dp.Prices[swordT] = 2000000000 })
	if got := s2.ss.productPrice(swordT, 200); got != 2147483647 {
		t.Errorf("productPrice over int32 = %d, want the largest int32", got)
	}
}

// TestProductWork: a product the workshop budget left covers a unit of at ProductMarkupMax; a sold
// crystal only past what the chains and the planned exchange take.
func TestProductWork(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		setup func(s *srig)
		want  bool
	}{
		{name: "a product", items: []botclient.Item{sword1}, want: true},
		{name: "nothing carried", items: []botclient.Item{adena(1000)}},
		{name: "no products markup", items: []botclient.Item{sword1}, setup: func(s *srig) { s.cfg.Persona.Workshop.ProductMarkupMax = 0 }},
		{name: "the budget left covers no unit", items: []botclient.Item{sword1}, setup: func(s *srig) { s.rig.s.productsSold = 5000000 - 49999 }},
		{name: "the budget left covers a unit", items: []botclient.Item{sword1}, setup: func(s *srig) { s.rig.s.productsSold = 5000000 - 50000 }, want: true},
		{name: "a crystal the chains do not take", items: []botclient.Item{crysD}, want: true},
		{name: "a crystal the chains take all of", items: []botclient.Item{crysD}, setup: func(s *srig) { s.keep.Crystals[crystalD] = 10 }},
		{name: "a crystal the planned exchange takes all of", items: []botclient.Item{crysD}, setup: func(s *srig) { s.planned, s.hasPlan = [2]int64{10, 0}, true }},
		{name: "no workshop", items: []botclient.Item{sword1}, setup: func(s *srig) { s.cfg.Persona.Features &^= 1 << botclient.FeatureWorkshop }},
		{name: "the markup floor prices a crystal over the budget", items: []botclient.Item{crysC}, setup: func(s *srig) { s.cfg.Persona.Workshop.Budget = 2999 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newProductsRig(t, nil, tt.items...)
			if tt.setup != nil {
				tt.setup(s)
			}
			if got := s.ss.ProductWork(); got != tt.want {
				t.Errorf("ProductWork = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestFreeCrystals: the carried crystals past what the learned chains take, less what the private
// warehouse holds; every carried unit for a bot that plays no workshop; the planned exchange's
// units are the products store's to leave.
func TestFreeCrystals(t *testing.T) {
	tests := []struct {
		name  string
		setup func(s *srig)
		spare int64
		free  int64
	}{
		{name: "no chain takes any", free: 10, spare: 10},
		{name: "a chain takes 4", setup: func(s *srig) { s.keep.Crystals[crystalD] = 4 }, free: 6, spare: 6},
		{name: "the warehouse covers 3 of the 4", setup: func(s *srig) {
			s.keep.Crystals[crystalD] = 4
			s.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{TemplateID: crystalD, Count: 3}, {TemplateID: crystalC, Count: 9}}}
		}, free: 9, spare: 9},
		{name: "the warehouse covers more than the chains take", setup: func(s *srig) {
			s.keep.Crystals[crystalD] = 4
			s.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{TemplateID: crystalD, Count: 6}}}
		}, free: 10, spare: 10},
		{name: "more taken than carried", setup: func(s *srig) { s.keep.Crystals[crystalD] = 40 }},
		{name: "the planned exchange takes 7", setup: func(s *srig) { s.planned, s.hasPlan = [2]int64{7, 1}, true }, free: 10, spare: 3},
		{name: "a plan that is none", setup: func(s *srig) { s.planned = [2]int64{7, 1} }, free: 10, spare: 10},
		{name: "more planned than free", setup: func(s *srig) { s.planned, s.hasPlan = [2]int64{70, 0}, true }, free: 10},
		{name: "no workshop frees every unit", setup: func(s *srig) {
			s.cfg.Persona.Features &^= 1 << botclient.FeatureWorkshop
			s.keep.Crystals[crystalD] = 4
		}, free: 10, spare: 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newProductsRig(t, nil, crysD, crysC)
			if tt.setup != nil {
				tt.setup(s)
			}
			if got := s.ss.FreeCrystals(crystalD); got != tt.free {
				t.Errorf("FreeCrystals = %d, want %d", got, tt.free)
			}
			if got := s.ss.spareCrystals(crystalD); got != tt.spare {
				t.Errorf("spareCrystals = %d, want %d", got, tt.spare)
			}
		})
	}
	var off *Sessions
	if off.FreeCrystals(crystalD) != 0 {
		t.Error("a nil Sessions frees crystals")
	}
}

// TestSellRowLimit: the server's limit once named, else the shipped one of the bot's race.
func TestSellRowLimit(t *testing.T) {
	s := newProductsRig(t, nil)
	if got := s.ss.sellRowLimit(); got != 4 {
		t.Errorf("limit %d, want the other races' 4", got)
	}
	s.w.Self.Race = botclient.RaceDwarf
	if got := s.ss.sellRowLimit(); got != 5 {
		t.Errorf("limit %d, want the dwarf's 5", got)
	}
	s.w.Self.StorageLimits.SellStore = 9
	if got := s.ss.sellRowLimit(); got != 9 {
		t.Errorf("limit %d, want the server's 9", got)
	}
}

// TestProductRows: the candidates that are products, the most valuable first, at the markup, cut to
// the budget, the adena room, the sold crystals' spare units and the row limit; a shot the board
// asks for goes first.
func TestProductRows(t *testing.T) {
	two := func(it botclient.Item, n int32) botclient.Item { it.Count = n; return it }
	tests := []struct {
		name  string
		items []botclient.Item
		edit  func(dp *datapack.Datapack)
		setup func(s *srig)
		want  []Row
	}{
		{name: "the dearest first at the reference price", items: []botclient.Item{adena(10), helm1, sword1}, want: []Row{{Object: 9701, Count: 1, Price: 50000}, {Object: 9702, Count: 1, Price: 3000}}},
		{name: "a stack the budget covers in part", items: []botclient.Item{two(sword1, 5)}, setup: func(s *srig) { s.rig.s.productsSold = 5000000 - 120000 }, want: []Row{{Object: 9701, Count: 2, Price: 50000}}},
		{name: "no budget left", items: []botclient.Item{sword1}, setup: func(s *srig) { s.rig.s.productsSold = 5000000 }},
		{name: "the adena room under the largest int32 cuts the units", items: []botclient.Item{adena(2147483647 - 90000), two(sword1, 5)}, want: []Row{{Object: 9701, Count: 1, Price: 50000}}},
		{name: "crystals cut to what the chains leave", items: []botclient.Item{crysD, crysC}, setup: func(s *srig) { s.keep.Crystals[crystalD] = 4 }, want: []Row{{Object: 9704, Count: 4, Price: 3000}, {Object: 9703, Count: 6, Price: 1000}}},
		{name: "a crystal the chains take all of is no row", items: []botclient.Item{crysD}, setup: func(s *srig) { s.keep.Crystals[crystalD] = 10 }},
		{name: "the row limit", items: []botclient.Item{sword1, helm1, crysD, crysC, scroll1, {ObjectID: 9708, TemplateID: swordT, Count: 1}}, setup: func(s *srig) { s.w.Self.StorageLimits.SellStore = 2 }, want: []Row{{Object: 9701, Count: 1, Price: 50000}, {Object: 9708, Count: 1, Price: 50000}}},
		{name: "the markup", items: []botclient.Item{sword1}, setup: func(s *srig) {
			s.cfg.Persona.Workshop.ProductMarkupMin, s.cfg.Persona.Workshop.ProductMarkupMax = 120, 120
		}, want: []Row{{Object: 9701, Count: 1, Price: 60000}}},
		{name: "a price that comes to nothing at the lowest markup", items: []botclient.Item{helm1}, edit: func(dp *datapack.Datapack) { dp.Prices[helmT] = 50 }, setup: func(s *srig) { s.cfg.Persona.Workshop.ProductMarkupMin, s.cfg.Persona.Workshop.ProductMarkupMax = 0, 0 }},
		{name: "an item not carried is never listed", items: []botclient.Item{sword1}, setup: func(s *srig) { s.rig.s.candidates = []botclient.StoreItem{{ObjectID: 1, TemplateID: swordT, Count: 1}} }},
		{name: "a candidate of no units is never listed", items: []botclient.Item{sword1}, setup: func(s *srig) { s.rig.s.candidates[0].Count = 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newProductsRig(t, tt.edit, tt.items...)
			if tt.setup != nil {
				tt.setup(s)
			}
			got := s.ss.productRows()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rows %+v, want %+v", got, tt.want)
			}
			if len(s.rig.s.listed) != len(got) {
				t.Errorf("the store keeps %d listed rows for the board, want %d", len(s.rig.s.listed), len(got))
			}
		})
	}
}

// TestProductRowsAskedShot: a shot customers ask for on the board takes the first row ahead of the
// price ranking; one nobody asks for, or that is no workshop shot, does not.
func TestProductRowsAskedShot(t *testing.T) {
	const shot = int32(1463) // Soulshot D: a workshop shot no merchant sells
	shotCarried := botclient.Item{ObjectID: 9709, TemplateID: shot, Count: 100}
	edit := func(dp *datapack.Datapack) { dp.Prices[shot] = 10 }
	s := newProductsRig(t, edit, sword1, shotCarried)
	s.keep.Products[shot] = true
	if got := s.ss.productRows(); len(got) != 2 || got[0].Object != 9701 {
		t.Fatalf("rows %+v with no demand, want the sword first", got)
	}
	s.demand(shot, 0)
	s.ss.board = s.board
	if got := s.ss.productRows(); len(got) != 2 || got[0].Object != 9709 || got[1].Object != 9701 {
		t.Errorf("rows %+v with a customer asking for the shot, want it first", got)
	}
	if !s.ss.askedShot(shot) || s.ss.askedShot(swordT) {
		t.Error("askedShot is not true for the shot alone")
	}
	s2 := newProductsRig(t, merchant(shot, 20), sword1, shotCarried)
	s2.keep.Products[shot] = true
	s2.demand(shot, 0)
	s2.ss.board = s2.board
	if s2.ss.askedShot(shot) {
		t.Error("a shot a merchant sells is asked for")
	}
}

// TestProductMarkupDrawnOnce: the session's markup is drawn at its first list between
// ProductMarkupMin and ProductMarkupMax and kept; the end of the session draws a new one; no random
// source takes the lowest.
func TestProductMarkupDrawnOnce(t *testing.T) {
	s := newProductsRig(t, nil, sword1)
	s.cfg.Persona.Workshop.ProductMarkupMin, s.cfg.Persona.Workshop.ProductMarkupMax = 90, 200
	s.ss.productRows()
	first := s.ss.productMarkup
	if first < 90 || first > 200 {
		t.Fatalf("markup %d, want 90-200", first)
	}
	for range 20 {
		s.ss.productRows()
		if s.ss.productMarkup != first {
			t.Fatalf("markup moved from %d to %d inside the session", first, s.ss.productMarkup)
		}
	}
	drawn := map[int]bool{}
	for range 40 {
		s.ss.Ended()
		s.ss.productRows()
		drawn[s.ss.productMarkup] = true
	}
	if len(drawn) < 3 {
		t.Errorf("markups drawn over sessions %v, want a draw each", drawn)
	}
	s.rig.s.d.Rand = nil
	s.ss.Ended()
	s.ss.productRows()
	if s.ss.productMarkup != 90 {
		t.Errorf("markup %d with no random source, want the lowest", s.ss.productMarkup)
	}
}

// TestProductsSession walks the sell store of the products: the town spell's pick stamps the carried
// products, opens it with the sell store's manage request, titles it with the workshop's title and
// lists the products; what it sells counts in the workshop's sales.
func TestProductsSession(t *testing.T) {
	s := newProductsRig(t, nil, adena(1000), sword1)
	s.stoodAt = at(-time.Hour)
	s.rig.s.SetProducts(false)
	s.pick(Sell)
	if !s.rig.s.Products() {
		t.Fatal("the pick of the sell kind is not the products store")
	}
	a, ok := s.decide(at(2 * time.Second))
	if !ok || a.Kind() != botclient.ActStoreManage || string(a.Payload()) != string(botwire.EncodeRequestPrivateStoreManageSell()) {
		t.Fatalf("the opening wrote %v %v %x, want the sell store's manage request", a.Kind(), ok, a.Payload())
	}
	if len(s.stamped) != 1 || !s.stamped[0].Equal(at(2*time.Second)) || s.board == nil || s.ss.board != s.board {
		t.Errorf("stamped %v board %v, want the products stamped and the board taken at the start", s.stamped, s.ss.board != nil)
	}
	s.manage(cand(sword1))
	for i, want := range [][]byte{botwire.EncodeSetPrivateStoreMsgSell("Workshop"), botwire.EncodeSetPrivateStoreListSell(false, []Row{{Object: 9701, Count: 1, Price: 50000}})} {
		a, ok := s.decide(at(time.Duration(3+i) * time.Second))
		if !ok || string(a.Payload()) != string(want) {
			t.Fatalf("frame %d: %v %v %x, want %x", i, a.Kind(), ok, a.Payload(), want)
		}
	}
	s.w.Self.StoreType = storeShown
	s.decide(at(6 * time.Second))
	if s.rig.s.step != open {
		t.Fatalf("step %d, want the products store open", s.rig.s.step)
	}
	// The sword sells: the adena it brought counts in the products' sales, not the merchant's.
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(51000)}}, t0)
	s.w.Self.StoreType = 0
	s.decide(at(time.Minute))
	if s.rig.s.ProductsSold() != 50000 || s.rig.s.Sold() != 0 || s.rig.s.Products() || s.ss.productMarkup != 0 {
		t.Errorf("products sold %d sold %d products %v markup %d, want 50000 sold by the products store, the session cleared", s.rig.s.ProductsSold(), s.rig.s.Sold(), s.rig.s.Products(), s.ss.productMarkup)
	}
}
