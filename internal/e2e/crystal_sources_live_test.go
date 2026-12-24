package e2e

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The workshop's Crystal C batch scenario (#982, docs/crafter-market.md
// section 4, "Crystal C supply"): Recipe: Soulshot C (recipes.xml recipe
// 21, scroll 1805, Create Item 4) takes a Crystal C beside 15 Soul Ore, so
// a workshop with it in its book and no Crystal C is short of one craft's.
const (
	soulshotCRecipe int32 = 21
	soulshotCScroll int32 = 1805
	soulshotC       int32 = 1464
	// dualCrystalC is what crystallizing the Crimson Sword*Crimson Sword
	// gives (items/2500-2599.xml crystal_count).
	dualCrystalC int32 = 784
	// batchAdena pays the gear floor (KeepAdena 10000 at most) and the
	// trip home; the swords are given, so the batch spends none.
	batchAdena int32 = 100000
)

// TestLiveWorkshopCrystalC has a Warsmith's workshop (Crystallize 2, Create
// Item 4, level 46) at a Giran blacksmith, with Soulshot C to learn, no
// Crystal C, and two Crimson Swords and 54 Crystal D carried from before
// it logs in, make Crystal C through list 1001 (#982): it learns the
// recipe, so its chain lacks a Crystal C; it trades the swords and the
// crystals in at the blacksmith for the C-grade Crimson Sword*Crimson Sword
// (one MultiSellChoose of 1001, as MS6 #891 does), and its town spell's
// craft step crystallizes the dual (one RequestCrystallizeItem) into 784
// Crystal C. The swords and crystals are seeded before the bot's login and
// the skills again right after it, so the exchange, ready once the recipe
// is learned, comes before the town spell's craft step, which first walks
// to a keeper 2,200 away (rule "exchange" runs before rule "workshop").
func TestLiveWorkshopCrystalC(t *testing.T) {
	t.Parallel()
	liveWorkshopCrystalC(t, armPresent)
}

// liveWorkshopCrystalC is the scenario of TestLiveWorkshopCrystalC with the workshop on the arm's
// brain (the arm's session; its persona is the scenario's own), an account of the group beside
// the arm's suffix. The arms take Giran's blacksmith one at a time (giranCrystal).
func liveWorkshopCrystalC(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &giranCrystal)
	ctx := scenarioCtx(t, 16*time.Minute)
	travel, items := townData(t, tg)
	board := marketBoard(travel)
	gm := enterGM(t, ctx, tg)
	acc, _ := tg.Account("wcc"+arm.suffix, 1)
	class := &botclient.DwarvenFighter
	// What an earlier run left: its crystals, ore, shots and scroll, then
	// its swords and dual (strip), and the recipe it learned (parkAt).
	trimCarried(t, ctx, tg, acc, class, map[int32]int{crystalC: 0, crystalD: 0, soulOre: 0, soulshotC: 0, soulshotCScroll: 0})
	parkAt(t, ctx, tg, gm, acc, class, giranSmiths, soulshotCRecipe)
	strip(t, ctx, tg, gm, items, acc, class,
		stripEnd{at: giranSmiths, level: multisellLevel, adena: batchAdena, carry: map[int32]int32{crystalD: dualCrystals, soulshotCScroll: 1}})
	seedBatch(t, ctx, tg, gm, acc, class)

	f := runWatched(t, ctx, tg, acc, botSetup{
		class:   class,
		persona: func() botclient.Persona { return workshopPersona(marketSession) },
		brain:   onBoard(travel, board),
		session: arm.session,
	})
	// The skills again: the login rewards the level's Create Item, which
	// undoes a higher one set before it (runWorkshop).
	gmOn(t, ctx, gm, f, fmt.Sprintf("skill set %d 4", createItem), fmt.Sprintf("skill set %d 2", crystallize))
	waitFor(t, ctx, f.name+" registers Soulshot C", func() bool {
		known, _ := dwarvenBook(f)
		return slices.Contains(known, soulshotCRecipe)
	})
	t.Logf("%s at %v carries %d Crimson Swords, %d Crystal D and %d Crystal C", f.name, f.bot.Status().Position,
		f.carries(crimsonSword), f.carries(crystalD), f.carries(crystalC))

	untilServedBy(t, ctx, f.name+" exchanges its swords for the dual and crystallizes it", time.Now().Add(10*time.Minute), f.watch, multisellRefused(f.watch), func() string {
		switch {
		case len(chooses(f, "1001")) == 0:
			return fmt.Sprintf("no MultiSellChoose of 1001 (rule %q, %d Crimson Swords, %d Crystal D)", f.bot.Status().Rule, f.carries(crimsonSword), f.carries(crystalD))
		case len(sentOf(f.watch.Sent(), opcode.GameClientRequestCrystallizeItem)) == 0:
			return fmt.Sprintf("no RequestCrystallizeItem (rule %q, %d duals)", f.bot.Status().Rule, f.carries(crimsonDual))
		case f.carries(crystalC) < dualCrystalC:
			return fmt.Sprintf("%d Crystal C, %d duals (rule %q)", f.carries(crystalC), f.carries(crimsonDual), f.bot.Status().Rule)
		}
		return ""
	})
	if n := len(chooses(f, "1001")); n != 1 {
		t.Errorf("%s sent %d MultiSellChoose of 1001, want one batch", f.name, n)
	}
	if n := f.carries(crimsonSword) + f.carries(crimsonDual); n != 0 {
		t.Errorf("%s carries %d swords and duals, want both swords exchanged and the dual crystallized", f.name, n)
	}
}

