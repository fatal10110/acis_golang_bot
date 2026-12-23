package botclient_test

// The luxury exchange (exchange.go, docs/multisell.md section 4): Giran's
// Galladucci makes a C sword from Crystal C and D, so a bot carrying the
// crystals visits him, opens the list from his page and chooses its row.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// msLuxury is a level 40 human fighter at Expertise C carrying items, with
// Galladucci in sight and at his page.
func msLuxury(t *testing.T, cfg botclient.BrainConfig, items ...botclient.Item) *spec {
	t.Helper()
	return msVisit(t, cfg, "exchange", me(0, 40, 0), 2, botclient.LuxuryMerchantObj, botclient.LuxuryMerchantNPC, items...)
}

// msLuxuryReady carries the crystals of the C sword, and one Crystal C more.
func msLuxuryReady() []botclient.Item {
	return []botclient.Item{msAdena(1000), botclient.LuxuryCrystalC(botclient.LuxuryCrystalsC + 1), botclient.DualCrystalStack(botclient.LuxuryCrystalsD)}
}

// msLuxuryChoose is the choice of the list's only row, one unit.
var msLuxuryChoose = botwire.ClientMultiSellChoose{ListID: botwire.MultiSellListID("300974001"), EntryID: 1, Amount: 1}

// msLuxuryTo walks the exchange to the list shown with c Crystal C in its row:
// the link to the list from the first page.
func (s *spec) msLuxuryTo(c int32) {
	s.t.Helper()
	s.feed(botclient.LuxuryPage)
	s.msWant("exchange", 10*time.Second, msBypass(botclient.LuxuryMerchantObj, "multisell 300974001"))
	s.feed(botclient.LuxuryShown(c))
}

// Features: multisell, gear.
//
// A luxury exchange: a bot carrying the crystals of the C sword talks to
// Galladucci, takes the list's link from his first page and chooses the row by
// the entry id the shown list gives it; once the sword is in the bag the gear
// rule wears it and the exchange is not asked again.
func TestSpecExchangeLuxury(t *testing.T) {
	s := msLuxury(t, msConfig(t, botclient.LuxuryTravel()), msLuxuryReady()...)
	s.msLuxuryTo(botclient.LuxuryCrystalsC)
	s.msWant("exchange", 10*time.Second, msLuxuryChoose)
	made := botclient.LuxuryMade
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: botclient.DualCrystalStack(botclient.LuxuryCrystalsD)},
		{State: botclient.ItemModified, Item: botclient.LuxuryCrystalC(1)},
		{State: botclient.ItemAdded, Item: made},
	}}, botclient.SystemMessage{ID: msTraded})
	s.msWant("gear", time.Minute, botwire.ClientUseItem{ObjectID: made.ObjectID})
	if !s.msSilent("exchange", 4*time.Hour) {
		t.Fatal("a second exchange with the sword carried")
	}
}

// Features: multisell.
//
// A list whose row asks more Crystal C than the bot planned is never
// chosen: the visit ends with the merchant shunned, counted as given up as
// unaffordable, and the exchange comes again after the rest.
func TestSpecExchangeLuxuryDearer(t *testing.T) {
	cfg, reg := msMetered(msConfig(t, botclient.LuxuryTravel()))
	s := msLuxury(t, cfg, msLuxuryReady()...)
	s.msLuxuryTo(botclient.LuxuryCrystalsC + 1)
	if !s.msSilent("exchange", msRestNothing-time.Minute) {
		t.Fatal("a frame of the exchange within the rest")
	}
	if got := msGiveUps(reg, s.now); len(got) != 1 || got["exchange/list/unaffordable"] != 1 {
		t.Fatalf("give-ups = %v, want one unaffordable", got)
	}
	s.msWant("exchange", 12*time.Minute, botwire.ClientAction{ObjectID: botclient.LuxuryMerchantObj})
}
