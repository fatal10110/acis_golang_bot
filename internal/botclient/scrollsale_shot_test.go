package botclient

import (
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The shot scroll sale tests (#1003): Soulshot D's scroll (recipe 20 of
// shotRecipes), a low gear scroll of a D-grade product and a scroll of a
// no-grade product, each at the sale price.
const (
	soulshotDScroll int32 = 1804
	lowGearRecipe   int32 = 930
	lowGearScroll   int32 = 1000
	noGradeRecipe   int32 = 931
	noGradeScroll   int32 = 7931
	noGradeProduct  int32 = 7981
	shotScrollObj   int32 = 0x10000d04
)

// shotSaleRecipes are projRecipes with the shot recipes, the low gear
// scroll's and the no-grade product's.
func shotSaleRecipes() map[int32]datapack.Recipe {
	out := maps.Clone(projRecipes)
	maps.Copy(out, shotRecipes)
	out[lowGearRecipe] = datapack.Recipe{ID: lowGearRecipe, ScrollID: lowGearScroll, Level: 2, SuccessRate: 100, Dwarven: true, Product: datapack.Ingredient{ItemID: falchion, Count: 1}}
	out[noGradeRecipe] = datapack.Recipe{ID: noGradeRecipe, ScrollID: noGradeScroll, Level: 1, SuccessRate: 100, Dwarven: true, Product: datapack.Ingredient{ItemID: noGradeProduct, Count: 1}}
	return out
}

// shotSaleItems are the datapack templates the tests grade: the Falchion
// a D-grade weapon, Soulshot D and Spiritshot D D-grade etc items, the
// no-grade product a no-grade etc item.
var (
	shotSaleItems = map[int32]datapack.Item{
		falchion:      {ID: falchion, Type: "Weapon", Grade: 1, CrystalCount: 18},
		artisansSword: {ID: artisansSword, Type: "Weapon", Grade: 2, CrystalCount: 100},
	}
	shotSaleEtc = map[int32]datapack.EtcItem{
		soulshotD:      {ID: soulshotD, Kind: datapack.EtcSoulshot, Grade: 1, Sellable: true},
		spiritshotD:    {ID: spiritshotD, Kind: datapack.EtcSpiritshot, Grade: 1, Sellable: true},
		noGradeProduct: {ID: noGradeProduct, Kind: datapack.EtcMaterial},
	}
)

// withShotSale gives b the sale fixture (withSale) with shotSaleRecipes,
// the grades of shotSaleItems and shotSaleEtc, and every scroll priced at
// salePrice.
func withShotSale(b *Brain) *Brain {
	withSale(b)
	m := b.cfg.Travel
	m.recipes = shotSaleRecipes()
	m.grades = indexGrades(shotSaleItems, shotSaleEtc)
	for _, s := range []int32{soulshotDScroll, 3032, lowGearScroll, noGradeScroll} {
		m.prices[s] = salePrice
	}
	b.member.scrolls = nil
	return b
}

// TestIndexGrades checks the product grades: every item and etc item with
// a crystal_type, shots included though none crystallizes, and no
// no-grade one; the crystallize yields stay gear only.
func TestIndexGrades(t *testing.T) {
	got := indexGrades(shotSaleItems, shotSaleEtc)
	want := map[int32]int{falchion: 1, artisansSword: 2, soulshotD: 1, spiritshotD: 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("indexGrades = %v, want %v", got, want)
	}
	if _, ok := indexCrystals(shotSaleItems)[falchion]; !ok {
		t.Error("indexCrystals lost the Falchion's yield")
	}
}

// TestShotScrollKept checks the default sale scrolls (#1003): a D-grade
// gear product's scroll and Soulshot D's are kept from merchants, a
// no-grade product's is junk; and the carried ones go shot recipe first.
func TestShotScrollKept(t *testing.T) {
	tests := []struct {
		name   string
		scroll int32
		want   bool
	}{
		{name: "D-grade gear product", scroll: falchScroll, want: true},
		{name: "Soulshot D", scroll: soulshotDScroll, want: true},
		{name: "Spiritshot D", scroll: 3032, want: true},
		{name: "no-grade product", scroll: noGradeScroll},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := withShotSale(newPrivateBrain(t, adenaStack(1000), lootStack(saleScrollObj, tt.scroll, 1)))
			b.persona.Shop.SellAt = 1
			if b.persona.Project.SellGrade != 1 {
				t.Fatalf("default SellGrade %d, want 1 (D)", b.persona.Project.SellGrade)
			}
			if got := b.saleScroll(tt.scroll); got != tt.want {
				t.Fatalf("saleScroll %v, want %v", got, tt.want)
			}
			if _, junk := b.junk()[saleScrollObj]; junk == tt.want && !b.projectKeeps(tt.scroll) {
				t.Fatalf("junk %v with the scroll kept %v", junk, tt.want)
			}
		})
	}
	b := withShotSale(newPrivateBrain(t, adenaStack(1000),
		lootStack(saleScrollObj, falchScroll, 1), lootStack(saleScrollObj+1, lowGearScroll, 1), lootStack(shotScrollObj, soulshotDScroll, 1)))
	if got, want := b.saleScrolls(), []int32{soulshotDScroll, lowGearScroll, falchScroll}; !reflect.DeepEqual(got, want) {
		t.Fatalf("saleScrolls %v, want %v", got, want)
	}
}

