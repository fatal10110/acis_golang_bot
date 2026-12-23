package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/classchange"
	"github.com/fatal10110/acis_golang_bot/internal/brain/dyes"
	"github.com/fatal10110/acis_golang_bot/internal/brain/enchant"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/newbie"
	"github.com/fatal10110/acis_golang_bot/internal/brain/sevensigns"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/townhops"
	"github.com/fatal10110/acis_golang_bot/internal/brain/training"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// TestNewAcceptsTheHunterTownSet: New builds the brain of the hunter with the
// town errands (botclient.HunterTownPersona, #1161), as a session does
// (Session), with the shop, the supply trip and every errand's feature wired.
func TestNewAcceptsTheHunterTownSet(t *testing.T) {
	cfg := botclient.BrainConfig{Persona: botclient.HunterTownPersona()}
	if err := Supports(cfg.Persona); err != nil {
		t.Fatalf("Supports(hunter with the town errands) = %v, want nil", err)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
	if err != nil {
		t.Fatalf("New(hunter with the town errands) = %v, want nil", err)
	}
	if peek[*shop.Shop](b, "shop") == nil || peek[*supplytrip.SupplyTrip](b, "supplytrip") == nil {
		t.Error("the shop or the supply trip is not wired")
	}
	for place, wired := range map[string]bool{
		"classchange": peek[*classchange.ClassChange](b, "classchange") != nil,
		"training":    peek[*training.Training](b, "training") != nil,
		"gear":        peek[*gear.Gear](b, "gear") != nil,
		"multisell":   peek[*multisell.Multisell](b, "multisell") != nil,
		"dyes":        peek[*dyes.Dyes](b, "dyes") != nil,
		"warehouse":   peek[*warehouse.Warehouse](b, "warehouse") != nil,
		"enchant":     peek[*enchant.Enchant](b, "enchant") != nil,
		"newbie":      peek[*newbie.Newbie](b, "newbie") != nil,
		"sevensigns":  peek[*sevensigns.SevenSigns](b, "sevensigns") != nil,
		"townhops":    peek[*townhops.TownHops](b, "townhops") != nil,
	} {
		if !wired {
			t.Errorf("the %s feature is not wired", place)
		}
	}
	if sb, err := Session(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg); err != nil || sb == nil {
		t.Errorf("Session(hunter with the town errands) = %v, %v, want a brain", sb, err)
	}
}
