package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botaccounts"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// newBrainOf reports whether the bot of account on preset p builds the new
// brain's session, from the constructors forBrain sets on its config.
func newBrainOf(t *testing.T, c brainChoice, p preset, account string) bool {
	t.Helper()
	var cfg botclient.BotConfig
	c.forAccount(p, account).forBrain(&cfg)
	return newBrainConfig(t, cfg, account)
}

// newBrainConfig reports whether cfg, the config of account's bot, builds the
// new brain's session; exactly one constructor must be set.
func newBrainConfig(t *testing.T, cfg botclient.BotConfig, account string) bool {
	t.Helper()
	if (cfg.NewSession != nil) == (cfg.NewBrain != nil) {
		t.Fatalf("%s: constructors NewSession %v, NewBrain %v; want exactly one", account, cfg.NewSession != nil, cfg.NewBrain != nil)
	}
	return cfg.NewSession != nil
}

// TestBrainShareFlag checks -brain-new-share on swarm and ui: 0 by default,
// the range, no combination with -brain, and the presets the new brain
// refuses refused at start with the share as with -brain new.
func TestBrainShareFlag(t *testing.T) {
	withLackingPreset(t)
	swarm := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "4", "-datapack", "dp"}
	ui := []string{"-secret-file", "s"}
	for _, tt := range []struct {
		name      string
		args      []string
		want      float64
		swarmErr  string
		uiErr     string
		uiNoCheck bool // the panel's presets are checked per run, not at parse
	}{
		{"default is none", nil, 0, "", "", false},
		{"half on a hunter", []string{"-persona", "hunter", "-brain-new-share", "0.5"}, 0.5, "", "", false},
		{"all on a hunter-market", []string{"-persona", "hunter-market", "-brain-new-share", "1"}, 1, "", "", false},
		{"zero on a farmer", []string{"-brain-new-share", "0"}, 0, "", "", false},
		{"over 1", []string{"-persona", "hunter", "-brain-new-share", "1.5"}, 0, "-brain-new-share 1.5: want 0 to 1", "-brain-new-share 1.5: want 0 to 1", false},
		{"negative", []string{"-persona", "hunter", "-brain-new-share", "-0.1"}, 0, "-brain-new-share -0.1: want 0 to 1", "-brain-new-share -0.1: want 0 to 1", false},
		{"NaN", []string{"-persona", "hunter", "-brain-new-share", "NaN"}, 0, "-brain-new-share NaN: want 0 to 1", "-brain-new-share NaN: want 0 to 1", false},
		{"with -brain new", []string{"-persona", "hunter", "-brain", "new", "-brain-new-share", "0.5"}, 0, "applies without -brain", "applies without -brain", false},
		{"with -brain present", []string{"-persona", "hunter", "-brain", "present", "-brain-new-share", "0.5"}, 0, "applies without -brain", "applies without -brain", false},
		{"with -brain new, share 0", []string{"-persona", "hunter", "-brain", "new", "-brain-new-share", "0"}, 0, "applies without -brain", "applies without -brain", false},
		{"with -brain present, share 0", []string{"-persona", "hunter", "-brain", "present", "-brain-new-share", "0"}, 0, "applies without -brain", "applies without -brain", false},
		{"on a farmer", []string{"-brain-new-share", "0.5"}, 0.5, "", "", false},
		{"on a merchant", []string{"-persona", "merchant", "-brain-new-share", "0.5"}, 0.5, "", "", false},
		{"on a preset the new brain lacks a feature of", []string{"-persona", presetLacking, "-brain-new-share", "0.5"}, 0.5, "-brain-new-share 0.5: preset lacking", "", true},
		{"workshops beside a hunter", []string{"-persona", "hunter", "-workshops", "1", "-brain-new-share", "0.5"}, 0.5, "", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			so, err := parseSwarmFlags(append(append([]string{}, swarm...), tt.args...), io.Discard)
			if tt.swarmErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.swarmErr) {
					t.Errorf("swarm: err = %v, want one with %q", err, tt.swarmErr)
				}
			} else if err != nil || so.brainShare != tt.want {
				t.Errorf("swarm: share %g, err %v; want %g, nil", so.brainShare, err, tt.want)
			}
			// The panel has no persona flag: drop it and its value.
			var uiArgs []string
			for i := 0; i < len(tt.args); i++ {
				if tt.args[i] == "-persona" || tt.args[i] == "-workshops" {
					i++
					continue
				}
				uiArgs = append(uiArgs, tt.args[i])
			}
			uo, err := parseUIFlags(append(append([]string{}, ui...), uiArgs...), io.Discard)
			if tt.uiErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.uiErr) {
					t.Errorf("ui: err = %v, want one with %q", err, tt.uiErr)
				}
			} else if err != nil || uo.brainShare != tt.want {
				t.Errorf("ui: share %g, err %v; want %g, nil", uo.brainShare, err, tt.want)
			}
		})
	}
}

