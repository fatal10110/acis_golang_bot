package botclient_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

func init() {
	registerSpecs(TestSpecCrafterCrystalCExpiryBought, TestSpecCrafterCrystalCExpiryUnbought)
}

// Features: crafting, gear, multisell, shop, workshop.
//
// A Warsmith's workshop wearing a shadow sword, short of Crystal C, carries the sword it
// falls back to, a sword of the batch, and has bought the two the exchange takes. The shadow
// weapon expires: the gear errand wears the held sword, not one of the two, and the exchange
// walks to the blacksmith with those (#1707).
func TestSpecCrafterCrystalCExpiryBought(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("wearing the held batch sword at the shadow weapon's expiry is the new brain's only")
	}
	s := expiryWorkshop(t)
	sword := botwire.BuyRow{Item: botclient.CraftCSword, Count: 1}
	s.wantShop(10*time.Second, buy(botclient.CraftCShopList, sword, sword))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemAdded, Item: supplySword(supplySwordA)},
		{State: botclient.ItemAdded, Item: supplySword(supplySwordB)},
	}})
	s.expire()
	s.msWant("gear", time.Minute, botwire.ClientUseItem{ObjectID: keptCopy})
	s.wearKept()
	var walked bool
	for _, f := range s.played(time.Minute) {
		walked = walked || f.Rule == "exchange"
		if f.Rule == "gear" || f.Rule == "shop" {
			t.Fatalf("the %s rule wrote %x with the held sword worn", f.Rule, f.Frame)
		}
	}
	if !walked {
		t.Fatal("no frame of the exchange rule with the two swords bought and the held one worn")
	}
}

// Features: crafting, gear, multisell, shop, workshop.
//
// The same workshop before it has bought: the shadow weapon expires, it wears the held
// sword, and buys the two swords the exchange takes, not one (#1707).
func TestSpecCrafterCrystalCExpiryUnbought(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("wearing the held batch sword at the shadow weapon's expiry is the new brain's only")
	}
	s := expiryWorkshop(t)
	s.expire()
	sword := botwire.BuyRow{Item: botclient.CraftCSword, Count: 1}
	first := make(map[string]botwire.ClientPacket)
	for _, f := range s.played(10 * time.Second) {
		if first[f.Rule] != nil {
			continue
		}
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			t.Fatalf("decode %x: %v", f.Frame, err)
		}
		first[f.Rule] = p
	}
	if got, want := first["gear"], (botwire.ClientUseItem{ObjectID: keptCopy}); !reflect.DeepEqual(got, want) {
		t.Errorf("first frame of the gear rule = %#v, want %#v", got, want)
	}
	if got, want := first["shop"], buy(botclient.CraftCShopList, sword, sword); !reflect.DeepEqual(got, want) {
		t.Errorf("first frame of the shop rule = %#v, want %#v", got, want)
	}
}

// expiryWorkshop is the workshop with a shadow sword worn and the batch sword it falls back
// to carried, standing at the merchant with the buy window of its list open.
func expiryWorkshop(t *testing.T) *spec {
	t.Helper()
	s := supplyWorkshopOf(t, botclient.KeptWeaponCrystalCTravel(), []int32{botclient.CraftCRecipe}, 1, 2, supplyAdena,
		botclient.ShadowWorn(1000), supplySword(keptCopy), supplyCrystalD)
	s.supplyBuyWindow(int64(supplyAdena), datapack.Product{ItemID: botclient.CraftCSword, Price: botclient.CraftCSwordPrice})
	return s
}

// expire ends the worn shadow weapon as the server does: the item is removed.
func (s *spec) expire() {
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.ShadowWorn(1000)}}})
}

// wearKept is the server's answer to the use of the held sword.
func (s *spec) wearKept() {
	it := supplySword(keptCopy)
	it.Equipped = true
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: it}}})
}
