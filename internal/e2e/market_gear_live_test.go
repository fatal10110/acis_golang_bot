package e2e

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestLiveMarketGear's piece: Chain Boots (2429), C-grade boots no merchant
// sells, made by the dwarven recipe Chain Boots (recipe 281, scroll 2990)
// of Create Item level 4 (recipes.xml). The customer is a level-40 Human
// Fighter with Expertise C (skill 239 level 2).
const (
	chainBoots       int32 = 2429
	chainBootsRecipe int32 = 281
	chainBootsScroll int32 = 2990
	expertise        int32 = 239
	gearCustLevel    int32 = 40
	// gearCustAdena pays the boots at the top markup (120 % of their
	// reference price) past the gear floor.
	gearCustAdena int32 = 300000
)

// TestLiveMarketGear has a customer bot buy C-grade gear from a bot's sell
// store and wear it (#799 scenario 2, docs/crafter-market.md sections 5.1
// and 7.1). The GM teaches a workshop in Gludin the Chain Boots recipe and
// gives it a pair: a learned target's product, which its town spell lists
// in a sell store at 90-120 % of the reference price, on the board. A
// level-40 Human Fighter with Expertise C and no boots, recalled next to
// it, reads the board's listing (no merchant sells C-grade gear), buys the
// boots and wears them.
func TestLiveMarketGear(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	ctx := scenarioCtx(t, 12*time.Minute)
	travel, items := townData(t, tg)
	board := marketBoard(travel)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account("mkg", 1)
	custAcc, _ := tg.Account("mkg", 2)
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), chainBoots)...), custAcc, &botclient.HumanFighter,
		stripEnd{adena: gearCustAdena, level: gearCustLevel}, squiresSword, squiresShirt, squiresPants)

	ws := runWorkshop(t, ctx, tg, gm, wsAcc, workshopSetup{
		travel: travel, board: board, at: gludinSymbols, session: 4 * time.Minute, createItem: 4,
		recipes: []workshopRecipe{{chainBootsRecipe, chainBootsScroll}},
		trim:    map[int32]int{chainBoots: 0, chainBootsScroll: 0},
	})
	gmGive(t, ctx, gm, ws, chainBoots, 1)
	cust := marketCustomer(t, ctx, tg, gm, custAcc, travel, board, ws)
	gmOn(t, ctx, gm, cust, fmt.Sprintf("skill set %d 2", expertise))

	awaitStore(t, ctx, ws, storeModeSell, 0, 6*time.Minute)
	untilServed(t, ctx, cust.name+" buys the workshop's boots", cust.watch, storeBuyRefused(cust.watch, ws.id), func() string {
		switch {
		case len(sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreBuy)) == 0:
			return fmt.Sprintf("no RequestPrivateStoreBuy (rule %q)", cust.bot.Status().Rule)
		case !cust.wields(chainBoots):
			return fmt.Sprintf("boots not worn (carried %d)", cust.carries(chainBoots))
		}
		return ""
	})
	for _, p := range sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreBuy) {
		if p.Target != ws.id {
			t.Errorf("%s bought from %d, want %s's store %d", cust.name, p.Target, ws.name, ws.id)
		}
	}
	if ws.carries(chainBoots) != 0 {
		t.Errorf("%s still carries %d boots, want them sold", ws.name, ws.carries(chainBoots))
	}
}
