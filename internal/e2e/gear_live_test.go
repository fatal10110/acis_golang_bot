package e2e

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// gearBound bounds each wait on a bot's gear errand: a UseItem takes a
// second, a merchant visit in the village a minute or two.
const gearBound = 5 * time.Minute

// gearAdena is the adena a buying scenario's bot carries at least when it
// logs in (stripEnd).
const gearAdena int32 = 30000

// fighterGear pins the persona's class table to one entry for every class:
// swords, blunts and their two-handed kinds in heavy armor, with a shield,
// weighed as fighters weigh gear (the default table's last entry,
// botclient defaultGearClasses). The scenarios' characters are human
// fighters (class 0): the GM changes no class, and the table is a persona
// default (D6). The entry is spelled out rather than taken from a build:
// the warrior's build gave it until the Warrior got a row of its own
// (#443), a two-handed blunt or a polearm with no shield for class 1 only,
// which left a class 0 bot with no entry, no shield and no weapon type to
// wear (#455).
func fighterGear(p *botclient.Persona) {
	p.Gear.Classes = []botclient.GearClass{{
		Weapons: []string{"SWORD", "BLUNT", "BIGSWORD", "BIGBLUNT"},
		Armor:   "HEAVY",
		Shield:  true,
		Weights: botclient.StatWeights{PAtk: 1, PAtkSpd: 1, PDef: 1, MDef: 1, SDef: 0.05},
	}}
}

// TestLiveGearWear runs a fighter that wears a sword and shield fighter's
// gear (fighterGear) in the Talking Island village, stripped to its
// starting set (#79): given a shield, a necklace and two Magic Rings, it
// wears all four, the rings on both fingers; given a Ring of Knowledge, it takes a Magic Ring off and
// wears that ring; given a two-handed sword, it wears it and the server
// takes the shield off.
func TestLiveGearWear(t *testing.T) {
	t.Parallel()
	liveGearWear(t, "gw", armPresent)
}

// TestLiveGearWearHunterTown is TestLiveGearWear for the hunter with the town errands on the
// present brain (#1161): its gear errand wears what it is given.
func TestLiveGearWearHunterTown(t *testing.T) {
	t.Parallel()
	liveGearWear(t, "gw", armTownPresent)
}

// TestLiveGearWearNewBrain is TestLiveGearWearHunterTown on the new brain (internal/brain):
// the same persona, character, steps and assertions, a bot of its own account.
func TestLiveGearWearNewBrain(t *testing.T) {
	t.Parallel()
	liveGearWear(t, "gw", armTownNewBrain)
}

// liveGearWear is the scenario of TestLiveGearWear for a bot of arm, an account of the group
// beside the arm's suffix.
func liveGearWear(t *testing.T, group string, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &townNPCs)
	ctx := scenarioCtx(t, 15*time.Minute)
	travel, items := townData(t, tg)
	gm := enterGM(t, ctx, tg)
	account, _ := tg.Account(group+arm.suffix, 1)
	strip(t, ctx, tg, gm, items, account, &botclient.HumanFighter, stripEnd{}, squiresSword, squiresShirt, squiresPants)
	f := runTownBotOn(t, ctx, tg, account, arm, &botclient.HumanFighter, travel, func(p *botclient.Persona) {
		fighterGear(p)
		// Wearing only: what it is given, never what it could buy or
		// what other players leave on the town's ground.
		p.Gear.Buy, p.Shop, p.Loot.Ground = false, botclient.ShopPolicy{}, botclient.GroundNone
	})
	toTown(t, ctx, tg, gm, f)

	gmOn(t, ctx, gm, f)
	gmGiveGear(t, ctx, gm, f, smallShield, 1)
	gmGiveGear(t, ctx, gm, f, necklaceOfMagic, 1)
	gmGiveGear(t, ctx, gm, f, magicRing, 2)
	wears(t, ctx, f, items, "shield, necklace and both rings", func(w map[int32]int) bool {
		return w[smallShield] == 1 && w[necklaceOfMagic] == 1 && w[magicRing] == 2 && w[squiresSword] == 1
	})

	gmGiveGear(t, ctx, gm, f, ringOfKnowledge, 1)
	wears(t, ctx, f, items, "a Ring of Knowledge for a Magic Ring", func(w map[int32]int) bool {
		return w[ringOfKnowledge] == 1 && w[magicRing] == 1
	})

	gmGiveGear(t, ctx, gm, f, redSunsetSword, 1)
	wears(t, ctx, f, items, "the two-handed sword, the shield taken off", func(w map[int32]int) bool {
		return w[redSunsetSword] == 1 && w[smallShield] == 0 && w[squiresSword] == 0
	})
}

