package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestSpecRestWiredToWater holds the rest row to the walker's water fact
// (#1678): a bot hurt past its sit level sits down ashore and takes no rest in
// a water zone.
func TestSpecRestWiredToWater(t *testing.T) {
	for _, tc := range []struct {
		name  string
		water []nav.WaterBox
		rule  string
	}{
		{name: "ashore", rule: "rest"},
		{name: "in water", water: []nav.WaterBox{{X1: -100, Y1: -100, X2: 100, Y2: 100, MinZ: -100, MaxZ: 100}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cfg botclient.BrainConfig
			cfg.Persona.Role = botclient.RoleDamage
			cfg.Persona.SitHP, cfg.Persona.StandHP = 40, 90
			cfg.Persona.Features = 1 << botclient.FeatureRest
			cfg.Nav = &botclient.Nav{Water: nav.NewWater(tc.water)}
			var table []featureEntry
			for _, e := range features() {
				if e.place == "rest" {
					table = append(table, e)
				}
			}
			w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
			w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP, w.Self.Level, w.Self.ClassID = 30, 100, 100, 100, 20, 10
			b := newBrain(w, botclient.NewEvents(8), newRecorder(), newFakeClock(t0), cfg, layered(table))
			b.publishBuild()
			if name, a := b.decide(t0); name != tc.rule {
				t.Errorf("rule %q (%v), want %q", name, a.Kind(), tc.rule)
			}
		})
	}
}