// TestBrainShareSplit checks the split over a swarm's accounts: about the
// share on the new brain, the same brain for an account on every call, and a
// draw apart from the rest switches' (their groups meet on the product of
// their shares).
func TestBrainShareSplit(t *testing.T) {
	const n = 4000
	h, _ := findPreset("hunter")
	c := brainChoice{share: 0.25}
	rest := restShares{onNeed: 0.5}
	count, both := 0, 0
	for i := 1; i <= n; i++ {
		account := fmt.Sprintf("hz%d", i)
		on := newBrainOf(t, c, h, account)
		if again := newBrainOf(t, c, h, account); again != on {
			t.Fatalf("%s: new brain %v then %v", account, on, again)
		}
		if on {
			count++
		}
		var p botclient.Persona
		rest.apply(&p, account)
		if on && p.RestOnNeed {
			both++
		}
	}
	if got := float64(count) / n; math.Abs(got-0.25) > 0.03 {
		t.Errorf("new brain for %.3f of the accounts, want about 0.25", got)
	}
	if got := float64(both) / n; math.Abs(got-0.125) > 0.03 {
		t.Errorf("new brain and rest-on-need for %.3f of the accounts, want about 0.125", got)
	}
}

// TestBrainShareGroups pins accounts' brains at a share of a half: a change
// of the draw would move bots between brains across a restart onto a newer
// binary, and mix a split run's figures.
func TestBrainShareGroups(t *testing.T) {
	h, _ := findPreset("hunter")
	c := brainChoice{share: 0.5}
	for _, tt := range []struct {
		account string
		want    bool
	}{
		{"hz1", false},
		{"hz2", false},
		{"hz3", true},
		{"hz4", false},
		{"hz5", true},
		{"hz6", false},
	} {
		if got := newBrainOf(t, c, h, tt.account); got != tt.want {
			t.Errorf("%s: new brain %v, want %v", tt.account, got, tt.want)
		}
	}
}

// TestBrainChoiceForAccount: -brain wins for every account, no share leaves
// every bot on the preset's own brain, the new one, and in a split run the
// shares 0 and 1 are none and all on the new brain.
func TestBrainChoiceForAccount(t *testing.T) {
	h, _ := findPreset("hunter")
	for _, tt := range []struct {
		name string
		c    brainChoice
		want bool
	}{
		{"nothing", brainChoice{}, true},
		{"-brain new", brainChoice{flag: brainNew}, true},
		{"-brain present", brainChoice{flag: brainPresent}, false},
		{"share 0", brainChoice{shareGiven: true}, false},
		{"share 1", brainChoice{share: 1}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for i := 1; i <= 50; i++ {
				if got := newBrainOf(t, tt.c, h, fmt.Sprintf("hz%d", i)); got != tt.want {
					t.Fatalf("hz%d: new brain %v, want %v", i, got, tt.want)
				}
			}
		})
	}
	// A preset -preset-brains names new stays on it in a split run, unlike the
	// preset's own (hz1 is outside a share of a half).
	named := brainChoice{share: 0.5, presets: botregistry.PresetBrains{"hunter": brainNew}}
	if !newBrainOf(t, named, h, "hz1") || newBrainOf(t, brainChoice{share: 0.5}, h, "hz1") {
		t.Error("a named new preset moved off by the share, or its own new brain was not")
	}
	// The preset itself is not changed by the draw.
	if h.brainName != brainNew {
		t.Errorf("preset brainName %q after the draws", h.brainName)
	}
}

