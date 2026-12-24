package brain

import (
	"errors"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// TestNewAcceptsTheHunterSet: New builds the brain of the hunter's persona
// (botclient.HunterPersona, #1124), as a session does (Session), with spots'
// profile hook set to the brain's own reading of the bot (#1157: the hook the
// hand-offs left to the switch), and refuses a persona that names a feature
// the brain lacks (Supports says the same without building).
func TestNewAcceptsTheHunterSet(t *testing.T) {
	cfg := botclient.BrainConfig{Persona: botclient.HunterPersona()}
	if err := Supports(cfg.Persona); err != nil {
		t.Fatalf("Supports(hunter) = %v, want nil", err)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
	if err != nil {
		t.Fatalf("New(hunter) = %v, want nil", err)
	}
	if peek[*spots.Spots](b, "spots").Hooks().Profile == nil {
		t.Error("spots' Profile hook is not set")
	}
	if sb, err := Session(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg); err != nil || sb == nil {
		t.Errorf("Session(hunter) = %v, %v, want a brain", sb, err)
	}

	missing := botclient.Persona{Features: 1 << botclient.FeatureMarket}
	if err := Supports(missing); !errors.Is(err, ErrMissingFeature) {
		t.Errorf("Supports(missing) = %v, want ErrMissingFeature", err)
	}
	sb, err := Session(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), botclient.BrainConfig{Persona: missing})
	if !errors.Is(err, ErrMissingFeature) || sb != nil {
		t.Errorf("Session(missing) = %v, %v, want no brain and ErrMissingFeature", sb, err)
	}
}
