package brain

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/store"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/workshop"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// presetPersonas are the personas of the seven presets of the catalog (#1165), by preset name.
// The farmer's, the merchant's and the pvp preset's are cmd/bots/persona.go's (damagePersona,
// merchantPersona, pvpPersona), whose edits are copied here because internal/brain cannot import
// cmd/bots; cmd/bots/brain_flag_test.go TestNewBrainPlaysTheHunter builds the catalog's own and
// asks the same of them. The other four are botclient's constructors.
func presetPersonas() map[string]botclient.Persona {
	damage := func() botclient.Persona {
		p := botclient.DefaultPersona()
		p.Role = botclient.RoleDamage
		p.Loot.Ground = botclient.GroundAny
		return p
	}
	merchant := damage()
	merchant.Valuables = botclient.DefaultValuablePolicy()
	merchant.Store.SessionMin, merchant.Store.SessionMax = 15*time.Minute, 30*time.Minute
	pvp := damage()
	pvp.PvP = botclient.PvPPolicy{
		FightFlagged: true, Duels: true, Hunt: true, Arenas: true, FightWar: true, Siege: true, SupportFlagged: true,
		GearWeight: charmodel.PvPWeight, CureStock: 5, CPStock: 10, KeepCPPotions: true,
	}
	return map[string]botclient.Persona{
		"farmer":   damage(),
		"support":  botclient.DefaultPersona(),
		"town":     botclient.TownPersona(),
		"merchant": merchant,
		"crafter":  botclient.CrafterPersona(),
		"workshop": botclient.WorkshopPersona(),
		"pvp":      pvp,
	}
}

// TestNewAcceptsEachPreset: the new brain takes every one of the seven presets of the catalog
// (#1165): Supports names no missing feature, New builds the brain and Session, which a bot's
// session calls, builds one too. It changes no preset's default brain (cmd/bots TestBrainChoice).
func TestNewAcceptsEachPreset(t *testing.T) {
	for name, persona := range presetPersonas() {
		t.Run(name, func(t *testing.T) {
			cfg := botclient.BrainConfig{Persona: persona}
			if err := Supports(cfg.Persona); err != nil {
				t.Fatalf("Supports = %v, want nil", err)
			}
			w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
			b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
			if err != nil || b == nil {
				t.Fatalf("New = %v, %v, want a brain", b, err)
			}
			if sb, err := Session(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg); err != nil || sb == nil {
				t.Errorf("Session = %v, %v, want a brain", sb, err)
			}
		})
	}
}

// TestNewAcceptsTheWholeFeatureList: a persona that names no feature set names every one, as
// the default persona and the presets built on it do, and the new brain takes it.
func TestNewAcceptsTheWholeFeatureList(t *testing.T) {
	if err := Supports(botclient.Persona{}); err != nil {
		t.Fatalf("Supports(every feature) = %v, want nil: the table lacks a feature", err)
	}
}

// TestPresetsWireTheirOwnFeatures: the features that tell the presets apart are wired for them:
// the merchant's valuables and store, the workshop's workshop, and the store the two share.
func TestPresetsWireTheirOwnFeatures(t *testing.T) {
	personas := presetPersonas()
	for _, tt := range []struct {
		preset string
		wired  func(*Brain) bool
	}{
		{"merchant", func(b *Brain) bool {
			return peek[*valuables.Valuables](b, "valuables") != nil && peek[*store.Store](b, "store") != nil
		}},
		{"workshop", func(b *Brain) bool {
			return peek[*workshop.Workshop](b, "workshop") != nil && peek[*store.Store](b, "store") != nil
		}},
	} {
		t.Run(tt.preset, func(t *testing.T) {
			w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
			b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), botclient.BrainConfig{Persona: personas[tt.preset]})
			if err != nil {
				t.Fatalf("New = %v, want nil", err)
			}
			if !tt.wired(b) {
				t.Error("a feature of the preset is not wired")
			}
		})
	}
}
