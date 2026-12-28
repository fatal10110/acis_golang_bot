package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// TestBrainFlag checks -brain on swarm and ui: empty by default (each
// preset's own), present and new accepted, anything else refused, and the new
// brain refused at start for a preset it cannot play (#1157: a bot is not to
// log in only to be refused).
func TestBrainFlag(t *testing.T) {
	withLackingPreset(t)
	swarm := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "3"}
	ui := []string{"-secret-file", "s"}
	for _, tt := range []struct {
		name    string
		args    []string
		want    string
		wantErr string
	}{
		{"default is the preset's own", nil, "", ""},
		{"present", []string{"-brain", "present"}, "present", ""},
		{"unknown", []string{"-brain", "newest"}, "", `-brain "newest": want present or new`},
		{"new for a preset the new brain lacks features of", []string{"-persona", presetLacking, "-brain", "new"}, "", "-brain new: preset lacking"},
		{"new for every preset of the catalog", []string{"-brain", "new"}, "new", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			so, err := parseSwarmFlags(append(swarm, tt.args...), io.Discard)
			checkFlagResult(t, "swarm", so.brain, err, tt.want, tt.wantErr)
			uiArgs := tt.args
			if len(uiArgs) > 1 && uiArgs[0] == "-persona" {
				uiArgs = uiArgs[2:] // the panel has no persona flag
			}
			uo, err := parseUIFlags(append(ui, uiArgs...), io.Discard)
			if tt.name == "new for a preset the new brain lacks features of" {
				// The panel's presets are checked per run, not at parse.
				if err != nil || uo.brain != "new" {
					t.Errorf("ui: brain %q, err %v; want new, nil", uo.brain, err)
				}
				return
			}
			checkFlagResult(t, "ui", uo.brain, err, tt.want, tt.wantErr)
		})
	}
}

func checkFlagResult(t *testing.T, which, got string, err error, want, wantErr string) {
	t.Helper()
	if wantErr != "" {
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Errorf("%s: err = %v, want one with %q", which, err, wantErr)
		}
		return
	}
	if err != nil || got != want {
		t.Errorf("%s: brain %q, err %v; want %q, nil", which, got, err, want)
	}
}

// TestBrainChoice: every preset names the new brain (#1165), a flag takes it
// back for one run, and the choice picks the session's constructor.
func TestBrainChoice(t *testing.T) {
	for _, p := range presets {
		if p.brainName != brainNew || !p.newBrain() || !p.withBrain("").newBrain() {
			t.Errorf("preset %s names the brain %q, want %q", p.name, p.brainName, brainNew)
		}
		var cfg botclient.BotConfig
		p.forBrain(&cfg)
		if cfg.NewSession == nil || cfg.NewBrain != nil {
			t.Errorf("preset %s: constructor NewBrain %v, NewSession %v; want the new brain's", p.name, cfg.NewBrain != nil, cfg.NewSession != nil)
		}
		var back botclient.BotConfig
		p.withBrain(brainPresent).forBrain(&back)
		if back.NewBrain == nil || back.NewSession != nil {
			t.Errorf("preset %s with -brain present: NewBrain %v, NewSession %v; want the present brain's", p.name, back.NewBrain != nil, back.NewSession != nil)
		}
	}
	for _, name := range []string{"hunter", presetHunterSupplies, presetHunterTown, presetHunterParty, presetHunterMarket} {
		h, _ := findPreset(name)
		var cfg botclient.BotConfig
		h.withBrain(brainNew).forBrain(&cfg)
		if cfg.NewSession == nil || cfg.NewBrain != nil {
			t.Errorf("%s with -brain new: NewBrain %v, NewSession %v; want the new brain's", name, cfg.NewBrain != nil, cfg.NewSession != nil)
		}
		if got := h.withBrain(brainPresent).withBrain("").brainName; got != brainPresent {
			t.Errorf("an empty flag replaced %s's brain with %q", name, got)
		}
	}
}

// TestNewBrainPlaysTheHunter: the new brain accepts the hunter preset, as the
// bot gets it from the catalog (the persona after the parts, the travel map's
// item index and the party and authority hooks), and refuses every other
// preset, which names a feature it lacks. A refused one is an error at start
// (checkBrain), not a session.
func TestNewBrainPlaysTheHunter(t *testing.T) {
	withLackingPreset(t)
	s := shared{
		spots: botclient.NewSpotRegistry(nil, 1), travel: &botclient.TravelMap{},
		claims: botclient.NewPartyClaims(), auth: botclient.NewAuthority(botclient.AuthorityConfig{}),
	}
	for _, p := range presets {
		cfg := p.brain(s)
		err := brain.Supports(cfg.Persona)
		if p.name == presetLacking {
			if !errors.Is(err, brain.ErrMissingFeature) {
				t.Errorf("%s: Supports = %v, want ErrMissingFeature", p.name, err)
			}
			if err := checkBrain(p.withBrain(brainNew)); !errors.Is(err, brain.ErrMissingFeature) {
				t.Errorf("%s: checkBrain = %v, want ErrMissingFeature", p.name, err)
			}
			if err := checkBrain(p); err != nil {
				t.Errorf("%s: checkBrain on the present brain = %v, want nil", p.name, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: Supports = %v, want nil", p.name, err)
		}
		if err := checkBrain(p.withBrain(brainNew)); err != nil {
			t.Errorf("%s: checkBrain = %v, want nil", p.name, err)
		}
	}
}

// TestPanelRunRefusesTheNewBrainBeforeItDials: a panel run of a preset the new
// brain cannot play ends at once with the refusal, with no bot started, and
// the panel's preset check refuses it too.
func TestPanelRunRefusesTheNewBrainBeforeItDials(t *testing.T) {
	withLackingPreset(t)
	u := uiRunner{brains: brainChoice{flag: brainNew}, shared: shared{claims: botclient.NewPartyClaims()}}
	err := u.run(context.Background(), botregistry.Run{Preset: presetLacking})
	if !errors.Is(err, brain.ErrMissingFeature) {
		t.Fatalf("run = %v, want ErrMissingFeature", err)
	}
}
