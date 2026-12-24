package store

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The sell store of the products' branches the walk tests leave to a narrower table.

// unspawned makes a merchant with no spawn sell template t at price.
func unspawned(t, price int32) func(dp *datapack.Datapack) {
	return func(dp *datapack.Datapack) {
		dp.NPCs = map[int32]datapack.NPC{30002: {Type: "Merchant"}}
		dp.BuyLists = append(dp.BuyLists, datapack.BuyList{ID: 2, NPCID: 30002, Products: []datapack.Product{{ItemID: t, Price: price}}})
	}
}

func TestProductItemBranches(t *testing.T) {
	stone := botclient.Item{ObjectID: 9706, TemplateID: stoneT, Count: 1}
	tests := []struct {
		name  string
		it    botclient.Item
		setup func(s *srig)
		want  bool
	}{
		{name: "a product with no reference price", it: stone, setup: func(s *srig) { s.keep.Products[stoneT] = true }},
		{name: "a worn-next test that says no", it: sword1, setup: func(s *srig) { s.rig.s.d.WearsNext = func(botclient.Item) bool { return false } }, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newProductsRig(t, nil)
			if tt.setup != nil {
				tt.setup(s)
			}
			if got := s.ss.productItem(tt.it); got != tt.want {
				t.Errorf("productItem = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestProductPriceBranches(t *testing.T) {
	tests := []struct {
		name string
		edit func(dp *datapack.Datapack)
		want int32
	}{
		{"a merchant with no spawn caps nothing", unspawned(helmT, 2500), 3000},
		{"a merchant selling at the very price: one under it", merchant(helmT, 3000), 2999},
		{"a merchant selling for nothing: no price", merchant(helmT, 0), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newProductsRig(t, tt.edit)
			if got := s.ss.productPrice(helmT, 100); got != tt.want {
				t.Errorf("productPrice = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestProductWorkBranches(t *testing.T) {
	shield1 := botclient.Item{ObjectID: 9707, TemplateID: shieldT, Count: 1}
	tests := []struct {
		name  string
		items []botclient.Item
		edit  func(dp *datapack.Datapack)
		setup func(s *srig)
		want  bool
	}{
		{name: "a carried item that is no product", items: []botclient.Item{shield1}},
		{name: "a crystal with one unit spare", items: []botclient.Item{crysD}, setup: func(s *srig) { s.keep.Crystals[crystalD] = 9 }, want: true},
		{
			name: "the budget covers the price at ProductMarkupMax, not at the lowest draw", items: []botclient.Item{sword1},
			setup: func(s *srig) {
				s.cfg.Persona.Workshop.ProductMarkupMin, s.cfg.Persona.Workshop.ProductMarkupMax = 50, 100
				s.rig.s.productsSold = 5000000 - 30000
			},
		},
		{
			name: "a price that comes to nothing is no work", items: []botclient.Item{helm1},
			edit:  func(dp *datapack.Datapack) { dp.Prices[helmT] = 50 },
			setup: func(s *srig) { s.cfg.Persona.Workshop.ProductMarkupMin, s.cfg.Persona.Workshop.ProductMarkupMax = 1, 1 },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newProductsRig(t, tt.edit, tt.items...)
			if tt.setup != nil {
				tt.setup(s)
			}
			if got := s.ss.ProductWork(); got != tt.want {
				t.Errorf("ProductWork = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFreeCrystalsBranches(t *testing.T) {
	s := newProductsRig(t, func(dp *datapack.Datapack) { dp.Recipes = nil }, crysD, crysC)
	s.keep.Crystals[crystalD] = 4
	if got := s.ss.FreeCrystals(crystalD); got != 10 {
		t.Errorf("FreeCrystals with no recipes on the travel map = %d, want every unit", got)
	}
	s = newProductsRig(t, nil, crysD, crysC)
	s.planned, s.hasPlan = [2]int64{7, 1}, true
	if got := s.ss.spareCrystals(crystalC); got != 3 {
		t.Errorf("spareCrystals of Crystal C = %d, want 4 less the plan's 1", got)
	}
	if got := s.ss.spareCrystals(crystalD); got != 3 {
		t.Errorf("spareCrystals of Crystal D = %d, want 10 less the plan's 7", got)
	}
}

func TestProductRowsBranches(t *testing.T) {
	two := func(it botclient.Item, n int32) botclient.Item { it.Count = n; return it }
	shield := botclient.Item{ObjectID: 9707, TemplateID: shieldT, Count: 1}
	crysD2 := botclient.Item{ObjectID: 9710, TemplateID: crystalD, Count: 10}
	tests := []struct {
		name  string
		items []botclient.Item
		edit  func(dp *datapack.Datapack)
		setup func(s *srig)
		want  []Row
	}{
		{
			name: "the same price: the lower template first", items: []botclient.Item{shield, helm1},
			edit:  func(dp *datapack.Datapack) { dp.Prices[shieldT] = 3000 },
			setup: func(s *srig) { s.keep.Products[shieldT] = true },
			want:  []Row{{Object: 9702, Count: 1, Price: 3000}, {Object: 9707, Count: 1, Price: 3000}},
		},
		{
			name: "a carried item that is no product is never listed", items: []botclient.Item{sword1, shield},
			want: []Row{{Object: 9701, Count: 1, Price: 50000}},
		},
		{
			name: "Crystal C is cut to its own spare units", items: []botclient.Item{crysD, crysC},
			setup: func(s *srig) { s.keep.Crystals[crystalC] = 3 },
			want:  []Row{{Object: 9704, Count: 1, Price: 3000}, {Object: 9703, Count: 10, Price: 1000}},
		},
		{
			name: "the budget a row took is off the next", items: []botclient.Item{two(sword1, 5), two(helm1, 10)},
			setup: func(s *srig) { s.rig.s.productsSold = 5000000 - 120000 },
			want:  []Row{{Object: 9701, Count: 2, Price: 50000}, {Object: 9702, Count: 6, Price: 3000}},
		},
		{
			name: "the adena room a row took is off the next", items: []botclient.Item{adena(2147483647 - 125000), two(sword1, 5), two(helm1, 10)},
			want: []Row{{Object: 9701, Count: 2, Price: 50000}, {Object: 9702, Count: 8, Price: 3000}},
		},
		{
			name: "the spare units a stack took are off the next stack of the template", items: []botclient.Item{crysD, crysD2},
			setup: func(s *srig) { s.keep.Crystals[crystalD] = 5 },
			want:  []Row{{Object: 9703, Count: 10, Price: 1000}, {Object: 9710, Count: 5, Price: 1000}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newProductsRig(t, tt.edit, tt.items...)
			if tt.setup != nil {
				tt.setup(s)
			}
			if got := s.ss.productRows(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rows %+v, want %+v", got, tt.want)
			}
		})
	}
	t.Run("a persona with no markup draws one percent at least", func(t *testing.T) {
		s := newProductsRig(t, nil, sword1)
		s.cfg.Persona.Workshop.ProductMarkupMin, s.cfg.Persona.Workshop.ProductMarkupMax = 0, 0
		s.rig.s.d.Rand = nil
		s.ss.productRows()
		if s.ss.productMarkup != 1 {
			t.Errorf("markup %d, want 1", s.ss.productMarkup)
		}
	})
}

// TestProductRowsOtherDemand: a board that asks for another item leaves the price ranking alone, and
// no item but a workshop shot is asked for as one.
func TestProductRowsOtherDemand(t *testing.T) {
	const shot = int32(soulshotD)
	shotCarried := botclient.Item{ObjectID: 9709, TemplateID: shot, Count: 100}
	s := newProductsRig(t, func(dp *datapack.Datapack) { dp.Prices[shot] = 10 }, sword1, shotCarried)
	s.keep.Products[shot] = true
	s.demand(swordT, 0)
	s.ss.board = s.board
	if got := s.ss.productRows(); len(got) != 2 || got[0].Object != 9701 {
		t.Errorf("rows %+v with the sword asked for, want the sword first by price", got)
	}
	if s.ss.askedShot(swordT) || s.ss.askedShot(shot) {
		t.Error("askedShot is true with no customer asking for the shot, or for a sword")
	}
}

func TestProductPacketsNoRows(t *testing.T) {
	s := newProductsRig(t, nil, adena(1000))
	if got := s.ss.Packets(Sell, true).List(); got != nil {
		t.Errorf("list %x with no product, want none", got)
	}
	s = newProductsRig(t, nil, sword1)
	if got := s.ss.Packets(Sell, true).List(); got == nil {
		t.Error("no list with a product")
	}
}
