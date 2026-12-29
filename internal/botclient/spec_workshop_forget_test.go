package botclient_test

// A workshop with a full recipe book deletes a recipe other workshops know to learn one the fleet
// is short of (#1614), seen from outside, on the new brain: it asks for the scroll, deletes nothing
// while it only asks, and with the scroll in its bag deletes the recipe, then uses the scroll on the
// page the server sends back. The present brain has no such rule.

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() {
	registerSpecs(TestSpecWorkshopFullBookDeletesToLearn)
}

// Features: market, workshop, crafting.
//
// The book holds Mithril Boots and an old recipe two other workshops know, with room for two; the
// Crafted Leather's recipe is unknown to all.
func TestSpecWorkshopFullBookDeletesToLearn(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the full book's rules are the new brain's")
	}
	s, reg := intermediatesWorkshopOver(t, botclient.ArmorForgetTravel(), []int32{botclient.ArmorRecipe, botclient.ArmorOldRecipe}, armorParts()[2:]...)
	rosterKnows(reg, botclient.ArmorOldRecipe, 0x10000f21, 0x10000f22)
	s.feed(botclient.ExStorageMaxCount{DwarfRecipe: 2, CommonRecipe: 50})

	for _, f := range s.played(12 * time.Minute) {
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil {
			if _, ok := p.(botwire.ClientRequestRecipeBookDestroy); ok {
				t.Fatalf("rule %q deletes a recipe with no scroll in the bag", f.Rule)
			}
		}
	}
	if got := botclient.BoardWantPrice(reg, botclient.ArmorLeatherScroll, s.now); got != 45600 {
		t.Fatalf("board price of scroll %d = %d, want 45600: it makes room for it", botclient.ArmorLeatherScroll, got)
	}
	if slices.Contains(ownSkips(t, reg, s.now), botclient.ArmorLeatherScroll) {
		t.Fatal("the roster entry skips the scroll the workshop makes room for")
	}

	scroll := stack(120, botclient.ArmorLeatherScroll, 1)
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: scroll}}})
	got := s.until(time.Minute, botwire.ClientRequestRecipeBookDestroy{})
	if want := (botwire.ClientRequestRecipeBookDestroy{RecipeID: botclient.ArmorOldRecipe}); got != want {
		t.Fatalf("frame %#v, want %#v", got, want)
	}
	s.feed(botclient.SystemMessage{ID: 848}, botclient.RecipeBookItemList{Dwarven: true, MaxMP: 400, Recipes: []int32{botclient.ArmorRecipe}})
	s.want(time.Minute, "recipe", botwire.ClientUseItem{ObjectID: scroll.ObjectID})
}
