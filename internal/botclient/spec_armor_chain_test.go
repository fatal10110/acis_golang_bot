package botclient_test

// The armor chain (#1574): a workshop whose book holds Mithril Boots (recipe 96, Create Item 4:
// eight designs, eight Crafted Leather, a High Grade Suede, forty Crystal D, nine Gemstone D),
// seen from outside. The parts are carried; the one material it lacks is the Gemstone D a spawned
// merchant sells, which the shop errand buys, and the craft follows.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The cast: the parts' objects and the merchant that sells the Gemstone D.
const (
	armorMerchantObj int32 = 0x20000081
	armorAdena       int32 = 500000
)

// armorParts are the parts of one pair of boots but the Gemstone D, carried.
func armorParts() []botclient.Item {
	return []botclient.Item{
		stack(110, botclient.ArmorDesign, 8), stack(111, botclient.ArmorLeather, 8),
		stack(112, botclient.ArmorSuede, 1), stack(113, botclient.ArmorCrystalD, 40),
	}
}

// armorWorkshop is a Warsmith's workshop of Create Item 4 and max MP 400 with Mithril Boots in its
// book, carrying adena and items, on a market board, the keeper of the private warehouse in sight
// and the merchant spawned out of sight. Its look at the warehouse is played, the warehouse empty.
func armorWorkshop(t *testing.T, items ...botclient.Item) *spec {
	t.Helper()
	cfg := workshopConfig(nil)
	cfg.Travel, cfg.Nav = botclient.ArmorChainTravel(), botclient.FixtureNav(t)
	reg := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	cfg.Market, cfg.Stores = reg, reg
	cfg.Persona.TrainerReach, cfg.Persona.LearnSkills = 0, nil
	cfg.Persona.ClassChange.Builds = map[int32]int32{}
	cfg.Persona.Gear.Equip = false
	self := me(botclient.CrafterLine()[2], 40, 0)
	self.MaxMP, self.MP = 400, 400
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	s.enter(self, botclient.SkillList{Skills: []botclient.KnownSkill{
		{ID: botclient.CreateItemSkill, Level: 4},
		{ID: botclient.CraftCrystallizeSkill, Level: 1},
		{ID: botclient.MultisellExpertise, Level: 1, Passive: true},
	}}, botclient.RecipeBookItemList{Dwarven: true, MaxMP: 400, Recipes: []int32{botclient.ArmorRecipe}}, botclient.RecipeBookItemList{MaxMP: 400},
		botclient.ItemList{Items: append([]botclient.Item{adena(armorAdena)}, items...)},
		botclient.NPCInfo{ObjectID: workshopKeeperObj, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: botclient.ArmorKeeperX}})
	s.keeperVisit(time.Minute, "WithdrawP")
	s.feed(botclient.WarehouseWithdrawList{Type: 1})
	return s
}

// armorBuysGemstones plays the shop errand's visit to the merchant spawned out of sight, which
// sells the nine Gemstone D, and the walk home that follows: the bot is back at the origin with
// the gemstones carried.
func (s *spec) armorBuysGemstones() {
	s.t.Helper()
	s.walks(5 * time.Minute)
	near := botclient.Point{X: 4800}
	s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: near, Dest: near},
		botclient.NPCInfo{ObjectID: armorMerchantObj, NPCID: botclient.ArmorMerchant, Pos: botclient.Point{X: 5000}})
	click := botwire.ClientAction{ObjectID: armorMerchantObj, Origin: botwire.Point(near)}
	s.wantShop(10*time.Second, click)
	s.feed(botclient.MyTargetSelected{ObjectID: armorMerchantObj})
	s.wantShop(10*time.Second, click)
	s.feed(merchantPage(armorMerchantObj, botclient.ArmorShopList))
	s.wantShop(10*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(armorMerchantObj, botclient.ArmorShopList)})
	s.feed(buyWindow(int64(armorAdena), botclient.ArmorShopList, datapack.Product{ItemID: botclient.ArmorGemstoneD, Price: botclient.ArmorGemPrice}))
	s.wantShop(10*time.Second, buy(botclient.ArmorShopList, botwire.BuyRow{Item: botclient.ArmorGemstoneD, Count: 9}))
	s.feed(itemGained(120, botclient.ArmorGemstoneD, 9))
	s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: near, Dest: botclient.Point{}})
}

// Features: crafting, market, shop, store, warehouse, workshop.
//
// A workshop of Create Item 4 with Mithril Boots in its book (recipe 96, C-grade, 138 MP) that
// carries every part but the nine Gemstone D (eight designs, eight Crafted Leather, a High Grade
// Suede, forty Crystal D) walks to the merchant that sells the Gemstone D and buys nine. Its craft step runs again in the
// same town spell (#1581) and crafts the boots (RequestRecipeItemMakeSelf 96 by rule "workshop"),
// and the boots made are listed in its sell
// store at their reference price, 126,000. The new brain's: the present brain's plan sends a
// merchant's material of a gear target to the stores only.
func TestSpecArmorChainCrafts(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the merchant-sold lacks of a gear target are the new brain's")
	}
	s := armorWorkshop(t, armorParts()...)
	s.armorBuysGemstones()
	f := s.gearFrame(workshopRule, 2*time.Hour)
	if p, ok := s.craftDecoded(f).(botwire.ClientRequestRecipeItemMakeSelf); !ok || p.RecipeID != botclient.ArmorRecipe {
		t.Fatalf("frame of the workshop = %#v, want the craft of Mithril Boots", s.craftDecoded(f))
	}
	boots := botclient.Item{ObjectID: 130, TemplateID: botclient.ArmorBoots, Count: 1}
	s.feed(botclient.RecipeItemMakeInfo{RecipeID: botclient.ArmorRecipe, Dwarven: true, MP: 262, MaxMP: 400, Status: botclient.RecipeMadeSuccess},
		botclient.ItemList{Items: []botclient.Item{adena(armorAdena - 9*botclient.ArmorGemPrice), boots}})
	ask := botwire.EncodeRequestPrivateStoreManageSell()
	s.storeExpects(2*time.Hour, "sell manage window", ask)
	s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Adena: armorAdena, Candidates: []botclient.StoreItem{
		{ObjectID: boots.ObjectID, TemplateID: boots.TemplateID, Count: 1, Price: 126000, ReferencePrice: 126000},
	}})
	s.storeExpects(time.Minute, "list", storeList(botwire.StoreRow{Object: boots.ObjectID, Count: 1, Price: 126000}))
}

// Features: crafting, market, shop, store, warehouse, workshop.
//
// The Gemstone D waits for the rest of the chain: a workshop that lacks a part no merchant sells
// (the designs) buys no Gemstone D, so no Gemstone is spent on a piece it cannot make; the shop
// errand does not walk to the merchant within a day.
func TestSpecArmorChainWaitsForParts(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the merchant-sold lacks of a gear target are the new brain's")
	}
	s := armorWorkshop(t, armorParts()[1:]...)
	for _, f := range s.played(24 * time.Hour) {
		if f.Rule == "shop" {
			t.Fatalf("the shop errand wrote %x with the designs missing, want no visit", f.Frame)
		}
	}
}
