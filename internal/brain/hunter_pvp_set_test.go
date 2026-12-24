package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/arena"
	"github.com/fatal10110/acis_golang_bot/internal/brain/duels"
	"github.com/fatal10110/acis_golang_bot/internal/brain/olympiad"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partypvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/playerhunting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/siege"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
)

// TestNewAcceptsTheHunterPvPSet: New builds the brain of the hunter at the PvP modes
// (botclient.HunterPvPPersona, part of #1164), as a session does (Session), with the town errands'
// shop and supply trip, the party and the six PvP features wired: the duels, the Olympiad, the
// party's PvP, the arena, the siege and the player hunting.
func TestNewAcceptsTheHunterPvPSet(t *testing.T) {
	cfg := botclient.BrainConfig{Persona: botclient.HunterPvPPersona()}
	if err := Supports(cfg.Persona); err != nil {
		t.Fatalf("Supports(hunter at the PvP modes) = %v, want nil", err)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
	if err != nil {
		t.Fatalf("New(hunter at the PvP modes) = %v, want nil", err)
	}
	if peek[*shop.Shop](b, "shop") == nil || peek[*supplytrip.SupplyTrip](b, "supplytrip") == nil {
		t.Error("the shop or the supply trip is not wired")
	}
	for place, wired := range map[string]bool{
		"party":         peek[*party.Party](b, "party") != nil,
		"duels":         peek[*duels.Duels](b, "duels") != nil,
		"olympiad":      peek[*olympiad.Olympiad](b, "olympiad") != nil,
		"partypvp":      peek[*partypvp.PartyPvP](b, "partypvp") != nil,
		"arena":         peek[*arena.Arena](b, "arena") != nil,
		"siege":         peek[*siege.Siege](b, "siege") != nil,
		"playerhunting": peek[*playerhunting.PlayerHunting](b, "playerhunting") != nil,
	} {
		if !wired {
			t.Errorf("the %s feature is not wired", place)
		}
	}
	if sb, err := Session(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg); err != nil || sb == nil {
		t.Errorf("Session(hunter at the PvP modes) = %v, %v, want a brain", sb, err)
	}
}
