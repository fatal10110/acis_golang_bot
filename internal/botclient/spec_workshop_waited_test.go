package botclient_test

// A workshop with a full recipe book deletes a duplicate to learn an intermediate its own gear
// recipe waits for and no monster drops, however many workshops know it (#1614), seen from outside,
// on the new brain.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() {
	registerSpecs(TestSpecWorkshopFullBookLearnsWaitedIntermediate)
}

// Features: market, workshop, crafting.
//
// The book holds Mithril Boots and an old recipe, with room for two; two other workshops know the
// old one, and two know the Crafted Leather's, which the boots take and nothing but a craft gives.
func TestSpecWorkshopFullBookLearnsWaitedIntermediate(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the full book's rules are the new brain's")
	}
	s, reg := intermediatesWorkshopOver(t, botclient.ArmorForgetTravel(), []int32{botclient.ArmorRecipe, botclient.ArmorOldRecipe}, armorParts()[2:]...)
	for _, o := range []int32{0x10000f21, 0x10000f22} {
		var e botclient.RosterEntry
		e.SetBook([]int32{botclient.ArmorOldRecipe, botclient.ArmorLeatherRecipe})
		reg.SetRoster(o, &e)
	}
	s.feed(botclient.ExStorageMaxCount{DwarfRecipe: 2, CommonRecipe: 50})

	s.played(12 * time.Minute)
	if got := botclient.BoardWantPrice(reg, botclient.ArmorLeatherScroll, s.now); got != 45600 {
		t.Fatalf("board price of scroll %d = %d, want 45600: the boots wait for it", botclient.ArmorLeatherScroll, got)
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
