package main

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestHunterTownPresetBrain: the hunter-town BrainConfig holds the features of
// the hunter with the supplies and the town errands (#1161), and no clan, store,
// project or healer seat; it needs the datapack, farms the spots on the
// navigation, gets the travel map its errands read their NPCs from, and names no
// brain of its own: the new brain is reached by -brain new.
func TestHunterTownPresetBrain(t *testing.T) {
	want := botclient.HunterTownPersona().Features
	if want&^botclient.HunterSuppliesPersona().Features == 0 {
		t.Fatal("hunter-town holds no feature beside hunter-supplies")
	}
	p, ok := findPreset(presetHunterTown)
	if !ok {
		t.Fatal("no hunter-town preset")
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
		t.Fatalf("hunter-town brain: spots %p, travel %p, stores %p, member %v, project %v, healer %v; want the spot registry and the travel map alone",
			cfg.Spots, cfg.Travel, cfg.Stores, cfg.Persona.ClanMember, cfg.Persona.Project.Enabled, *cfg.SeatsHealer)
	}
	if len(cfg.Persona.SevenSigns.Members) != 0 || cfg.Persona.Town.HopMax != 0 {
		t.Errorf("hunter-town sets Seven Signs members %v and town hops %+v: both need a policy no flag gives it", cfg.Persona.SevenSigns.Members, cfg.Persona.Town)
	}
	if p.brainName != "" {
		t.Errorf("hunter-town names the brain %q", p.brainName)
	}
	if err := validatePersona(presetHunterTown, ""); err == nil {
		t.Fatal("hunter-town accepted without -datapack")
	}
}

// TestHunterTownPartyWeight: the hunter-town preset weighs 0 by default and
// -party-weights knows its name (#1161); what keeps it out of bot parties at
// any weight is its persona, which has no party feature.
func TestHunterTownPartyWeight(t *testing.T) {
	c := &botparty.Candidate{Preset: botparty.PresetHunterTown}
	if botparty.PresetHunterTown != presetHunterTown {
		t.Fatalf("botparty names the preset %q, the catalog %q", botparty.PresetHunterTown, presetHunterTown)
	}
	if got := botparty.DefaultWeights().Of(c); got != 0 {
		t.Fatalf("default weight %v, want 0", got)
	}
	w, err := botparty.ParseWeights("farmer=1 hunter-town=2")
	if err != nil || w.Of(c) != 2 || w.String() != "farmer=1 hunter-town=2" {
		t.Fatalf("parsed %q, weight %v, %v", w.String(), w.Of(c), err)
	}
	if botclient.HunterTownPersona().Features.Has(botclient.FeatureParty) {
		t.Fatal("hunter-town has the party feature")
	}
}
