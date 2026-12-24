package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// TestPartyFaresHooks holds the hooks of the fares and the crafting hand-over to their wires: with the
// party and the trade on, the party sets trip's FareHold, loot's keeper hooks and the warehouse's
// CraftAside, and the trade's wire sets the trade's hooks of the party and the party's two hooks of the
// trade; with the party off the trade's hooks stay nil, its off answers; with the trade off the party's
// bot sends no trade request (Trading).
func TestPartyFaresHooks(t *testing.T) {
	on := placesRig(t, everyPlace(), namesAll(t)...)
	pt := peek[*party.Party](on.b, "party")
	if h := peek[*trip.Trip](on.b, "trip").Hooks(); h.FareHold == nil {
		t.Error("trip's FareHold is not set by the party")
	}
	if h := peek[*loot.Loot](on.b, "loot").Hooks(); h.KeeperTakes == nil || h.KeptForKeeper == nil || h.KeepForKeeper == nil || h.KeeperFits == nil || h.RequeueKept == nil {
		t.Error("a loot's keeper hook is not set by the party")
	}
	if h := peek[*warehouse.Warehouse](on.b, "warehouse").Hooks(); h.CraftAside == nil {
		t.Error("the warehouse's CraftAside is not set by the party")
	}
	h := peek[*trade.Trade](on.b, "trade").Hooks()
	if h.PartnerTaken == nil || h.Step == nil || h.Sent == nil || h.PostCraft == nil || h.CraftHandStep == nil ||
		h.CraftTakeStep == nil || h.CraftAsideStands == nil || h.CraftAsideDone == nil || h.TakesCraft == nil {
		t.Error("a trade's hook of the party's fares is not set by the trade's wire")
	}
	if ph := pt.Hooks(); !ph.Trading || ph.HandLive == nil {
		t.Error("the party's hooks of the trade are not set by the trade's wire")
	}
	tr := peek[*trade.Trade](on.b, "trade")
	if pt.Hooks().HandLive() {
		t.Error("a hand-over is live with none posted")
	}
	tr.Hand().Rows = []botwire.BuyRow{{Item: 1, Count: 1}}
	if !pt.Hooks().HandLive() {
		t.Error("the party does not see the trade's hand-over rows")
	}
	if h.PostCraft(t0) {
		t.Error("a crafting hand-over was posted with no post armed and nothing kept aside")
	}

	noParty := placesRig(t, everyPlace(), namesAll(t, botclient.FeatureParty, botclient.FeaturePartyRooms)...)
	if h := peek[*trade.Trade](noParty.b, "trade").Hooks(); h.PartnerTaken != nil || h.Step != nil || h.Sent != nil || h.PostCraft != nil ||
		h.CraftHandStep != nil || h.CraftTakeStep != nil || h.CraftAsideStands != nil || h.CraftAsideDone != nil || h.TakesCraft != nil {
		t.Error("the trade's hooks of the fares are set with the party off")
	}

	noTrade := placesRig(t, everyPlace(), namesAll(t, botclient.FeatureTrade)...)
	if ph := peek[*party.Party](noTrade.b, "party").Hooks(); ph.Trading || ph.HandLive != nil {
		t.Error("the party's hooks of the trade are set with the trade off")
	}
}