// TestBrainShareChecks: with a share, the panel's preset check, the
// restored-fleet check and a panel run refuse a preset the new brain cannot
// play whatever the account draws, and take the five it can.
func TestBrainShareChecks(t *testing.T) {
	withLackingPreset(t)
	c := brainChoice{share: 0.5}
	for _, tt := range []struct {
		preset  string
		wantErr string
	}{
		{"hunter", ""},
		{presetHunterSupplies, ""},
		{presetHunterTown, ""},
		{presetHunterParty, ""},
		{presetHunterMarket, ""},
		{"farmer", ""},
		{"merchant", ""},
		{presetLacking, "-brain-new-share 0.5: preset lacking"},
	} {
		t.Run(tt.preset, func(t *testing.T) {
			err := checkPanelPreset(tt.preset, "dp", c)
			restored := checkRestoredBrains([]botregistry.Bot{{Account: "home1", Preset: tt.preset, Online: true}}, c)
			if tt.wantErr == "" {
				if err != nil || restored != nil {
					t.Fatalf("check %v, restored %v; want nil", err, restored)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("check = %v, want one with %q", err, tt.wantErr)
			}
			if restored == nil || !strings.Contains(restored.Error(), "bot home1 is marked online") {
				t.Fatalf("restored = %v, want the refusal of home1", restored)
			}
			// A run refuses it for an account drawn on either brain.
			u := uiRunner{brains: c, datapack: "dp", shared: shared{claims: botclient.NewPartyClaims()}}
			for _, account := range []string{"hz1", "hz2", "hz3", "hz4", "hz5", "hz6"} {
				if err := u.run(t.Context(), botregistry.Run{Account: account, Preset: tt.preset}); err == nil || !strings.Contains(err.Error(), brain.ErrMissingFeature.Error()) {
					t.Fatalf("run of %s: err = %v, want the refusal", account, err)
				}
			}
		})
	}
	// Without a share the farmer is as before.
	if err := checkPanelPreset("farmer", "dp", brainChoice{}); err != nil {
		t.Errorf("farmer without a share: %v", err)
	}
}

// TestPanelStartWithTheBrainShareKeepsTheFleetOnline: `bots ui
// -brain-new-share` over a registry with a farmer marked online refuses to
// start, naming the bot, and leaves every bot marked online.
func TestPanelStartWithTheBrainShareKeepsTheFleetOnline(t *testing.T) {
	withLackingPreset(t)
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(hex.EncodeToString(key)), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	reg, err := botregistry.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.SetPanel("home", botnames.DefaultMarker); err != nil {
		t.Fatal(err)
	}
	for _, preset := range []string{"hunter", presetLacking, "merchant"} {
		if _, err := reg.NewBot(botregistry.Bot{Preset: preset, Online: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := reg.Close(); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	code := runUI(t.Context(), []string{"-secret-file", secret, "-data-dir", dir, "-brain-new-share", "0.5"}, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "bot home2 is marked online") || !strings.Contains(stderr.String(), "preset lacking") {
		t.Fatalf("exit %d, %q; want 1 and the refusal of home2's preset", code, stderr.String())
	}
	reg, err = botregistry.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	bots := reg.Bots()
	if len(bots) != 3 {
		t.Fatalf("%d bots, want 3", len(bots))
	}
	for _, b := range bots {
		if !b.Online {
			t.Errorf("bot %s (%s) went offline in the registry", b.Account, b.Preset)
		}
	}
	if err := checkRestoredBrains(bots[:1], brainChoice{share: 0.5}); err != nil {
		t.Errorf("hunter alone: %v", err)
	}
}

// TestNewBotsWithTheBrainShare: a swarm's bots build with a share on every
// brain-capable preset, and the shared brain config is left alone.
func TestNewBotsWithTheBrainShare(t *testing.T) {
	h, _ := findPreset("hunter")
	cfg := h.brain(shared{claims: botclient.NewPartyClaims()})
	accounts := []botaccounts.Account{{Name: "hz1"}, {Name: "hz2"}, {Name: "hz3"}}
	for _, c := range []brainChoice{{}, {share: 0.5}, {share: 1}, {flag: brainNew}} {
		bots, err := newBots(botclient.SessionConfig{Clock: botclient.SystemClock{}}, h, cfg, restShares{}, c, botnames.DefaultMarker, accounts, nil)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if len(bots) != len(accounts) {
			t.Fatalf("%+v: %d bots, want %d", c, len(bots), len(accounts))
		}
	}
}

// TestBotConfigsDrawTheBrainByAccount: the config the swarm builds per
// account (swarmBotConfig, what newBots uses) and the one the panel builds per
// run (uiRunner.botConfig, what run uses) carry the constructor of the brain
// the account draws: a half of the accounts on the new brain with the pinned
// draw of TestBrainShareGroups, all of them by default and under -brain new,
// and the same account on the same brain in both paths.
func TestBotConfigsDrawTheBrainByAccount(t *testing.T) {
	h, _ := findPreset("hunter")
	shr := shared{claims: botclient.NewPartyClaims(), nav: &botclient.Nav{}}
	brainCfg := h.brain(shr)
	accounts := []string{"hz1", "hz2", "hz3", "hz4", "hz5", "hz6"}
	for _, tt := range []struct {
		name string
		c    brainChoice
		want []bool
	}{
		{"default", brainChoice{}, []bool{true, true, true, true, true, true}},
		{"half", brainChoice{share: 0.5}, []bool{false, false, true, false, true, false}},
		{"-brain new", brainChoice{flag: brainNew}, []bool{true, true, true, true, true, true}},
		{"-brain present", brainChoice{flag: brainPresent}, []bool{false, false, false, false, false, false}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := uiRunner{brains: tt.c, datapack: "dp", shared: shr}
			for i, account := range accounts {
				swarm := swarmBotConfig(h, brainCfg, restShares{}, tt.c, account)
				if got := newBrainConfig(t, swarm, account); got != tt.want[i] {
					t.Errorf("swarm %s: new brain %v, want %v", account, got, tt.want[i])
				}
				_, ui, err := u.botConfig(botregistry.Run{Account: account, Preset: "hunter"})
				if err != nil {
					t.Fatalf("panel %s: %v", account, err)
				}
				if got := newBrainConfig(t, ui, account); got != tt.want[i] {
					t.Errorf("panel %s: new brain %v, want %v", account, got, tt.want[i])
				}
			}
		})
	}
}
