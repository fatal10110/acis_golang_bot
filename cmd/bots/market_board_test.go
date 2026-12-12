package main

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestUIMarketBoard: `bots ui` builds the store registry, and every preset
// it runs gets it as the market board (docs/crafter-market.md section 6);
// only the store presets and the workshop open stores on it.
func TestUIMarketBoard(t *testing.T) {
	u := uiRunner{shared: shared{stores: botclient.NewStoreRegistry(nil, nil, 5, 150), travel: &botclient.TravelMap{}}}
	for _, p := range presets {
		cfg := u.brain(p, botregistry.Run{Account: "hz1", Preset: p.name})
		if cfg.Market != u.shared.stores {
			t.Errorf("%s: market board %p, want the shared %p", p.name, cfg.Market, u.shared.stores)
		}
		if got, want := cfg.Stores != nil, p.has(store) || p.name == presetWorkshop; got != want {
			t.Errorf("%s: store registry set %v, want %v (opens stores)", p.name, got, want)
		}
	}
	u.shared.stores = nil
	if cfg := u.brain(presets[0], botregistry.Run{Account: "hz1", Preset: presets[0].name}); cfg.Market != nil {
		t.Errorf("market board %p without a store registry, want none", cfg.Market)
	}
}
