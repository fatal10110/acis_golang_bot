package brain

import (
	"fmt"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestEverySetNamesLoot holds #1421: the ground-pile line is a call of the loot
// feature (feature_loot.go), and every set names loot, because every persona
// is composed from the hunting part, which holds it. So the new brain writes
// the line at every decision of every set, as the present one does. The
// presets of cmd/bots start from these personas (DefaultPersona, the hunter
// and the town personas) and are held there by TestPresetsNameLoot in cmd/bots.
func TestEverySetNamesLoot(t *testing.T) {
	personas := map[string]botclient.Persona{
		"default":         botclient.DefaultPersona(),
		"hunting part":    botclient.ComposePersona(botclient.HuntingPart),
		"hunter":          botclient.HunterPersona(),
		"hunter supplies": botclient.HunterSuppliesPersona(),
		"hunter town":     botclient.HunterTownPersona(),
		"hunter party":    botclient.HunterPartyPersona(),
		"town":            botclient.TownPersona(),
		"workshop":        botclient.WorkshopPersona(),
		"crafter":         botclient.CrafterPersona(),
	}
	for i, part := range botclient.DefaultParts {
		personas[fmt.Sprintf("hunting part and default part %d", i)] = botclient.ComposePersona(botclient.HuntingPart, part)
	}
	for name, p := range personas {
		if !p.Features.Has(botclient.FeatureLoot) {
			t.Errorf("the %s persona does not name loot", name)
		}
	}
}

// TestGroundLogCallOfTheHunter: a brain of the hunter set, which names loot,
// is supplied the call that writes the ground-pile line.
func TestGroundLogCallOfTheHunter(t *testing.T) {
	cfg := botclient.BrainConfig{Persona: botclient.HunterPersona()}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.rules.calls["groundLogTick"]; !ok {
		t.Error("the hunter's brain is supplied no call groundLogTick")
	}
}
