package main

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestHunterMarketPresetBrain: the hunter-market BrainConfig holds the features of the hunter in
// a party and the market and the trade (#1163), and no clan, store, project or healer seat; it
// needs the datapack, farms the spots on the navigation, gets the travel map its errands read
// their NPCs from and the run's party claims, and names no brain of its own: the new brain is
// reached by -brain new. Its market board is the run's store registry, which a run without
// -workshops has none of.
func TestHunterMarketPresetBrain(t *testing.T) {
	want := botclient.HunterMarketPersona().Features
	if want&^botclient.HunterPartyPersona().Features == 0 {
		t.Fatal("hunter-market holds no feature beside hunter-party")
	}
	p, ok := findPreset(presetHunterMarket)
	if !ok {
		t.Fatal("no hunter-market preset")
	}
	spots, travel, claims := botclient.NewSpotRegistry(nil, 1), &botclient.TravelMap{}, botclient.NewPartyClaims()
	cfg := p.brain(shared{spots: spots, travel: travel, claims: claims})
	if got := cfg.Persona.Features; got != want {
		for f := botclient.FeatureDeath; f <= botclient.FeaturePlayerHunting; f++ {
			if got.Has(f) != want.Has(f) {
				t.Errorf("feature %v: has %v, want %v", f, got.Has(f), want.Has(f))
			}
		}
		t.Fatalf("features %b, want %b", got, want)
	}
	if cfg.Spots != spots || cfg.Travel != travel || cfg.PartyClaims != claims || cfg.Stores != nil || cfg.Persona.ClanMember || cfg.Persona.Project.Enabled || *cfg.SeatsHealer {
		t.Fatalf("hunter-market brain: spots %p, travel %p, claims %p, stores %p, member %v, project %v, healer %v; want the spot registry, the travel map and the claims alone",
			cfg.Spots, cfg.Travel, cfg.PartyClaims, cfg.Stores, cfg.Persona.ClanMember, cfg.Persona.Project.Enabled, *cfg.SeatsHealer)
	}
	if p.brainName != "" {
		t.Errorf("hunter-market names the brain %q", p.brainName)
	}
	if err := validatePersona(presetHunterMarket, ""); err == nil {
		t.Fatal("hunter-market accepted without -datapack")
	}
}

// TestHunterMarketPartyWeight: the hunter-market preset weighs 0 by default (no default changes,
// #1163) and -party-weights knows its name; what puts it in bot parties is a weight above 0,
// which its persona's party feature allows.
func TestHunterMarketPartyWeight(t *testing.T) {
	c := &botparty.Candidate{Preset: botparty.PresetHunterMarket}
	if botparty.PresetHunterMarket != presetHunterMarket {
		t.Fatalf("botparty names the preset %q, the catalog %q", botparty.PresetHunterMarket, presetHunterMarket)
	}
	if got := botparty.DefaultWeights().Of(c); got != 0 {
		t.Fatalf("default weight %v, want 0", got)
	}
	w, err := botparty.ParseWeights("farmer=1 hunter-market=2")
	if err != nil || w.Of(c) != 2 || w.String() != "farmer=1 hunter-market=2" {
		t.Fatalf("parsed %q, weight %v, %v", w.String(), w.Of(c), err)
	}
	if !botclient.HunterMarketPersona().Features.Has(botclient.FeatureParty) {
		t.Fatal("hunter-market has no party feature")
	}
}
