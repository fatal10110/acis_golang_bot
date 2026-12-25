package loot

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestFitsNearFullBag holds the last places of the bag (#1560): within
// view.BagFull's five of the limit an item needing a place fits only when the
// bot has a use for it: gear, a crafting material, a recipe scroll it keeps, a
// keeper's item, a kept item or a valuable (gear includes a weapon or armor of any
// kind, a magic book or a fishing rod, #1562); any other kind, a recipe scroll
// nobody wants included, is left for the town visit that sells it. A bag with
// room, or an item needing no place, is not held back.
func TestFitsNearFullBag(t *testing.T) {
	newStem := botclient.GroundItem{ObjectID: itemA, TemplateID: stem, Count: 3}
	stack := func(tpl int32) botclient.GroundItem {
		return botclient.GroundItem{ObjectID: itemA, TemplateID: tpl, Stackable: true, Count: 1}
	}
	keepsRecipe := func(it Item) bool { return it.TemplateID == recipeTpl }
	for _, tt := range []struct {
		name  string
		held  int
		hooks Hooks
		item  botclient.GroundItem
		want  bool
	}{
		{name: "six places free: junk", held: 74, item: newStem, want: true},
		{name: "five places free: junk is left", held: 75, item: newStem},
		{name: "one place free: junk is left", held: 79, item: newStem},
		{name: "five places free: a recipe scroll nobody wants is left", held: 75, item: stack(recipeTpl)},
		{name: "one place free: a recipe scroll nobody wants is left", held: 79, item: stack(recipeTpl)},
		{name: "five places free: a recipe scroll the bot keeps", held: 75, item: stack(recipeTpl), hooks: Hooks{Keeps: keepsRecipe}, want: true},
		{name: "one place free: a recipe scroll the bot keeps", held: 79, item: stack(recipeTpl), hooks: Hooks{Keeps: keepsRecipe}, want: true},
		{name: "no place free: a recipe scroll the bot keeps", held: 80, item: stack(recipeTpl), hooks: Hooks{Keeps: keepsRecipe}},
		{name: "five places free: a piece of gear", held: 75, item: botclient.GroundItem{ObjectID: itemA, TemplateID: ringTpl, Count: 1}, want: true},
		{name: "five places free: a magic book, which no class wields", held: 75, item: botclient.GroundItem{ObjectID: itemA, TemplateID: bookTpl, Count: 1}, want: true},
		{name: "one place free: a magic book, which no class wields", held: 79, item: botclient.GroundItem{ObjectID: itemA, TemplateID: bookTpl, Count: 1}, want: true},
		{name: "one place free: a fishing rod", held: 79, item: botclient.GroundItem{ObjectID: itemA, TemplateID: rodTpl, Count: 1}, want: true},
		{name: "no place free: a magic book", held: 80, item: botclient.GroundItem{ObjectID: itemA, TemplateID: bookTpl, Count: 1}},
		{name: "one place free: a new crafting material", held: 79, item: stack(craftTpl), want: true},
		{name: "five places free: what the bot keeps", held: 75, item: stack(potion), want: true},
		{name: "five places free: a herb needs no place", held: 80, item: botclient.GroundItem{ObjectID: itemA, TemplateID: herbTpl, Count: 1}, want: true},
		{name: "five places free: a keeper's item", held: 75, item: newStem, hooks: Hooks{KeeperTakes: func(botclient.GroundItem) bool { return true }}, want: true},
		{name: "five places free: a valuable", held: 75, item: newStem, hooks: Hooks{Valuable: func(botclient.Item) bool { return true }}, want: true},
		{name: "five places free: no valuable", held: 75, item: newStem, hooks: Hooks{Valuable: func(botclient.Item) bool { return false }}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.hooks = tt.hooks
			r.w.Self.InvLimit = 80
			items := []botclient.Item{{ObjectID: 0x50000000, TemplateID: adena, Count: 100}}
			for i := range int32(tt.held - 1) {
				items = append(items, botclient.Item{ObjectID: 0x50000001 + i, TemplateID: 3000 + i, Count: 1})
			}
			r.w.Apply(botclient.ItemList{Items: items}, t0)
			if got := r.loot().Fits(tt.item); got != tt.want {
				t.Fatalf("Fits = %v, want %v", got, tt.want)
			}
		})
	}
}