// wears waits up to gearBound until what f wears, by template, passes ok.
func wears(t *testing.T, ctx context.Context, f *farmer, items map[int32]datapack.Item, what string, ok func(map[int32]int) bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, gearBound)
	defer cancel()
	until(t, ctx, f.name+" wears "+what, func() string {
		inv := inventory(f.watch.Seen(0))
		if ok(worn(inv)) {
			return ""
		}
		return fmt.Sprintf("wears %s (rule %q)", wornNames(inv, items), f.bot.Status().Rule)
	})
	t.Logf("%s wears %s: %s", f.name, what, wornNames(inventory(f.watch.Seen(0)), items))
}

// TestLiveGearBuy runs two fighters with adena in the Talking Island
// village next to the weapon and armor merchants, stripped to their
// starting sets, the first one with a Short Sword, a Shirt and Pants for
// its Squire's set, which no merchant buys back. That one plays the
// default persona (#40): it buys a better piece for a slot of its set,
// wears it, and sells the piece it took off. The other plays a rogue's
// class table (#79: daggers in light armor, class 7) unarmed: it buys a
// dagger and wears it.
func TestLiveGearBuy(t *testing.T) {
	t.Parallel()
	liveGearBuy(t, "gb", armPresent)
}

// TestLiveGearBuyHunterTown is TestLiveGearBuy for the hunter with the town errands on the
// present brain (#1161): its gear errand buys, wears and sells.
func TestLiveGearBuyHunterTown(t *testing.T) {
	t.Parallel()
	liveGearBuy(t, "gb", armTownPresent)
}

// TestLiveGearBuyNewBrain is TestLiveGearBuyHunterTown on the new brain (internal/brain):
// the same persona, character, steps and assertions, a bot of its own account.
func TestLiveGearBuyNewBrain(t *testing.T) {
	t.Parallel()
	liveGearBuy(t, "gb", armTownNewBrain)
}

