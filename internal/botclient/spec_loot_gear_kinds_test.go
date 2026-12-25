package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() {
	registerSpecs(TestSpecLootNearFullBagTakesWeaponsOfAnyKind)
}

// Features: loot.
//
// A bag of 77 items under the limit of 80, on the shipped datapack (#1562): a
// magic book (Blood of Saints) and a fishing rod (Triton Pole) are weapons no
// class wields, yet worth a place of the last five for the town visit's sale,
// so the bot takes both; a recipe scroll nobody wants and a spellbook, which
// would take one of those places too, are left.
func TestSpecLootNearFullBagTakesWeaponsOfAnyKind(t *testing.T) {
	const (
		magicBook   int32 = 316
		fishingRod  int32 = 6534
		book              = lootA
		rod               = lootA + 1
		junkScroll        = lootA + 2
		junkSpellbk       = lootA + 3
	)
	s := newSpec(t, weightedConfig(t))
	var items []botclient.Item
	for i := range int32(77) {
		items = append(items, botclient.Item{ObjectID: 0x30000000 + i, TemplateID: 9000 + i, Count: 1})
	}
	s.enter(loaded(me(0, 20, 0)), botclient.ItemList{Items: items}, monster(wolfID, 20001, botclient.Point{X: 40}))
	s.feed(hitBy(wolfID)...)
	s.feed(botclient.Die{ObjectID: wolfID},
		dropped(wolfID, lies(junkScroll, otherScroll, 20)),
		dropped(wolfID, lies(junkSpellbk, junkSpellbook, 20)),
		dropped(wolfID, lies(book, magicBook, 20)),
		dropped(wolfID, lies(rod, fishingRod, 20)))
	ids, _ := lootClicks(t, s.played(40*time.Second))
	for _, want := range []int32{book, rod} {
		if !slices.Contains(ids, want) {
			t.Errorf("clicked %x, want %x among them", ids, want)
		}
	}
	for _, left := range []int32{junkScroll, junkSpellbk} {
		if slices.Contains(ids, left) {
			t.Errorf("clicked %x, %x among them: it needs a place of the last five and nobody wants it", ids, left)
		}
	}
}
