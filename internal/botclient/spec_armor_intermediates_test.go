package botclient_test

// The armor chain's intermediates (#1580): a workshop whose book holds Mithril Boots (recipe 96)
// but not the recipe of the Crafted Leather (41), seen from outside. It asks the market board for
// the Crafted Leather's scroll, worth what the eight Crafted Leather of a craft cost (5700 each),
// instead of leaving the leather a base lack no merchant sells; with the recipe in its book the
// leather is crafted from the recipe's materials and no scroll is asked for.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// intermediatesWorkshop is armorWorkshop over ArmorIntermediatesTravel with book as its dwarven
// book, and the board it posts on.
func intermediatesWorkshop(t *testing.T, book []int32, items ...botclient.Item) (*spec, *botclient.StoreRegistry) {
	t.Helper()
	return intermediatesWorkshopOver(t, botclient.ArmorIntermediatesTravel(), book, items...)
}

// intermediatesWorkshopOver is intermediatesWorkshop over the travel map m.
func intermediatesWorkshopOver(t *testing.T, m *botclient.TravelMap, book []int32, items ...botclient.Item) (*spec, *botclient.StoreRegistry) {
	t.Helper()
	cfg := workshopConfig(nil)
	cfg.Travel, cfg.Nav = m, botclient.FixtureNav(t)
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
	}}, botclient.RecipeBookItemList{Dwarven: true, MaxMP: 400, Recipes: book}, botclient.RecipeBookItemList{MaxMP: 400},
		botclient.ItemList{Items: append([]botclient.Item{adena(armorAdena)}, items...)},
		botclient.NPCInfo{ObjectID: workshopKeeperObj, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: botclient.ArmorKeeperX}})
	s.keeperVisit(time.Minute, "WithdrawP")
	s.feed(botclient.WarehouseWithdrawList{Type: 1})
	return s, reg
}

// Features: market, workshop.
//
// A workshop that knows Mithril Boots, lacks the Crafted Leather's recipe and holds the scroll of
// neither it nor carries the leather, posts the Crafted Leather's scroll on the market board at
// 45,600 (eight Crafted Leather at 5,700); once its book holds the recipe it posts none. The new
// brain's: the present brain plans no want for an intermediate's scroll.
func TestSpecArmorIntermediateScrollWanted(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the intermediates' scroll wants are the new brain's")
	}
	for _, tt := range []struct {
		name string
		book []int32
		want int64
	}{
		{"the recipe unknown", []int32{botclient.ArmorRecipe}, 45600},
		{"the recipe known", []int32{botclient.ArmorRecipe, botclient.ArmorLeatherRecipe}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, reg := intermediatesWorkshop(t, tt.book, armorParts()[2:]...)
			s.played(10 * time.Minute)
			if got := botclient.BoardWantPrice(reg, botclient.ArmorLeatherScroll, s.now); got != tt.want {
				t.Fatalf("board price of scroll %d = %d, want %d", botclient.ArmorLeatherScroll, got, tt.want)
			}
		})
	}
}

// Features: crafting, market, warehouse, workshop.
//
// The scroll the workshop asked for, once carried, is used by rule "recipe"; the book it then
// holds (96 and 41) lets the workshop craft the Crafted Leather from the Cord, the Leather and the
// Coal it carries: its first craft is recipe 41, not the boots.
func TestSpecArmorIntermediateLearnsAndCrafts(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the merchant-sold lacks of a gear target are the new brain's")
	}
	const scrollObj = 150
	items := append(armorParts()[2:],
		stack(scrollObj, botclient.ArmorLeatherScroll, 1), stack(151, botclient.ArmorCord, 32),
		stack(152, botclient.ArmorPlainLeather, 32), stack(153, botclient.ArmorCoal, 32))
	s, _ := intermediatesWorkshop(t, []int32{botclient.ArmorRecipe}, items...)
	f := s.gearFrame("recipe", 5*time.Minute)
	if p, ok := s.craftDecoded(f).(botwire.ClientUseItem); !ok || p.ObjectID != scrollObj {
		t.Fatalf("frame of rule recipe = %#v, want the scroll used", s.craftDecoded(f))
	}
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: stack(scrollObj, botclient.ArmorLeatherScroll, 1)}}},
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 400, Recipes: []int32{botclient.ArmorRecipe, botclient.ArmorLeatherRecipe}})
	f = s.gearFrame(workshopRule, 2*time.Hour)
	if p, ok := s.craftDecoded(f).(botwire.ClientRequestRecipeItemMakeSelf); !ok || p.RecipeID != botclient.ArmorLeatherRecipe {
		t.Fatalf("frame of the workshop = %#v, want the craft of the Crafted Leather", s.craftDecoded(f))
	}
}
