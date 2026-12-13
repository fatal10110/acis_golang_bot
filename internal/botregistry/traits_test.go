package botregistry

import (
	"errors"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestPartyCandidateHook: a hook's traits fill the candidate instead of the
// preset's name, and a persona without the party stays out of one whatever
// the hook says.
func TestPartyCandidateHook(t *testing.T) {
	hook := func(preset string) Traits {
		if preset == "cleric" {
			return Traits{SeatsHealer: true, PlaysSupport: true}
		}
		return Traits{}
	}
	c := partyCandidateOf(hook, "a", "cleric", botclient.Status{}, &partyLink{})
	if !c.SeatsHealer || !c.PlaysSupport || !c.PlaysParty || c.KeepersOnly || c.ReceivesByTargets {
		t.Errorf("cleric: %+v", c)
	}
	if c := partyCandidateOf(hook, "a", botparty.PresetSupport, botclient.Status{}, &partyLink{}); c.SeatsHealer || c.PlaysSupport {
		t.Error("the support name seats a healer past the hook")
	}
	if c := partyCandidateOf(hook, "a", "cleric", botclient.Status{PartyOff: true}, &partyLink{}); c.PlaysParty {
		t.Error("a persona without the party plays in one")
	}
}

// TestSupervisorPresetTraits: the panel's organizer reads Config.PresetTraits:
// a preset the hook seats as a healer is one a farmer forms a party with, and
// it leads no auto party itself.
func TestSupervisorPresetTraits(t *testing.T) {
	reg := openPanel(t, t.TempDir())
	for _, b := range []Bot{farmerBot("Farm"), {Name: "Heal", Class: ptr(10), Preset: "cleric"}} {
		b.Online = true
		if _, err := reg.NewBot(b); err != nil {
			t.Fatal(err)
		}
	}
	h := startSupervisor(t, reg, newClock(), 2, withParty, func(c *Config) {
		c.Party.Weights.Preset["cleric"] = 1
		c.PresetTraits = func(preset string) Traits {
			healer := preset == "cleric"
			return Traits{SeatsHealer: healer, PlaysSupport: healer}
		}
	})
	h.next(t)
	h.next(t)
	farm, heal := townBot("Farm", 0), townBot("Heal", 10)
	h.handOver(t, "hz1", farm)
	h.handOver(t, "hz2", heal)

	for _, pin := range []bool{false, true} {
		_, err := h.sup.FormParty(t.Context(), "hz2", []string{"hz1"}, pin)
		// Only a pin may be led by a bot of another role than Damage.
		if refused := errors.Is(err, ErrPartyRefused); refused == pin {
			t.Fatalf("FormParty led by the healer, pin %v: %v", pin, err)
		}
		if !pin {
			h.partyPass(t)
			wantHanded(t, "a pass", heal, "join Farm")
		}
	}
}
