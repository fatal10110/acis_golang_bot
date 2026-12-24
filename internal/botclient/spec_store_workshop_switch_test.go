package botclient_test

// The workshop's stores with the persona's store switch off (#1531, docs/composition.md FM4b "The
// switches": the row "store" runs whatever the set holds, the workshop's stores too). The switch
// gates the loot sell store alone; the manufacture, buy and products stores open as with it on.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// storeOff is edit with the store switch off.
func storeOff(edit func(*botclient.BrainConfig)) func(*botclient.BrainConfig) {
	return func(c *botclient.BrainConfig) {
		if edit != nil {
			edit(c)
		}
		*c = without(*c, botclient.FeatureStore)
	}
}

// Features: store, workshop.
//
// A workshop whose persona does not name the store still asks for the dwarven page, titles the
// workshop and lists its recipes at their fees, all by rule "store", and quits a list the server
// refuses, as with the store on (TestSpecStoreManufactureOpens).
func TestSpecStoreOffManufactureOpens(t *testing.T) {
	ask := botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)
	manage := botclient.RecipeShopManageList{
		OwnerID: selfID, Adena: 1000, Dwarven: true,
		Book: []botwire.WorkshopRecipe{{RecipeID: botclient.WorkshopSwordRcp, Index: 1}, {RecipeID: botclient.WorkshopHelmRcp, Index: 2}},
	}
	list := botwire.EncodeRequestRecipeShopListSet(storeFeeOffers())
	t.Run("opens", func(t *testing.T) {
		s := storeShop(t, ask, storeOff(storeFees))
		s.feed(manage)
		s.storeExpects(30*time.Second, "title", botwire.EncodeRequestRecipeShopMessageSet(storeWorkshopTitle))
		s.storeExpects(30*time.Second, "list", list)
		s.storeShownAs(5)
		if frames := s.raw(time.Minute); storeSome(frames) {
			t.Fatalf("the open workshop wrote %d store frames", len(frames))
		}
	})
	t.Run("a list the server refuses", func(t *testing.T) {
		s := storeShop(t, ask, storeOff(storeFees))
		s.feed(manage)
		s.storeExpects(30*time.Second, "list", list)
		s.feed(manage)
		s.storeExpects(storeReplyBound, "quit", botwire.EncodeRequestRecipeShopManageQuit())
	})
}

// Features: store, workshop.
//
// A workshop short of a material opens its buy store with the store switch off: the manage
// window, the title and the list of what it lacks, and the shortfall met quits it, as with the
// switch on (TestSpecStoreBuys).
func TestSpecStoreOffBuys(t *testing.T) {
	ask := botwire.EncodeRequestPrivateStoreManageBuy()
	one := botclient.Item{ObjectID: workshopOreObj, TemplateID: botclient.WorkshopOre, Count: 1, SubCategory: 5}
	gems := botclient.Item{ObjectID: workshopGemObj, TemplateID: botclient.WorkshopGem, Count: 3, SubCategory: 5}
	ore := botwire.BuyStoreItem{TemplateID: botclient.WorkshopOre, Count: 1, ReferencePrice: 10}
	gem := botwire.BuyStoreItem{TemplateID: botclient.WorkshopGem, Count: 1, ReferencePrice: 20}
	list := botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{{TemplateID: botclient.WorkshopOre, Count: 1, Price: 7}})
	manage := botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 100000, Candidates: []botwire.BuyStoreItem{gem, ore}}
	s := storeShop(t, ask, storeOff(nil), one, gems, adena(100000))
	s.feed(manage)
	s.storeExpects(30*time.Second, "title", botwire.EncodeSetPrivateStoreMsgBuy(storeWorkshopTitle))
	s.storeExpects(30*time.Second, "list", list)
	s.storeShownAs(3)
	s.raw(2 * time.Second)
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
		State: botclient.ItemModified, Item: botclient.Item{ObjectID: workshopOreObj, TemplateID: botclient.WorkshopOre, Count: 2, SubCategory: 5},
	}}})
	s.storeExpects(10*time.Second, "quit", botwire.EncodeRequestPrivateStoreQuitBuy())
}

// Features: store, workshop.
//
// A workshop carrying a product opens the sell store of its products with the store switch off:
// the sell manage window, the title and a list of the products alone at the product markup, as
// with the switch on (TestSpecStoreSellsProducts).
func TestSpecStoreOffSellsProducts(t *testing.T) {
	ask := botwire.EncodeRequestPrivateStoreManageSell()
	sword := botclient.Item{ObjectID: 300, TemplateID: botclient.WorkshopSword, Count: 2}
	ore := botclient.Item{ObjectID: workshopOreObj, TemplateID: botclient.WorkshopOre, Count: 5, SubCategory: 5}
	cands := []botclient.StoreItem{
		{ObjectID: ore.ObjectID, TemplateID: ore.TemplateID, Count: 5, Type2: 5, Price: 10, ReferencePrice: 10},
		{ObjectID: sword.ObjectID, TemplateID: sword.TemplateID, Count: 2, Price: 5000, ReferencePrice: 5000},
	}
	priced := func(c *botclient.BrainConfig) {
		c.Persona.Workshop.ProductMarkupMin, c.Persona.Workshop.ProductMarkupMax = 110, 110
		c.Persona.Workshop.Budget = 6000
	}
	s := storeShop(t, ask, storeOff(priced), sword, ore, adena(1000))
	s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: cands})
	s.storeExpects(30*time.Second, "title", botwire.EncodeSetPrivateStoreMsgSell(storeWorkshopTitle))
	s.storeExpects(30*time.Second, "list", storeList(botwire.StoreRow{Object: 300, Count: 1, Price: 5500}))
	s.storeShownAs(1)
	if frames := s.raw(time.Minute); storeSome(frames) {
		t.Fatalf("the open sell store wrote %d store frames", len(frames))
	}
}

// Features: store, workshop.
//
// The store switch still gates the loot sell store: a workshop carrying loot it could sell asks
// for the sell manage window with the store on, and with it off the workshop's stores are the
// only ones it opens.
func TestSpecStoreOffNoLootStore(t *testing.T) {
	ask := botwire.EncodeRequestPrivateStoreManageSell()
	loot := func(c *botclient.BrainConfig) {
		c.Travel = botclient.SessionStoreTravel()
		c.Persona.Store.Budget = 1 << 30
	}
	for _, tc := range []struct {
		name string
		edit func(*botclient.BrainConfig)
		want bool
	}{
		{"on", loot, true},
		{"off", storeOff(loot), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := storeShopEnters(t, tc.edit, botclient.SessionStoreGoods()...)
			_, asked := storeWrote(s.raw(10*time.Minute), ask)
			if asked != tc.want {
				t.Fatalf("the workshop asked for the sell manage window: %t, want %t", asked, tc.want)
			}
		})
	}
}
