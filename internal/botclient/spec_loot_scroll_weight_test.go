package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() {
	registerSpecs(TestSpecLootScrollOnTheShippedWeights, TestSpecLootNearFullBagKeepsPlaceForWhatIsWanted)
}

// The specs of the loot rule over the weights of the shipped datapack (#1560):
// a recipe scroll has a weight in the table, so a bot with a weight limit picks
// it up, and a bag nearly full leaves its last places for it.
const (
	// broadSwordScroll is Recipe: Broad Sword, the scroll that dropped live on
	// 2026-12-25; neither Items nor EtcItems holds it.
	broadSwordScroll int32 = 1786
	// soulshotNG and lesserPotion are templates a kill drops that the table
	// always had.
	soulshotNG   int32 = 1835
	lesserPotion int32 = 1060
	// otherScroll is Recipe: Soulshot: C-Grade, which nobody keeps; junkSpellbook
	// Spellbook: Soul of the Phoenix, bastardSword a piece of gear.
	otherScroll   int32 = 1805
	junkSpellbook int32 = 8877
	bastardSword  int32 = 69
)

// weightedConfig is the default bot over the shipped datapack, carrying 1 kg
// of a 62100 weight limit.
func weightedConfig(t *testing.T) botclient.BrainConfig {
	cfg := specConfig()
	cfg.Travel = botclient.ShippedTravel(t)
	return cfg
}

// loaded is me with the weight limit the server sends.
func loaded(u botclient.UserInfo) botclient.UserInfo {
	u.Load, u.MaxLoad = 1000, 62100
	return u
}

// Features: loot.
//
// A kill that drops three stacks and a recipe scroll that no table of the
// datapack's items held, the scroll the third to fall: with the weights of the
// whole datapack the bot clicks it, the new brain first and the present brain
// when its turn comes, where it gave the scroll up with no click for want of a
// weight.
func TestSpecLootScrollOnTheShippedWeights(t *testing.T) {
	const scroll = lootA + 100
	s := newSpec(t, weightedConfig(t))
	s.enter(loaded(me(0, 20, 0)), monster(wolfID, 20001, botclient.Point{X: 40}))
	s.feed(hitBy(wolfID)...)
	s.feed(botclient.Die{ObjectID: wolfID},
		dropped(wolfID, lies(lootA, adenaTemplate, 20)),
		dropped(wolfID, lies(lootA+1, soulshotNG, 20)),
		dropped(wolfID, lies(scroll, broadSwordScroll, 20)),
		dropped(wolfID, lies(lootA+2, lesserPotion, 20)))
	ids, _ := lootClicks(t, s.played(40*time.Second))
	if !slices.Contains(ids, scroll) {
		t.Fatalf("clicked %x, want the scroll %x among them", ids, scroll)
	}
	if onNewBrain(t) && ids[0] != scroll {
		t.Errorf("clicked %x first, want the scroll %x", ids, scroll)
	}
}

// Features: loot.
//
// A bag of 77 items under the limit of 80, five kinds lying side by side: the
// bot keeps one of the recipe scrolls, so it takes it, and it takes a bastard
// sword (gear) and a stack of animal skin (a material of a recipe); a recipe
// scroll nobody wants and a spellbook would each take one of the last places
// and are left, for the town visit that sells them.
func TestSpecLootNearFullBagKeepsPlaceForWhatIsWanted(t *testing.T) {
	const (
		keptScroll = lootA
		sword      = lootA + 1
		skin       = lootA + 2
		junkScroll = lootA + 3
		spellbook  = lootA + 4
	)
	cfg := weightedConfig(t)
	cfg.Persona.Shop.Keep = append(cfg.Persona.Shop.Keep, broadSwordScroll)
	s := newSpec(t, cfg)
	var items []botclient.Item
	for i := range int32(77) {
		items = append(items, botclient.Item{ObjectID: 0x30000000 + i, TemplateID: 9000 + i, Count: 1})
	}
	s.enter(loaded(me(0, 20, 0)), botclient.ItemList{Items: items}, monster(wolfID, 20001, botclient.Point{X: 40}))
	s.feed(hitBy(wolfID)...)
	s.feed(botclient.Die{ObjectID: wolfID},
		dropped(wolfID, lies(junkScroll, otherScroll, 20)),
		dropped(wolfID, lies(spellbook, junkSpellbook, 20)),
		dropped(wolfID, lies(keptScroll, broadSwordScroll, 20)),
		dropped(wolfID, lies(sword, bastardSword, 20)),
		dropped(wolfID, lies(skin, animalSkin, 20)))
	ids, _ := lootClicks(t, s.played(40*time.Second))
	for _, want := range []int32{keptScroll, sword, skin} {
		if !slices.Contains(ids, want) {
			t.Errorf("clicked %x, want %x among them", ids, want)
		}
	}
	for _, left := range []int32{junkScroll, spellbook} {
		if slices.Contains(ids, left) {
			t.Errorf("clicked %x, %x among them: it needs a place of the last five and nobody wants it", ids, left)
		}
	}
}
