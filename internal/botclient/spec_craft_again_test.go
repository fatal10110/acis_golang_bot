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
	registerSpecs(TestSpecCraftAgainSameSpell)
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
