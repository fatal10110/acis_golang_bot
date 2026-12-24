package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partyrooms"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
)

// TestNewAcceptsTheHunterMarketSet: New builds the brain of the hunter at the market
// (botclient.HunterMarketPersona, #1163), as a session does (Session), with the town errands'
// shop and supply trip, the party's three features, and the market and the trade wired, with no
// market board, ground claims or party claims: what a run of the preset without -workshops
// gives it.
func TestNewAcceptsTheHunterMarketSet(t *testing.T) {
	cfg := botclient.BrainConfig{Persona: botclient.HunterMarketPersona()}
	if err := Supports(cfg.Persona); err != nil {
		t.Fatalf("Supports(hunter at the market) = %v, want nil", err)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
	if err != nil {
		t.Fatalf("New(hunter at the market) = %v, want nil", err)
	}
	if peek[*shop.Shop](b, "shop") == nil || peek[*supplytrip.SupplyTrip](b, "supplytrip") == nil {
		t.Error("the shop or the supply trip is not wired")
	}
	for place, wired := range map[string]bool{
		"party":       peek[*party.Party](b, "party") != nil,
		"partyrooms":  peek[*partyrooms.Rooms](b, "partyrooms") != nil,
		"partybuffer": peek[*partybuffer.PartyBuffer](b, "partybuffer") != nil,
		"market":      peek[*market.Market](b, "market") != nil,
		"trade":       peek[*trade.Trade](b, "trade") != nil,
	} {
		if !wired {
			t.Errorf("the %s feature is not wired", place)
		}
	}
	if h := peek[*trade.Trade](b, "trade").Hooks(); h.PartnerTaken == nil || h.PostCraft == nil {
		t.Error("the trade's hooks of the party's fares are not set: the party and the trade are both on")
	}
	if ph := peek[*party.Party](b, "party").Hooks(); !ph.Trading || ph.HandLive == nil {
		t.Error("the party's hooks of the trade are not set")
	}
	if sb, err := Session(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg); err != nil || sb == nil {
		t.Errorf("Session(hunter at the market) = %v, %v, want a brain", sb, err)
	}
}
