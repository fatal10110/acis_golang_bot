package botclient_test

// The workshop's Crystal C supply (docs/crafter-market.md section 4, "Crystal C
// supply"): a Warsmith's workshop short of Crystal C trades two D-grade swords
// and Crystal D for a C-grade dual at a blacksmith's list 1001 and crystallizes
// the dual at its next craft step, seen from outside.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The supply specs' cast: the swords the workshop carries, Crystal D for the
// row, the dual it gets and the merchant who sells the swords.
const (
	supplySwordA   int32 = 962
	supplySwordB   int32 = 963
	supplyDual     int32 = 960
	supplyMerchant int32 = 0x20000071
	supplyAdena    int32 = 5000000
	// supplyRowCrystalD is the Crystal D list 1001's cheapest dual takes.
	supplyRowCrystalD = botclient.CraftCDualCrystalD + 2
)

// supplySword is a Crimson Sword carried, not worn.
func supplySword(obj int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: botclient.CraftCSword, Count: 1, BodySlot: 0x0080}
}

// supplyWorkshop is a Warsmith's workshop at Crystallize level carrying items,
// in a town with the merchant and the blacksmith spawned out of sight, with its
// target recipe in its book. It trains and changes class no more.
func supplyWorkshop(t *testing.T, level, adena int32, items ...botclient.Item) *spec {
	t.Helper()
	return supplyWorkshopOf(t, botclient.CraftCrystalCTravel(), []int32{botclient.CraftCRecipe}, 1, level, adena, items...)
}

// supplyWorkshopOf is supplyWorkshop on the game data travel, its book the
// recipes given and its Create Item at createItem.
func supplyWorkshopOf(t *testing.T, travel *botclient.TravelMap, book []int32, createItem, level, adena int32, items ...botclient.Item) *spec {
	t.Helper()
	cfg := workshopConfig(nil)
	cfg.Travel, cfg.Nav = travel, botclient.FixtureNav(t)
	cfg.Persona.TrainerReach, cfg.Persona.LearnSkills = 0, nil
	cfg.Persona.ClassChange.Builds = map[int32]int32{}
	s := newSpec(t, cfg)
	s.enter(me(botclient.CrafterLine()[2], 40, 0), botclient.SkillList{Skills: []botclient.KnownSkill{
		{ID: botclient.CreateItemSkill, Level: createItem},
		{ID: botclient.CraftCrystallizeSkill, Level: level},
		{ID: botclient.MultisellExpertise, Level: 1, Passive: true},
	}}, botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: book}, botclient.RecipeBookItemList{MaxMP: 100},
		botclient.ItemList{Items: append([]botclient.Item{stack(100, adenaItem, adena)}, items...)})
	return s
}

// supplyCrystalD is the Crystal D of the row, and two more.
var supplyCrystalD = botclient.Item{ObjectID: 964, TemplateID: botclient.CraftCrystals, Count: supplyRowCrystalD}

// supplyBuyWindow plays the shop errand's walk to the merchant spawned out of
// sight, its two clicks, the page and the buy link, and hands it the window of
// the merchant's list with money adena and products.
func (s *spec) supplyBuyWindow(money int64, products ...datapack.Product) {
	s.t.Helper()
	s.walks(10 * time.Second)
	near := botclient.Point{X: 4800}
	s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: near, Dest: near},
		botclient.NPCInfo{ObjectID: supplyMerchant, NPCID: botclient.CraftCMerchant, Pos: botclient.Point{X: 5000}})
	click := botwire.ClientAction{ObjectID: supplyMerchant, Origin: botwire.Point(near)}
	s.wantShop(10*time.Second, click)
	s.feed(botclient.MyTargetSelected{ObjectID: supplyMerchant})
	s.wantShop(10*time.Second, click)
	s.feed(merchantPage(supplyMerchant, botclient.CraftCShopList))
	s.wantShop(10*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(supplyMerchant, botclient.CraftCShopList)})
	s.feed(buyWindow(money, botclient.CraftCShopList, products...))
}

