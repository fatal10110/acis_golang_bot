package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

func init() {
	registerSpecs(TestSpecCrafterCrystalCKeptFallback, TestSpecCrafterCrystalCBuysFallback)
}

// Features: crafting, gear, multisell, shop, workshop.
//
// A Warsmith's workshop wearing a shadow sword, short of Crystal C, carries the sword it
// falls back to at the shadow's expiry, a D sword list 1001 takes. That sword is not one of
// the two already bought: the shop errand buys two (#1704), and with them carried the
// exchange walks to the blacksmith. The present brain buys one.
func TestSpecCrafterCrystalCKeptFallback(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("leaving the fallback weapon out of the Crystal C batch is the new brain's only")
	}
	worn := botclient.ShadowWorn(1000)
	s := supplyWorkshopOf(t, botclient.KeptWeaponCrystalCTravel(), []int32{botclient.CraftCRecipe}, 1, 2, supplyAdena,
		worn, supplySword(keptCopy), supplyCrystalD)
	s.supplyBuyWindow(int64(supplyAdena), datapack.Product{ItemID: botclient.CraftCSword, Price: botclient.CraftCSwordPrice})
	sword := botwire.BuyRow{Item: botclient.CraftCSword, Count: 1}
	s.wantShop(10*time.Second, buy(botclient.CraftCShopList, sword, sword))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemAdded, Item: supplySword(supplySwordA)},
		{State: botclient.ItemAdded, Item: supplySword(supplySwordB)},
	}})
	var walked bool
	for _, f := range s.played(time.Minute) {
		walked = walked || f.Rule == "exchange"
		if f.Rule == "gear" {
			t.Fatalf("the gear rule wrote %x: the batch's swords are never worn", f.Frame)
		}
	}
	if !walked {
		t.Fatal("no frame of the exchange rule with the two swords bought and the held one carried")
	}
}

// Features: crafting, gear, multisell, shop, workshop.
//
// The same workshop with no permanent weapon behind the shadow sword buys the two swords
// the exchange takes. One of them is then the weapon it falls back to, so it buys a third
// and no more, and the exchange walks to the blacksmith (#1704).
func TestSpecCrafterCrystalCBuysFallback(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("leaving the fallback weapon out of the Crystal C batch is the new brain's only")
	}
	worn := botclient.ShadowWorn(1000)
	s := supplyWorkshopOf(t, botclient.KeptWeaponCrystalCTravel(), []int32{botclient.CraftCRecipe}, 1, 2, supplyAdena,
		worn, supplyCrystalD)
	product := datapack.Product{ItemID: botclient.CraftCSword, Price: botclient.CraftCSwordPrice}
	sword := botwire.BuyRow{Item: botclient.CraftCSword, Count: 1}
	s.supplyBuyWindow(int64(supplyAdena), product)
	s.wantShop(10*time.Second, buy(botclient.CraftCShopList, sword, sword))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemAdded, Item: supplySword(supplySwordA)},
		{State: botclient.ItemAdded, Item: supplySword(supplySwordB)},
	}})

	// The merchant is the bot's target still: one click talks to it.
	s.wantShop(30*time.Minute, botwire.ClientAction{ObjectID: supplyMerchant, Origin: botwire.Point{X: 4800}})
	s.feed(merchantPage(supplyMerchant, botclient.CraftCShopList))
	s.wantShop(10*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(supplyMerchant, botclient.CraftCShopList)})
	s.feed(buyWindow(int64(supplyAdena), botclient.CraftCShopList, product))
	s.wantShop(10*time.Second, buy(botclient.CraftCShopList, sword))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: supplySword(keptCopy)}}})

	var walked bool
	for _, f := range s.played(10 * time.Minute) {
		if f.Rule == "shop" {
			t.Fatalf("the shop errand wrote %x after the third sword", f.Frame)
		}
		walked = walked || f.Rule == "exchange"
	}
	if !walked {
		t.Fatal("no frame of the exchange rule with the three swords")
	}
}
