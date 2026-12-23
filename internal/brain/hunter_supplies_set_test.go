package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
)

// TestNewAcceptsTheHunterSuppliesSet: New builds the brain of the hunter with
// supplies (botclient.HunterSuppliesPersona, #1160), as a session does
// (Session), with the shop and the supply trip wired.
func TestNewAcceptsTheHunterSuppliesSet(t *testing.T) {
	cfg := botclient.BrainConfig{Persona: botclient.HunterSuppliesPersona()}
	if err := Supports(cfg.Persona); err != nil {
		t.Fatalf("Supports(hunter with supplies) = %v, want nil", err)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
	if err != nil {
		t.Fatalf("New(hunter with supplies) = %v, want nil", err)
	}
	if peek[*shop.Shop](b, "shop") == nil || peek[*supplytrip.SupplyTrip](b, "supplytrip") == nil {
		t.Error("the shop or the supply trip is not wired")
	}
	if sb, err := Session(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg); err != nil || sb == nil {
		t.Errorf("Session(hunter with supplies) = %v, %v, want a brain", sb, err)
	}
}
