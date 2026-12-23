package botclient_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Features: supplytrip, shop, spots, status.
//
// TestSpecTownPrepStatus: a status published while the town preparation holds the bot
// shows it ("no spot: preparing in town"), whatever the adena: a status is a read, it
// does not open the gate, which only the spot rule's own pick does. A farmer short of a
// supply, with junk to sell, that cannot pay the supply (or can) walks to the merchant
// with the gate armed and the status naming it.
func TestSpecTownPrepStatus(t *testing.T) {
	for _, adena := range []int32{0, 50, 900, 100000} {
		t.Run(strconv.Itoa(int(adena))+" adena", func(t *testing.T) {
			s := newSpec(t, prepared(t))
			evs := []botclient.Event{me(botclient.ClassHumanMystic, 15, 0), itemGained(potionID, botclient.LesserPotion, 10)}
			for _, it := range junk(12) {
				evs = append(evs, itemGained(it.ObjectID, it.TemplateID, it.Count))
			}
			if adena > 0 {
				evs = append(evs, itemGained(adenaStackID, adenaItem, adena))
			}
			s.enter(evs...)
			var shopped bool
			for range 10 {
				for _, f := range s.timed(time.Second) {
					shopped = shopped || f.rule == "shop"
				}
				if !shopped {
					continue
				}
				if got := s.d.Bot().Status().NoSpot; !strings.Contains(got, "preparing in town") {
					t.Fatalf("status NoSpot = %q while the bot shops, want the preparation named", got)
				}
				return
			}
			t.Fatal("no shop frame within 10 s")
		})
	}
}
