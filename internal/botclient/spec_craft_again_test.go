package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The craft step runs again in the town spell (#1581), on the new brain: the workshop's armor
// chain, whose last material a shop errand buys after the step ended.

func init() {
	registerSpecs(TestSpecCraftAgainSameSpell, TestSpecCraftAgainStoreStands)
}

// craftAgainWithin is far under the town spell (workshopTown, an hour): a craft frame this soon
// after the purchase is the same spell's.
const craftAgainWithin = 10 * time.Minute

// Features: crafting, market, shop, store, warehouse, workshop.
//
// A workshop of Create Item 4 with Mithril Boots in its book carries every part but the nine
// Gemstone D, and buys them from the merchant the shop errand walks to, after its craft step
// ended. The boots are crafted (RequestRecipeItemMakeSelf 96 by rule "workshop") in the same town
// spell, minutes after the purchase and not a spell later. The new brain's.
func TestSpecCraftAgainSameSpell(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the craft step run again is the new brain's")
	}
	s := armorWorkshop(t, armorParts()...)
	s.armorBuysGemstones()
	f := s.gearFrame(workshopRule, craftAgainWithin)
	if p, ok := s.craftDecoded(f).(botwire.ClientRequestRecipeItemMakeSelf); !ok || p.RecipeID != botclient.ArmorRecipe {
		t.Fatalf("frame of the workshop = %#v, want the craft of Mithril Boots", s.craftDecoded(f))
	}
}

// Features: crafting, store, warehouse, workshop.
//
// A workshop keeper of the dwarven manufacture store stands: ore that arrives while the store
// shows (a sale's payment, a purchase) sends no craft frame of the workshop for the two minutes it
// stands, and once the store is closed the sword is crafted at once, in the same town spell. The
// new brain's.
func TestSpecCraftAgainStoreStands(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the craft step run again is the new brain's")
	}
	ask := botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)
	s := storeShop(t, ask, storeFees)
	s.feed(botclient.RecipeShopManageList{
		OwnerID: selfID, Adena: 1000, Dwarven: true,
		Book: []botwire.WorkshopRecipe{{RecipeID: botclient.WorkshopSwordRcp, Index: 1}, {RecipeID: botclient.WorkshopHelmRcp, Index: 2}},
	})
	s.storeExpects(30*time.Second, "list", botwire.EncodeRequestRecipeShopListSet(storeFeeOffers()))
	s.storeShownAs(5)
	s.raw(time.Minute)
	s.feed(itemGained(workshopOreObj, botclient.WorkshopOre, 2))
	for _, f := range s.played(2 * time.Minute) {
		if f.Rule == workshopRule {
			t.Fatalf("frame of the workshop while the store stands: %x", f.Frame)
		}
	}
	s.storeShownAs(0)
	for _, f := range s.played(20 * time.Minute) {
		if f.Rule != workshopRule {
			continue
		}
		if p, ok := s.craftDecoded(f).(botwire.ClientRequestRecipeItemMakeSelf); !ok || p.RecipeID != botclient.WorkshopSwordRcp {
			t.Fatalf("frame of the workshop after the store = %#v, want the craft of the sword", s.craftDecoded(f))
		}
		return
	}
	t.Fatal("no craft after the store closed")
}
