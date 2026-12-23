package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partyrooms"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
)

// TestNewAcceptsTheHunterPartySet: New builds the brain of the hunter in a party
// (botclient.HunterPartyPersona, #1162), as a session does (Session), with the town
// errands' shop and supply trip and the party's three features wired.
func TestNewAcceptsTheHunterPartySet(t *testing.T) {
	cfg := botclient.BrainConfig{Persona: botclient.HunterPartyPersona()}
	if err := Supports(cfg.Persona); err != nil {
		t.Fatalf("Supports(hunter in a party) = %v, want nil", err)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
	if err != nil {
		t.Fatalf("New(hunter in a party) = %v, want nil", err)
	}
	if peek[*shop.Shop](b, "shop") == nil || peek[*supplytrip.SupplyTrip](b, "supplytrip") == nil {
		t.Error("the shop or the supply trip is not wired")
	}
	for place, wired := range map[string]bool{
		"party":       peek[*party.Party](b, "party") != nil,
		"partyrooms":  peek[*partyrooms.Rooms](b, "partyrooms") != nil,
		"partybuffer": peek[*partybuffer.PartyBuffer](b, "partybuffer") != nil,
	} {
		if !wired {
			t.Errorf("the %s feature is not wired", place)
		}
	}
	if sb, err := Session(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg); err != nil || sb == nil {
		t.Errorf("Session(hunter in a party) = %v, %v, want a brain", sb, err)
	}
}
