package main

import (
	"io"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestParseWorkshopsFlag: -workshops takes 0 to -bots less -support
// accounts, needs -datapack, and goes beside any -persona.
func TestParseWorkshopsFlag(t *testing.T) {
	base := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "4", "-datapack", "dp"}
	tests := []struct {
		name    string
		args    []string
		want    int
		wantErr string
	}{
		{"none", base, 0, ""},
		{"beside farmers", append(base, "-workshops", "2"), 2, ""},
		{"beside farmers and support", append(base, "-support", "2", "-workshops", "2"), 2, ""},
		{"beside merchants", append(base, "-persona", "merchant", "-workshops", "1"), 1, ""},
		{"every bot", append(base, "-workshops", "4"), 4, ""},
		{"past the bots", append(base, "-workshops", "5"), 0, "-workshops 5"},
		{"past the bots with support", append(base, "-support", "2", "-workshops", "3"), 0, "-workshops 3"},
		{"negative", append(base, "-workshops", "-1"), 0, "-workshops -1"},
		{"without datapack", []string{"-secret-file", "s", "-prefix", "hz", "-bots", "4", "-workshops", "1"}, 0, "needs -datapack"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, err := parseSwarmFlags(tt.args, io.Discard)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || o.workshops != tt.want {
				t.Fatalf("workshops = %d, %v, want %d", o.workshops, err, tt.want)
			}
		})
	}
}

// TestAccountSplit: the -persona bots take the first accounts, the
// -support bots the next, the -workshops bots the last.
func TestAccountSplit(t *testing.T) {
	tests := []struct {
		n, support, workshops int
		split, wsSplit        int
	}{
		{5, 0, 0, 5, 5},
		{5, 2, 0, 3, 5},
		{5, 0, 2, 3, 3},
		{5, 1, 2, 2, 3},
		{5, 0, 5, 0, 0},
	}
	for _, tt := range tests {
		if split, ws := accountSplit(tt.n, tt.support, tt.workshops); split != tt.split || ws != tt.wsSplit {
			t.Errorf("accountSplit(%d, %d, %d) = %d, %d, want %d, %d", tt.n, tt.support, tt.workshops, split, ws, tt.split, tt.wsSplit)
		}
	}
}

// TestWorkshopPresetBrain: the workshop preset is a Dwarven Fighter
// farming with the datapack, outside clans and bot parties, with valuables
// and merchant stores off and its town spells on; its store sessions open
// on the shared store registry, its sell stores under -workshop-budget.
func TestWorkshopPresetBrain(t *testing.T) {
	p, ok := findPreset(presetWorkshop)
	if !ok {
		t.Fatal("workshop not in the catalog")
	}
	if p.class == nil || *p.class != botclient.DwarvenFighter || !p.datapack || !p.has(farms) || !p.has(walks) || p.has(inviters) || p.has(clanMember) || p.has(store) {
		t.Fatalf("workshop preset %+v: want a Dwarven Fighter farming with the datapack, no clan, no merchant store", p)
	}
	if err := validatePersona(presetWorkshop, ""); err == nil {
		t.Fatal("-persona workshop without -datapack: want an error")
	}
	sh := shared{claims: botclient.NewPartyClaims(), clanInviters: []string{"Alden"}, stores: botclient.NewStoreRegistry(nil, nil, 2, 0), storeBudget: 70000, workshopBudget: 1234}
	cfg := p.brain(sh)
	got := cfg.Persona
	if got.JoinClan != nil || got.Valuables.Enabled || got.Workshop.TownMax <= 0 || got.Role != botclient.RoleCrafter {
		t.Fatalf("persona: join %v valuables %v workshop %+v role %d, want a clanless Crafter with town spells", got.JoinClan != nil, got.Valuables.Enabled, got.Workshop, got.Role)
	}
	if cfg.Stores != sh.stores || cfg.Ads != nil || cfg.Market != sh.stores {
		t.Fatalf("stores %v ads %v market %v: want the shared registry as stores and market board, no ads", cfg.Stores, cfg.Ads, cfg.Market)
	}
	if got.Store.Budget != 0 || got.Workshop.Budget != 1234 {
		t.Fatalf("store budget %d workshop budget %d, want no loot store and -workshop-budget 1234", got.Store.Budget, got.Workshop.Budget)
	}
	if cfg := p.brain(shared{claims: botclient.NewPartyClaims()}); cfg.Persona.Workshop.Budget != defaultWorkshopBudget || cfg.Stores != nil {
		t.Fatalf("without a flag or registry: workshop budget %d stores %v, want the persona's %d and none", cfg.Persona.Workshop.Budget, cfg.Stores, defaultWorkshopBudget)
	}
}

// TestParseWorkshopBudgetFlag: -workshop-budget defaults to D57's 5000000,
// takes 1 or more, and applies only beside a workshop bot.
func TestParseWorkshopBudgetFlag(t *testing.T) {
	base := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "4", "-datapack", "dp"}
	tests := []struct {
		name    string
		args    []string
		want    int64
		wantErr string
	}{
		{"default", append(base, "-workshops", "1"), 5000000, ""},
		{"with -workshops", append(base, "-workshops", "1", "-workshop-budget", "700000"), 700000, ""},
		{"with -persona workshop", append(base, "-persona", "workshop", "-workshop-budget", "700000"), 700000, ""},
		{"zero", append(base, "-workshops", "1", "-workshop-budget", "0"), 0, "-workshop-budget 0"},
		{"no workshop", append(base, "-workshop-budget", "700000"), 0, "-workshop-budget applies to -persona workshop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, err := parseSwarmFlags(tt.args, io.Discard)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || o.store.workshopBudget != tt.want {
				t.Fatalf("workshop budget = %d, %v, want %d", o.store.workshopBudget, err, tt.want)
			}
		})
	}
}