// Features: crafting, multisell, workshop.
//
// A Warsmith's workshop short of Crystal C (a target of its book takes one)
// that carries two D-grade swords a spawned merchant sells and the Crystal D
// of list 1001's cheapest dual per crystal walks to the blacksmith, takes the
// duals link and the list, and chooses that row (never the dearer one); the
// swords are never worn meanwhile, and the dual it gets is crystallized by the
// workshop's next craft step (RequestCrystallizeItem, whole), for the Crystal C.
func TestSpecCrafterCrystalCExchange(t *testing.T) {
	s := supplyWorkshop(t, 2, supplyAdena, supplySword(supplySwordA), supplySword(supplySwordB), supplyCrystalD)
	obj := botclient.DualSmithObj
	var walked bool
	for _, f := range s.played(8 * time.Second) {
		if f.Rule == "gear" {
			t.Fatalf("the gear rule wrote %x: the batch's swords are never worn", f.Frame)
		}
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil {
			_, mv := p.(botwire.ClientMoveBackwardToLocation)
			walked = walked || mv && f.Rule == "exchange"
		}
	}
	if !walked {
		t.Fatal("no walk of the exchange rule toward the blacksmith")
	}
	near := botclient.Point{X: 2800}
	s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: near, Dest: near},
		botclient.NPCInfo{ObjectID: obj, NPCID: botclient.DualSmithNPC, Pos: botclient.Point{X: 3000}})
	click := botwire.ClientAction{ObjectID: obj, Origin: botwire.Point(near)}
	s.msWant("exchange", time.Minute, click)
	s.feed(botclient.MyTargetSelected{ObjectID: obj})
	s.msWant("exchange", time.Minute, click)
	s.feed(botclient.DualPage)
	s.msWant("exchange", 10*time.Second, msBypass(obj, "Link common/duals_01.htm"))
	s.feed(botclient.DualLinkPage)
	s.msWant("exchange", 10*time.Second, msBypass(obj, "multisell 1001"))
	s.feed(botclient.CraftCShown())
	s.msWant("exchange", 10*time.Second, botwire.ClientMultiSellChoose{ListID: botwire.MultiSellListID("1001"), EntryID: 1, Amount: 1})
	dual := botclient.Item{ObjectID: supplyDual, TemplateID: botclient.CraftCDual, Count: 1, BodySlot: 0x4000}
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: supplySword(supplySwordA)},
		{State: botclient.ItemRemoved, Item: supplySword(supplySwordB)},
		{State: botclient.ItemAdded, Item: dual},
	}}, botclient.SystemMessage{ID: msTraded})
	s.craftRaw(workshopRule, time.Minute, botwire.EncodeRequestCrystallizeItem(supplyDual, 1))
}

// Features: crafting, shop, workshop.
//
// The same workshop with no swords and the Crystal D of the row goes shopping
// for them: the shop errand walks to the spawned merchant and, from its list,
// buys the two swords the exchange takes, one row of one each (a sword is
// not stackable).
func TestSpecCrafterCrystalCBuysSwords(t *testing.T) {
	s := supplyWorkshop(t, 2, supplyAdena, supplyCrystalD)
	s.supplyBuyWindow(int64(supplyAdena), datapack.Product{ItemID: botclient.CraftCSword, Price: botclient.CraftCSwordPrice})
	sword := botwire.BuyRow{Item: botclient.CraftCSword, Count: 1}
	s.wantShop(10*time.Second, buy(botclient.CraftCShopList, sword, sword))
}

// Features: crafting, shop, workshop.
//
// No batch is planned, so no sword is bought and no blacksmith visited, when
// Crystal C is carried, when the Crystallize skill is too low for a C dual
// (an Artisan's level 1), or when the adena past the workshop's floor does not
// pay the two swords.
func TestSpecCrafterCrystalCNone(t *testing.T) {
	for _, tt := range []struct {
		name  string
		level int32
		adena int32
		items []botclient.Item
	}{
		{"Crystal C carried", 2, supplyAdena, []botclient.Item{{ObjectID: 961, TemplateID: botclient.CraftCCrystals, Count: 1}}},
		{"Crystallize 1", 1, supplyAdena, nil},
		{"adena short of the swords", 2, botclient.CraftCSwordPrice, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := supplyWorkshop(t, tt.level, tt.adena, append([]botclient.Item{supplyCrystalD}, tt.items...)...)
			for _, f := range s.played(10 * time.Minute) {
				if f.Rule == "shop" || f.Rule == "exchange" {
					t.Fatalf("rule %q wrote %x, want no purchase of swords and no exchange", f.Rule, f.Frame)
				}
			}
		})
	}
}

// Features: crafting, shop, workshop.
//
// A workshop whose target (Soulshot D) takes a Crystal D a craft and that holds
// none, with Crystallize 1, buys the D-grade boots a spawned merchant sells,
// as many as the lack takes (one piece gives 38 crystals), and crystallizes
// them with its next craft step, the boots it got and nothing it carried.
func TestSpecCrafterCrystalDBoots(t *testing.T) {
	s := supplyWorkshopOf(t, botclient.CraftDGearTravel(), []int32{botclient.CraftDRecipe}, 2, 1, supplyAdena)
	s.supplyBuyWindow(int64(supplyAdena), datapack.Product{ItemID: botclient.CraftDBoots, Price: botclient.CraftDBootsPrice})
	s.wantShop(10*time.Second, buy(botclient.CraftCShopList, botwire.BuyRow{Item: botclient.CraftDBoots, Count: 1}))
	boots := botclient.Item{ObjectID: 970, TemplateID: botclient.CraftDBoots, Count: 1}
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: boots}}})
	s.craftRaw(workshopRule, 5*time.Minute, botwire.EncodeRequestCrystallizeItem(boots.ObjectID, 1))
}