// TestShotScrollClaimFirst checks the workshop's claim order (#1003): of
// two sales at the same price, a gear scroll's posted first and Soulshot
// D's after, a workshop with no shot recipe claims the shot scroll; one
// that knows a shot recipe claims the oldest post.
func TestShotScrollClaimFirst(t *testing.T) {
	tests := []struct {
		name   string
		book   []int32
		recipe int32
	}{
		{name: "no shot recipe", recipe: 20},
		{name: "Spiritshot D known", book: []int32{317}, recipe: lowGearRecipe},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newSalePair(t, 4, saleListing)
			ws := p.ws
			ws.cfg.Travel.recipes = shotSaleRecipes()
			ws.member.scrolls = nil
			ws.world.Recipes.Dwarven = append(ws.world.Recipes.Dwarven, tt.book...)
			now := at(time.Second)
			town, ok := ws.boardTown(now)
			if !ok {
				t.Fatal("workshop in no board town")
			}
			p.r.postHandoverFor(hoCustomer, lowGearRecipe, town, []int32{selfID}, salePrice, handoverPostTTL, now)
			p.r.postHandoverFor(hoStranger, 20, town, []int32{selfID}, salePrice, handoverPostTTL, now)
			if !ws.handoverClaim(at(2*time.Second)) || ws.hand.recipe != tt.recipe {
				t.Fatalf("claim %+v, want recipe %d", ws.hand, tt.recipe)
			}
		})
	}
}

// TestShotScrollRegisters checks a shot scroll's sale end to end on the
// workshop's side (#1003, acceptance): the customer posts Soulshot D's
// scroll, the workshop claims it and registers it, and Crystal D is short
// then, with none carried or stored, where it was not before.
func TestShotScrollRegisters(t *testing.T) {
	p := newSalePair(t, 2, saleListing)
	cust, ws := p.cust, p.ws
	withShotSale(cust)
	delete(cust.world.Inventory.Items, saleScrollObj)
	cust.world.Inventory.Items[shotScrollObj] = lootStack(shotScrollObj, soulshotDScroll, 1)
	ws.cfg.Travel.recipes = shotSaleRecipes()
	ws.member.scrolls = nil
	if ws.crystalDShort() {
		t.Fatal("Crystal D short before a shot recipe is learned")
	}

	now := at(time.Second)
	if _, held := cust.ruleHandover(now); !held || cust.hand.sale != soulshotDScroll {
		t.Fatalf("customer hand-over %+v, want Soulshot D's scroll posted", cust.hand)
	}
	ws.store = storeState{kind: storeSell}
	ws.world.Self.StoreType = 0
	if !ws.handoverHolds(at(2*time.Second)) || ws.hand.scroll != soulshotDScroll || ws.hand.pays != salePrice {
		t.Fatalf("workshop hand %+v, want its claim of Soulshot D's scroll", ws.hand)
	}
	ws.hand.traded = true
	ws.world.Inventory.Items[0x2a01] = lootStack(0x2a01, soulshotDScroll, 1)
	if !ws.handoverHolds(at(2 * time.Second)) {
		t.Fatalf("workshop hand %+v, want held for the registration", ws.hand)
	}
	ws.world.Recipes.Dwarven = append(ws.world.Recipes.Dwarven, 20)
	delete(ws.world.Inventory.Items, 0x2a01)
	if ws.handoverHolds(at(2 * time.Second)) {
		t.Fatalf("workshop hand %+v, want the registration over", ws.hand)
	}
	if !ws.crystalDShort() {
		t.Fatalf("Crystal D not short with recipe 20 learned and none held (keep %v)", ws.workshopKeep().crystals)
	}
}
