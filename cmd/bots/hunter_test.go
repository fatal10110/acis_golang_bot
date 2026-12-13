package main

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestHunterPresetBrain: the hunter's BrainConfig holds the hunting core's
// features and no other (#1124), after the fixed tail every preset gets; it
// needs the datapack, farms the spots on the navigation and has no option of
// another feature.
func TestHunterPresetBrain(t *testing.T) {
	core := []botclient.Feature{
		botclient.FeatureDeath, botclient.FeaturePrompts, botclient.FeaturePanelOrders, botclient.FeatureCombat,
		botclient.FeaturePvPGuards, botclient.FeatureSpoil, botclient.FeatureCorpseCasts, botclient.FeatureServitor,
		botclient.FeatureChat, botclient.FeatureShots, botclient.FeatureLoot, botclient.FeatureDeathPenalty,
		botclient.FeatureRest, botclient.FeatureBuffs, botclient.FeatureGatekeeperTrip, botclient.FeatureSpots,
		botclient.FeatureFarming, botclient.FeatureGoal, botclient.FeatureIdle,
	}
	var want botclient.FeatureSet
	for _, f := range core {
		want |= 1 << f
	}
	p, ok := findPreset("hunter")
	if !ok {
		t.Fatal("no hunter preset")
	}
	spots := botclient.NewSpotRegistry(nil, 1)
	cfg := p.brain(shared{spots: spots, travel: &botclient.TravelMap{}, claims: botclient.NewPartyClaims()})
	if got := cfg.Persona.Features; got != want {
		for f := botclient.FeatureDeath; f <= botclient.FeaturePlayerHunting; f++ {
			if got.Has(f) != want.Has(f) {
				t.Errorf("feature %v: has %v, want %v", f, got.Has(f), want.Has(f))
			}
		}
		t.Fatalf("features %b, want %b", got, want)
	}
	if cfg.Spots != spots || cfg.Stores != nil || cfg.Persona.ClanMember || cfg.Persona.Project.Enabled || *cfg.SeatsHealer {
		t.Fatalf("hunter brain: spots %p, stores %p, member %v, project %v, healer %v; want the spot registry alone",
			cfg.Spots, cfg.Stores, cfg.Persona.ClanMember, cfg.Persona.Project.Enabled, *cfg.SeatsHealer)
	}
	if err := validatePersona("hunter", ""); err == nil {
		t.Fatal("hunter accepted without -datapack")
	}
}

// TestHunterPartyWeight: the hunter weighs 0 by default and -party-weights
// knows its name (#1124); what keeps it out of bot parties at any weight is
// its persona, which has no party feature.
func TestHunterPartyWeight(t *testing.T) {
	c := &botparty.Candidate{Preset: "hunter"}
	if got := botparty.DefaultWeights().Of(c); got != 0 {
		t.Fatalf("default weight %v, want 0", got)
	}
	w, err := botparty.ParseWeights("farmer=1 hunter=2")
	if err != nil || w.Of(c) != 2 || w.String() != "farmer=1 hunter=2" {
		t.Fatalf("parsed %q, weight %v, %v", w.String(), w.Of(c), err)
	}
	if botclient.HunterPersona().Features.Has(botclient.FeatureParty) {
		t.Fatal("hunter has the party feature")
	}
}
