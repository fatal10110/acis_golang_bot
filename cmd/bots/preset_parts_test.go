package main

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPresetPartNames: has tells parts apart by name, so no two share one.
func TestPresetPartNames(t *testing.T) {
	seen := map[string]bool{}
	for _, x := range []part{farms, store, walks, inviters, clanMember, projects, workshopStore, sevenSigns} {
		if seen[x.name] {
			t.Errorf("two parts named %q", x.name)
		}
		seen[x.name] = true
	}
}

// TestPresetBrainIgnoresTheName: what a preset's brain gets comes from its
// parts, so a preset under another name gets the same store registry, workshop
// budget and Seven Signs member mode.
func TestPresetBrainIgnoresTheName(t *testing.T) {
	sh := shared{
		claims:         botclient.NewPartyClaims(),
		stores:         botclient.NewStoreRegistry(nil, nil, 5, 150),
		workshopBudget: 1234,
		sevenSigns:     botclient.SevenSignsPolicy{Members: []string{"Alden"}, MaxMembers: 1},
	}
	for _, p := range presets {
		renamed := p
		renamed.name = "renamed"
		want, got := p.brain(sh), renamed.brain(sh)
		if got.Stores != want.Stores {
			t.Errorf("%s renamed: store registry %p, want %p", p.name, got.Stores, want.Stores)
		}
		if got.Persona.Workshop.Budget != want.Persona.Workshop.Budget {
			t.Errorf("%s renamed: workshop budget %d, want %d", p.name, got.Persona.Workshop.Budget, want.Persona.Workshop.Budget)
		}
		if !reflect.DeepEqual(got.Persona.SevenSigns, want.Persona.SevenSigns) {
			t.Errorf("%s renamed: seven signs %+v, want %+v", p.name, got.Persona.SevenSigns, want.Persona.SevenSigns)
		}
	}
}
