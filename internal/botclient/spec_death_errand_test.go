package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() { registerSpecs(TestSpecDeathNamesItsErrand) }

// Features: death, supplytrip.
//
// TestSpecDeathNamesItsErrand (#1690): the record of a bot of no party that dies
// walking a supply trip names the errand under way and the rule it walked by.
func TestSpecDeathNamesItsErrand(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the errand of a death record is the new brain's")
	}
	l := newLogged(t, walkingHome(t))
	self := me(0, 10, 0)
	self.Pos, self.MaxLoad = turek, 100000
	l.enter(self, itemGained(0x30000002, 57, 100000), botclient.EtcStatusUpdate{DeathPenalty: 1})
	if len(walks(byRule(l.timedWalking(botclient.SupplyCheck+20*time.Second), "supply"))) == 0 {
		t.Fatal("the supply trip never walked")
	}
	l.feed(selfDie)
	r := l.record("bot: died")
	if r["errand"] != "supply" || r["walk_rule"] != "supply" {
		t.Errorf("errand = %v, walk_rule = %v, want supply for both", r["errand"], r["walk_rule"])
	}
}
