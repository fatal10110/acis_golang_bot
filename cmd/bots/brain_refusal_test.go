package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestBrainFlagOnTheHunterAndTheWorkshops: -persona hunter -brain new
// parses, and -workshops beside it is refused at start (the workshop preset
// lacks features of the new brain), as is every other persona with the flag.
func TestBrainFlagOnTheHunterAndTheWorkshops(t *testing.T) {
	base := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "4", "-datapack", "dp"}
	for _, tt := range []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"hunter on the new brain", []string{"-persona", "hunter", "-brain", "new"}, ""},
		{"hunter on the present brain", []string{"-persona", "hunter", "-brain", "present"}, ""},
		{"hunter-supplies on the new brain", []string{"-persona", "hunter-supplies", "-brain", "new"}, ""},
		{"hunter-town on the new brain", []string{"-persona", "hunter-town", "-brain", "new"}, ""},
		{"hunter-party on the new brain", []string{"-persona", "hunter-party", "-brain", "new"}, ""},
		{"hunter-market on the new brain", []string{"-persona", "hunter-market", "-brain", "new"}, ""},
		{"workshops beside the hunter on the new brain", []string{"-persona", "hunter", "-workshops", "1", "-brain", "new"}, ""},
		{"workshops beside the hunter on the present brain", []string{"-persona", "hunter", "-workshops", "1"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			o, err := parseSwarmFlags(append(append([]string{}, base...), tt.args...), io.Discard)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one with %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			if o.persona != tt.args[1] {
				t.Errorf("persona = %q, want %q", o.persona, tt.args[1])
			}
		})
	}
}

// TestCheckPanelPreset: the panel's preset check takes the hunter on the new
// brain and refuses the others, and an unknown preset or one that needs the
// datapack as before.
func TestCheckPanelPreset(t *testing.T) {
	withLackingPreset(t)
	for _, tt := range []struct {
		name, preset, datapack, flag, wantErr string
	}{
		{"hunter on the new brain", "hunter", "dp", "new", ""},
		{"hunter-supplies on the new brain", presetHunterSupplies, "dp", "new", ""},
		{"hunter-supplies without a datapack", presetHunterSupplies, "", "new", "needs -datapack"},
		{"hunter-town on the new brain", presetHunterTown, "dp", "new", ""},
		{"hunter-town without a datapack", presetHunterTown, "", "new", "needs -datapack"},
		{"hunter-party on the new brain", presetHunterParty, "dp", "new", ""},
		{"hunter-party without a datapack", presetHunterParty, "", "new", "needs -datapack"},
		{"hunter-market on the new brain", presetHunterMarket, "dp", "new", ""},
		{"hunter-market without a datapack", presetHunterMarket, "", "new", "needs -datapack"},
		{"farmer on the new brain", "farmer", "dp", "new", ""},
		{"merchant on the new brain", "merchant", "dp", "new", ""},
		{"a preset the new brain lacks a feature of", presetLacking, "dp", "new", "-brain new: preset lacking"},
		{"farmer on its own brain", "farmer", "", "", ""},
		{"farmer on the present brain", "farmer", "", "present", ""},
		{"hunter without a datapack", "hunter", "", "new", "needs -datapack"},
		{"unknown", "bogus", "dp", "new", "-persona"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := checkPanelPreset(tt.preset, tt.datapack, brainChoice{flag: tt.flag})
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want one with %q", err, tt.wantErr)
			}
		})
	}
}

// TestPanelStartWithTheNewBrainKeepsTheFleetOnline: `bots ui -brain new` over
// a registry with a farmer marked online refuses to start, naming the bot,
// and leaves every bot marked online: the flag is for one run, and the
// supervisor, which marks a bot whose run ends in a refusal offline for good,
// never starts.
func TestPanelStartWithTheNewBrainKeepsTheFleetOnline(t *testing.T) {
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
	code := runUI(t.Context(), []string{"-secret-file", secret, "-data-dir", dir, "-brain", "new"}, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "bot home2 is marked online") || !strings.Contains(stderr.String(), "preset lacking") {
		t.Fatalf("exit %d, %q; want 1 and the refusal of home2's preset", code, stderr.String())
	}
	reg, err = botregistry.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	if bots := reg.Bots(); len(bots) != 3 {
		t.Fatalf("%d bots, want 3", len(bots))
	} else {
		for _, b := range bots {
			if !b.Online {
				t.Errorf("bot %s (%s) went offline in the registry", b.Account, b.Preset)
			}
		}
	}
	// The hunter alone passes the check.
	if err := checkRestoredBrains(reg.Bots()[:1], brainChoice{flag: brainNew}); err != nil {
		t.Errorf("hunter alone: %v", err)
	}
}