// liveGearBuy is the scenario of TestLiveGearBuy for a bot of arm, an account of the group
// beside the arm's suffix.
func liveGearBuy(t *testing.T, group string, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &townNPCs)
	ctx := scenarioCtx(t, 20*time.Minute)
	travel, items := townData(t, tg)
	gm := enterGM(t, ctx, tg)
	buyerAcc, _ := tg.Account(group+arm.suffix, 1)
	rogueAcc, _ := tg.Account(group+arm.suffix, 2)
	// The buyer wears pieces a merchant buys back once they are replaced
	// (live, 30000 adena buys it better armor before a better sword).
	strip(t, ctx, tg, gm, items, buyerAcc, &botclient.HumanFighter, stripEnd{at: tiArmory, adena: gearAdena}, shortSword, shirt, pants)
	// The rogue's first visit is the weapon merchant's: the nearer one.
	strip(t, ctx, tg, gm, items, rogueAcc, &botclient.HumanFighter, stripEnd{at: tiWeapons, adena: gearAdena}, squiresShirt, squiresPants)
	starting := []int32{shortSword, shirt, pants}

	buyer := runTownBotOn(t, ctx, tg, buyerAcc, arm, &botclient.HumanFighter, travel, func(p *botclient.Persona) {
		// Gear only, and the piece it takes off sold at the next visit.
		// No jewelry: from the trainer both bots visit first, the
		// jewelry merchant stands nearest, and its visits took the
		// scenario's time (on main d9410f0 too).
		if arm.persona != nil {
			suppliesOff(p)
		}
		p.Shop.Restock, p.Shop.SellAt = nil, 1
		p.Gear.Jewelry = false
	})
	rogue := runTownBotOn(t, ctx, tg, rogueAcc, arm, &botclient.HumanFighter, travel, func(p *botclient.Persona) {
		if arm.persona != nil {
			suppliesOff(p)
		}
		p.Gear.Classes = []botclient.GearClass{{Weapons: []string{"DAGGER"}, Armor: "LIGHT"}}
		p.Shop.Restock = nil
		p.Gear.Jewelry = false
	})
	for _, f := range []*farmer{buyer, rogue} {
		t.Logf("%s has its adena at %v", f.name, f.bot.Status().Position)
	}

	var replaced, sold []string
	untilBy(t, ctx, buyer.name+" buys, wears and sells", time.Now().Add(2*gearBound), func() string {
		seen, sent := buyer.watch.Seen(0), buyer.watch.Sent()
		inv := inventory(seen)
		w := worn(inv)
		replaced, sold = nil, nil
		for _, tmpl := range starting {
			if w[tmpl] != 0 {
				continue
			}
			part := items[tmpl].BodyPart
			if !slices.ContainsFunc(slices.Collect(maps.Values(inv)), func(it botclient.Item) bool {
				return it.Equipped && items[it.TemplateID].BodyPart == part
			}) {
				continue
			}
			replaced = append(replaced, items[tmpl].Name)
			if soldTemplate(seen, sent, tmpl) {
				sold = append(sold, items[tmpl].Name)
			}
		}
		switch {
		case len(sentOf(sent, botclient.OpRequestBuyItem)) == 0:
			return fmt.Sprintf("no RequestBuyItem (rule %q)", buyer.bot.Status().Rule)
		case len(replaced) == 0:
			return fmt.Sprintf("wears %s", wornNames(inv, items))
		case len(sold) == 0:
			return fmt.Sprintf("took off %v, sold none of it (rule %q)", replaced, buyer.bot.Status().Rule)
		}
		return ""
	})
	t.Logf("%s wears %s; replaced %v, sold %v", buyer.name, wornNames(inventory(buyer.watch.Seen(0)), items), replaced, sold)

	// It may wear the Dagger every human fighter carries first.
	had := atLogin(rogue)
	wears(t, ctx, rogue, items, "a dagger it bought", func(w map[int32]int) bool {
		for id := range w {
			if items[id].Kind == "DAGGER" && carriedOf(had, id) == 0 {
				return len(sentOf(rogue.watch.Sent(), botclient.OpRequestBuyItem)) > 0
			}
		}
		return false
	})
}

// soldTemplate reports whether a RequestSellItem of sent named an item of
// template tmpl that the inventory seen leaves is gone.
func soldTemplate(seen []Seen, sent []Sent, tmpl int32) bool {
	objects := make(map[int32]bool)
	for _, s := range seen {
		one := make(map[int32]botclient.Item)
		applyInventory(one, s.Event)
		for id, it := range one {
			if it.TemplateID == tmpl {
				objects[id] = true
			}
		}
	}
	inv := inventory(seen)
	for _, p := range sentOf(sent, botclient.OpRequestSellItem) {
		for _, id := range soldObjects(p) {
			if _, carried := inv[id]; objects[id] && !carried {
				return true
			}
		}
	}
	return false
}

// atLogin is the inventory f's first ItemList shows.
func atLogin(f *farmer) map[int32]botclient.Item {
	inv := make(map[int32]botclient.Item)
	for _, s := range f.watch.Seen(0) {
		if l, ok := s.Event.(botclient.ItemList); ok {
			applyInventory(inv, l)
			break
		}
	}
	return inv
}
