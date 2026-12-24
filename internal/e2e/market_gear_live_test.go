package e2e

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestLiveMarketGear's piece: a Tower Shield (103), a C-grade shield no
// merchant sells (reference price 258000), made by the dwarven recipe
// Tower Shield (recipe 116, scroll 2223) of Create Item level 5 for 156 MP
// (recipes.xml). The customer is a level-40 Human Fighter that keeps its
// class, with Expertise C (skill 239 level 2), a Sword of Revolution (129)
// and no shield: listed, the shield is its gear goal
// (TestMarketScenarioGoals).
const (
	towerShield int32 = 103
	// chainBoots are C-grade boots an earlier run's workshop may carry.
	chainBoots        int32 = 2429
	towerShieldRecipe int32 = 116
	towerShieldScroll int32 = 2223
	swordOfRevolution int32 = 129
	expertise         int32 = 239
	gearCustLevel     int32 = 40
	// gearWorkshopLevel gives the workshop the max MP of the recipe.
	gearWorkshopLevel int32 = 35
	// gearCustAdena pays the shield at the workshop's markup
	// (productMarkup, 283800) past the gear floor (10000).
	gearCustAdena int32 = 350000
)

// TestLiveMarketGear has a customer bot buy C-grade gear from a bot's sell
// store and wear it (#799 scenario 2, docs/crafter-market.md sections 5.1
// and 7.1). The GM teaches a workshop in Gludin (a store opens only in a
// board town, within 3000 of a gatekeeper, gludinCentre; its warehouse
// keeper stands about 3900 from its gatekeeper, so the workshop walks back
// from its warehouse visit to where its town spell began, #835) the Tower Shield
// recipe and gives it a shield: a learned target's product, which its town spell
// lists in a sell store at 90-120 % of the reference price, on the board.
// A level-40 Human Fighter with Expertise C and no shield, recalled next to
// it once the store is open, reads the board's listing (no merchant sells
// C-grade gear), buys the shield and wears it.
func TestLiveMarketGear(t *testing.T) {
	t.Parallel()
	liveMarketGear(t, "mkg", armPresent)
}

// TestLiveMarketGearHunterMarket is TestLiveMarketGear with the customer the hunter at the market
// on the present brain (#1163); the workshop is the present brain's, as the market's workshop is
// not on the new brain yet.
func TestLiveMarketGearHunterMarket(t *testing.T) {
	t.Parallel()
	liveMarketGear(t, "mkg", armMarketPresent)
}

// TestLiveMarketGearMarketNewBrain is TestLiveMarketGearHunterMarket with the customer on the new
// brain.
func TestLiveMarketGearMarketNewBrain(t *testing.T) {
	t.Parallel()
	liveMarketGear(t, "mkg", armMarketNewBrain)
}

// liveMarketGear is the scenario of TestLiveMarketGear for a customer of arm: an account of the
// group beside the arm's suffix, the workshop's the same on every arm (the arms run one at a
// time, alone).
func liveMarketGear(t *testing.T, group string, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketGludin)
	ctx := scenarioCtx(t, 14*time.Minute)
	travel, items := townData(t, tg)
	board := marketBoard(travel)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account(group, 1)
	// The third account, not the second: the second's character became a
	// Paladin in an early run, and a class the GM cannot set back never
	// wants the shield (TestMarketScenarioGoals).
	custAcc, _ := tg.Account(group+arm.suffix, 3)
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), towerShield, swordOfRevolution)...), custAcc, &botclient.HumanFighter,
		stripEnd{adena: gearCustAdena, level: gearCustLevel}, swordOfRevolution, squiresShirt, squiresPants)

	ws := runWorkshop(t, ctx, tg, gm, wsAcc, workshopSetup{
		travel: travel, board: board, at: gludinCentre, session: marketSession,
		level: gearWorkshopLevel, createItem: 5, adena: workshopAdena,
		recipes: []workshopRecipe{{towerShieldRecipe, towerShieldScroll}},
		trim:    map[int32]int{towerShield: 0, towerShieldScroll: 0, chainBoots: 0},
	})
	gmGive(t, ctx, gm, ws, towerShield, 1)

	awaitStore(t, ctx, ws, storeModeSell, 0, 8*time.Minute)
	cust := marketCustomerOn(t, ctx, tg, arm, gm, custAcc, travel, board, ws, fmt.Sprintf("skill set %d 2", expertise))
	untilServed(t, ctx, cust.name+" buys the workshop's shield", cust.watch, storeBuyRefused(cust.watch, ws.id), func() string {
		switch {
		case len(sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreBuy)) == 0:
			return fmt.Sprintf("no RequestPrivateStoreBuy (rule %q)", cust.bot.Status().Rule)
		case !cust.wields(towerShield):
			return fmt.Sprintf("shield not worn (carried %d)", cust.carries(towerShield))
		}
		return ""
	})
	for _, p := range sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreBuy) {
		if p.Target != ws.id {
			t.Errorf("%s bought from %d, want %s's store %d", cust.name, p.Target, ws.name, ws.id)
		}
	}
	if ws.carries(towerShield) != 0 {
		t.Errorf("%s still carries %d shields, want it sold", ws.name, ws.carries(towerShield))
	}
}
