package main

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestHunterSuppliesPresetBrain: the hunter-supplies BrainConfig holds the
// hunter's features, the shop and the supply trip, and no other (#1160); it
// needs the datapack, farms the spots on the navigation, gets the travel map
// the shop reads its merchants from, and names no brain of its own: the new
// brain is reached by -brain new.
func TestHunterSuppliesPresetBrain(t *testing.T) {
	want := botclient.HunterPersona().Features | 1<<botclient.FeatureShop | 1<<botclient.FeatureSupplyTrip
	p, ok := findPreset(presetHunterSupplies)
	if !ok {
		t.Fatal("no hunter-supplies preset")
	}
	spots, travel := botclient.NewSpotRegistry(nil, 1), &botclient.TravelMap{}
	cfg := p.brain(shared{spots: spots, travel: travel, claims: botclient.NewPartyClaims()})
	if got := cfg.Persona.Features; got != want {
		for f := botclient.FeatureDeath; f <= botclient.FeaturePlayerHunting; f++ {
			if got.Has(f) != want.Has(f) {
				t.Errorf("feature %v: has %v, want %v", f, got.Has(f), want.Has(f))
			}
		}
		t.Fatalf("features %b, want %b", got, want)
	}
	if cfg.Spots != spots || cfg.Travel != travel || cfg.Stores != nil || cfg.Persona.ClanMember || cfg.Persona.Project.Enabled || *cfg.SeatsHealer {
		t.Fatalf("hunter-supplies brain: spots %p, travel %p, stores %p, member %v, project %v, healer %v; want the spot registry and the travel map alone",
			cfg.Spots, cfg.Travel, cfg.Stores, cfg.Persona.ClanMember, cfg.Persona.Project.Enabled, *cfg.SeatsHealer)
	}
	if p.brainName != "" {
		t.Errorf("hunter-supplies names the brain %q", p.brainName)
	}
	if err := validatePersona(presetHunterSupplies, ""); err == nil {
		t.Fatal("hunter-supplies accepted without -datapack")
	}
}

// TestHunterSuppliesPartyWeight: the hunter-supplies preset weighs 0 by
// default and -party-weights knows its name (#1160); what keeps it out of
// bot parties at any weight is its persona, which has no party feature.
func TestHunterSuppliesPartyWeight(t *testing.T) {
	c := &botparty.Candidate{Preset: botparty.PresetHunterSupplies}
	if botparty.PresetHunterSupplies != presetHunterSupplies {
		t.Fatalf("botparty names the preset %q, the catalog %q", botparty.PresetHunterSupplies, presetHunterSupplies)
	}
	if got := botparty.DefaultWeights().Of(c); got != 0 {
		t.Fatalf("default weight %v, want 0", got)
	}
	w, err := botparty.ParseWeights("farmer=1 hunter-supplies=2")
	if err != nil || w.Of(c) != 2 || w.String() != "farmer=1 hunter-supplies=2" {
		t.Fatalf("parsed %q, weight %v, %v", w.String(), w.Of(c), err)
	}
	if botclient.HunterSuppliesPersona().Features.Has(botclient.FeatureParty) {
		t.Fatal("hunter-supplies has the party feature")
	}
}
