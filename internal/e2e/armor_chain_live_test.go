package e2e

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The armor chain scenario (#1574): Mithril Boots, recipe 96 of recipes.xml (scroll 2203, Create
// Item 4, 138 MP): eight Mithril Boots Designs, eight Crafted Leather, a High Grade Suede, forty
// Crystal D and nine Gemstone D. The designs are the hunt's (#1575) and the leather and suede the
// intermediate recipes' (a follow-up), so the GM gives them with the crystals; the Gemstone D a
// spawned merchant sells (Giran's grocer, 30081, list 23) is the one material the workshop gets
// itself.
const (
	armorRecipeID  int32 = 96
	armorScrollID  int32 = 2203
	mithrilBoots   int32 = 62
	bootsDesign    int32 = 1958
	craftedLeather int32 = 1894
	highGradeSuede int32 = 1885
	gemstoneD      int32 = 2130
	// armorLevel gives the dwarf the max MP the recipe's 138 asks (the recipe is level 4: Create
	// Item 4 the GM sets), armorAdena the nine gemstones and the floors of its errands.
	armorLevel int32 = 40
	armorAdena int32 = 200000
	// armorCraftWait is how long after the purchase the craft is awaited: the persona's own town
	// spell (workshopPersona: an hour) is far longer, so a craft this soon is the same
	// spell's, the craft step run again (#1581).
	armorCraftWait = 5 * time.Minute
)

// TestLiveArmorChainNewBrain has a workshop of the new brain (Create Item 4, level 40) at Giran's
// blacksmith with Mithril Boots to learn and carrying every part of the pair but the nine Gemstone D
// (#1574): it buys the nine Gemstone D at Giran's grocer, a spawned merchant, with one RequestBuyItem
// of nine; the same town spell crafts the boots (RequestRecipeItemMakeSelf 96), the craft step run
// again once the purchase arrived (#1581); and its sell store lists them at the product markup of their reference price.
func TestLiveArmorChainNewBrain(t *testing.T) {
	t.Parallel()
	liveArmorChain(t, armWorkshopNewBrain)
}

// armorPersona is the workshop persona of the scenario (workshopPersona) with its shop errand on,
// which buys the Gemstone D, no shots or supplies to spend the adena on, and its own town spell:
// the craft after the purchase comes in the same one.
func armorPersona() botclient.Persona {
	p := workshopPersona(marketSession)
	p.Shop = botclient.WorkshopPersona().Shop
	p.Shop.Restock, p.Shop.Soulshots, p.Shop.Spiritshots, p.Shop.Comfort = nil, botclient.ShotStock{}, botclient.ShotStock{}, false
	return p
}

// liveArmorChain is the scenario of TestLiveArmorChainNewBrain for arm's brain.
func liveArmorChain(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &giranCrystal)
	ctx := scenarioCtx(t, 20*time.Minute)
	travel, _ := townData(t, tg)
	if !travel.SpawnedSold()[gemstoneD] {
		t.Fatal("the datapack's travel map has no spawned merchant that sells the Gemstone D")
	}
	board := marketBoard(travel)
	gm := enterGM(t, ctx, tg)
	acc, _ := tg.Account("arc"+arm.suffix, 1)
	class := &botclient.DwarvenFighter
	// An earlier run's parts, boots and scroll, its adena and its recipe.
	trimCarried(t, ctx, tg, acc, class, map[int32]int{
		adena: 0, soulshotNG: 0, mithrilBoots: 0, bootsDesign: 0, craftedLeather: 0, highGradeSuede: 0, crystalD: 0, gemstoneD: 0, armorScrollID: 0,
	})
	parkAt(t, ctx, tg, gm, acc, class, giranSmiths, armorRecipeID)
	f := runWatched(t, ctx, tg, acc, botSetup{
		class:   class,
		persona: armorPersona,
		brain:   onBoard(travel, board),
		session: arm.session,
	})
	gmTeleport(t, ctx, gm, giranSmiths)
	recallBot(t, ctx, tg, gm, f.name)
	// The level first: a level up rewards the Create Item level of the new level, which would undo
	// a higher one set before it.
	gmOn(t, ctx, gm, f, fmt.Sprintf("set level %d", armorLevel), fmt.Sprintf("skill set %d 4", createItem))
	gmGiveAdena(t, ctx, gm, f, armorAdena)
	waitFor(t, ctx, f.name+" reads its recipe book", func() bool {
		_, read := dwarvenBook(f)
		return read
	})
	gmGive(t, ctx, gm, f, armorScrollID, 1)
	waitFor(t, ctx, f.name+" registers Mithril Boots", func() bool {
		known, _ := dwarvenBook(f)
		return slices.Contains(known, armorRecipeID)
	})
	for _, g := range []struct{ item, n int32 }{{bootsDesign, 8}, {craftedLeather, 8}, {highGradeSuede, 1}, {crystalD, 40}} {
		gmGive(t, ctx, gm, f, g.item, g.n)
	}
	t.Logf("%s works at %v with Mithril Boots in its book, %d designs, %d leather, %d suede, %d Crystal D, %d Gemstone D",
		f.name, f.bot.Status().Position, f.carries(bootsDesign), f.carries(craftedLeather), f.carries(highGradeSuede), f.carries(crystalD), f.carries(gemstoneD))

	untilServedBy(t, ctx, f.name+" buys its nine Gemstone D", time.Now().Add(8*time.Minute), f.watch, merchantBuyRefused(f.watch), func() string {
		switch {
		case len(sentOf(f.watch.Sent(), botclient.OpRequestBuyItem)) == 0:
			return fmt.Sprintf("no RequestBuyItem (rule %q, %d adena)", f.bot.Status().Rule, f.carries(adena))
		case f.carries(gemstoneD) < 9 && len(sentOf(f.watch.Sent(), opcode.GameClientRequestRecipeItemMakeSelf)) == 0:
			// The craft step run again takes the nine at once: a bag with none left and the craft
			// sent is the purchase made.
			return fmt.Sprintf("%d Gemstone D (rule %q)", f.carries(gemstoneD), f.bot.Status().Rule)
		}
		return ""
	})
	untilServedBy(t, ctx, f.name+" crafts the Mithril Boots", time.Now().Add(armorCraftWait), f.watch, armorNoRefusal(f.watch), func() string {
		switch {
		case len(sentOf(f.watch.Sent(), opcode.GameClientRequestRecipeItemMakeSelf)) == 0:
			return fmt.Sprintf("no RequestRecipeItemMakeSelf (rule %q, %d Gemstone D, %d designs)", f.bot.Status().Rule, f.carries(gemstoneD), f.carries(bootsDesign))
		case f.carries(mithrilBoots) == 0:
			return fmt.Sprintf("no boots yet (rule %q, %d Gemstone D)", f.bot.Status().Rule, f.carries(gemstoneD))
		}
		return ""
	})
	made := inventory(f.watch.Seen(0))
	var obj int32
	for _, it := range made {
		if it.TemplateID == mithrilBoots {
			obj = it.ObjectID
		}
	}
	// The listing: the sell store of the workshop's products opens with the boots on its list, at
	// the product markup of their reference price (126000).
	after := len(sentOf(f.watch.Sent(), opcode.GameClientSetPrivateStoreListSell))
	untilServedBy(t, ctx, f.name+" lists the boots in its sell store", time.Now().Add(10*time.Minute), f.watch, armorNoRefusal(f.watch), func() string {
		lists := sentOf(f.watch.Sent(), opcode.GameClientSetPrivateStoreListSell)
		for _, l := range lists[min(after, len(lists)):] {
			if listsBoots(l.Payload, obj, 126000*productMarkup/100) {
				return ""
			}
		}
		return fmt.Sprintf("no sell list of object %d at %d among %d (rule %q)", obj, 126000*productMarkup/100, len(lists), f.bot.Status().Rule)
	})
	if n := len(sentOf(f.watch.Sent(), botclient.OpRequestBuyItem)); n != 1 {
		t.Errorf("%s sent %d RequestBuyItem, want the one of the nine Gemstone D", f.name, n)
	}
}

// listsBoots reports whether the payload of a SetPrivateStoreListSell lists object obj at price
// (the rows are int32 triples: object, count, price).
func listsBoots(payload []byte, obj int32, price int32) bool {
	row := binary.LittleEndian.AppendUint32(nil, uint32(obj))
	row = binary.LittleEndian.AppendUint32(row, 1)
	row = binary.LittleEndian.AppendUint32(row, uint32(price))
	return bytes.Contains(payload, row)
}

// armorNoRefusal is a check no packet matches: the step has no refusal of its own, only its
// deadline.
func armorNoRefusal(w *Watch) RefusalCheck {
	return RefusalCheck{From: len(w.Sent()), Packet: func(Sent) bool { return false }}
}

// TestArmorPersonaIsSupported checks the new brain accepts the persona the scenario plays, so a
// live run is not refused after its login (botclient.ErrBrainRefused).
func TestArmorPersonaIsSupported(t *testing.T) {
	if err := brain.Supports(armorPersona()); err != nil {
		t.Fatal(err)
	}
}