// seedBatch enters account's character of class as a scripted client and
// has the GM give it Create Item 4 and Crystallize 2 (stored skills, kept
// at the bot's login) and two Crimson Swords, one a give: a non-stackable
// give of two arrives as one when the server's multiple item drop rule is
// off (player.createItem). It logs out where it stands.
func seedBatch(t *testing.T, ctx context.Context, tg *Target, gm *GMClient, account string, class *botclient.StartingClass) {
	t.Helper()
	c, err := tg.EnterWhenFree(ctx, account, character(t, account, class), nil)
	if err != nil {
		t.Fatal(err)
	}
	logoutAtEnd(t, c)
	tg.Own(c.Self.Name, c.Self.ObjectID)
	inv := make(map[int32]botclient.Item)
	list, err := c.Await(ctx, time.Minute, func(ev botclient.Event) bool {
		_, ok := ev.(botclient.ItemList)
		return ok
	})
	if err != nil {
		t.Fatalf("seed %s: its ItemList: %v", c.Self.Name, err)
	}
	applyInventory(inv, list)
	if err := gm.Command(ctx, "teleportto "+c.Self.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := gm.Await(ctx, EntryTimeout, charInfoOf(c.Self.ObjectID)); err != nil {
		t.Fatalf("GM next to %s: %v", c.Self.Name, err)
	}
	if err := gm.Select(ctx, c.Self.ObjectID); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{fmt.Sprintf("skill set %d 4", createItem), fmt.Sprintf("skill set %d 2", crystallize)} {
		if err := gm.OnTarget(ctx, c.Self.ObjectID, cmd); err != nil {
			t.Fatal(err)
		}
	}
	for n := int32(1); n <= 2; n++ {
		if err := gm.Give(ctx, c.Self.ObjectID, crimsonSword, 1); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Await(ctx, time.Minute, func(ev botclient.Event) bool {
			applyInventory(inv, ev)
			return carriedOf(inv, crimsonSword) >= n
		}); err != nil {
			t.Fatalf("seed %s: Crimson Sword %d: %v", c.Self.Name, n, err)
		}
	}
	t.Logf("%s seeded: %d Crimson Swords, %d Crystal D", c.Self.Name, carriedOf(inv, crimsonSword), carriedOf(inv, crystalD))
	lctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := c.Logout(lctx); err != nil {
		t.Fatalf("seed %s: logout: %v", c.Self.Name, err)
	}
	c.Close()
}
