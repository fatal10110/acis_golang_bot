package botregistry

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestSupervisorPartyWeights: party_weights botparty.ParseWeights refuses
// are refused; under the default weights a workshop is in the free pool
// unless its preset calls it back, a support leads no auto party and a
// workshop leads one, its lead under finders keepers (#1008); weighted to 0
// the workshop leaves the free pool and its party breaks as leader
// ineligible.
func TestSupervisorPartyWeights(t *testing.T) {
	h, runs, f := partyRig(t, farmerBot("Farm"), supportBot("Heal"),
		Bot{Name: "Ws", Class: ptr(botclient.DwarvenFighter.ID), Preset: botparty.PresetWorkshop})
	ctx := t.Context()
	for _, w := range []string{"", "wizard=1", "farmer=101"} {
		if err := h.sup.SetSettings(ctx, Settings{PartyWeights: new(w)}); !errors.Is(err, ErrSetting) {
			t.Errorf("SetSettings(weights %q) = %v, want ErrSetting", w, err)
		}
	}
	if p := h.policy(t); p.Weights.String() != botparty.DefaultWeights().String() {
		t.Fatalf("policy weights %v after refusals, want the defaults", p.Weights)
	}
	free := func() []string {
		t.Helper()
		ps, err := h.sup.Parties(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, b := range ps.Free {
			out = append(out, b.Account)
		}
		return out
	}
	if got := free(); !slices.Contains(got, "hz3") {
		t.Fatalf("free %v, want the workshop hz3", got)
	}
	f["hz3"].set(func(s *botclient.Status) { s.PartyCall = "town spell" })
	if got := free(); slices.Contains(got, "hz3") {
		t.Fatalf("free %v, want no workshop in its town spell", got)
	}
	if _, err := h.sup.FormParty(ctx, "hz3", []string{"hz2"}, false); !errors.Is(err, ErrPartyRefused) || !strings.Contains(err.Error(), "called back") {
		t.Fatalf("an auto party of a workshop in its town spell: %v", err)
	}
	f["hz3"].set(func(s *botclient.Status) { s.PartyCall = "" })

	if _, err := h.sup.FormParty(ctx, "hz2", []string{"hz1"}, false); !errors.Is(err, ErrPartyRefused) || !strings.Contains(err.Error(), "no Damage bot") {
		t.Fatalf("an auto party a support leads: %v", err)
	}
	if _, err := h.sup.FormParty(ctx, "hz3", []string{"hz2"}, false); err != nil {
		t.Fatalf("an auto party a workshop leads: %v", err)
	}
	h.partyPass(t)
	wantHanded(t, "first pass", f["hz2"], "join Ws")
	f["hz2"].answer(nil, "join Ws")
	h.partyPass(t)
	wantHanded(t, "second pass", f["hz3"], "lead Heal")
	f["hz3"].mu.Lock()
	keepers := f["hz3"].cmds[0].Keepers
	f["hz3"].mu.Unlock()
	if !keepers {
		t.Fatal("the workshop's lead without Keepers, want finders keepers")
	}
	f["hz3"].answer(nil, "lead Heal")

	if err := h.sup.SetSettings(ctx, Settings{PartyWeights: new(" Farmer=1, support=1 ")}); err != nil {
		t.Fatal(err)
	}
	if p := h.policy(t); p.Weights.String() != "farmer=1 support=1" {
		t.Fatalf("policy weights %v, want farmer=1 support=1", p.Weights)
	}
	h.partyPass(t)
	wantHanded(t, "weighted to 0", f["hz3"], "lead Heal", "unparty")
	if got := free(); slices.Contains(got, "hz3") {
		t.Fatalf("free %v, want no workshop weighted to 0", got)
	}
	if got := settingNamed(t, "party_weights").Value(h.reg.Settings()); got != "farmer=1 support=1" {
		t.Errorf("saved weights %v, want farmer=1 support=1", got)
	}
	h.stop(t, runs...)
}
