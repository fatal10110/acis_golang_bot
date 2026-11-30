package botregistry

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// presetClassConfig takes the crafter and workshop presets, which fix the
// crafter line as the `bots ui` catalog does, next to the support preset.
func presetClassConfig(c *Config) {
	c.CheckPreset = func(p string) error {
		if !slices.Contains([]string{"support", "crafter", "workshop"}, p) {
			return fmt.Errorf("preset %q unknown", p)
		}
		return nil
	}
	c.PresetClasses = func(p string) []int32 {
		if p == "crafter" || p == "workshop" {
			return botclient.CrafterLine()
		}
		return nil
	}
}

// TestSupervisorCreatePresetClass checks a new bot of a preset that fixes a
// class takes it when it is given none, and one of another class is refused
// (#846).
func TestSupervisorCreatePresetClass(t *testing.T) {
	h := startSupervisor(t, openPanel(t, t.TempDir()), newClock(), 5, presetClassConfig)
	for _, preset := range []string{"workshop", "crafter"} {
		if _, err := h.sup.Create(t.Context(), preset, ptr(botclient.ElvenMystic.ID)); !errors.Is(err, ErrPresetClass) {
			t.Fatalf("Create %s of class 25 = %v, want ErrPresetClass", preset, err)
		}
		if _, err := h.sup.Create(t.Context(), preset, ptr(10)); !errors.Is(err, ErrPresetClass) {
			t.Fatalf("Create %s of class 10 = %v, want ErrPresetClass", preset, err)
		}
		b, r := h.create(t, preset, nil)
		if b.Class == nil || *b.Class != botclient.DwarvenFighter.ID || r.Character.Class != botclient.DwarvenFighter {
			t.Fatalf("new %s bot %+v, character %+v: want the Dwarven Fighter", preset, b, r.Character)
		}
	}
	if b, _ := h.create(t, "crafter", ptr(botclient.DwarvenFighter.ID)); *b.Class != botclient.DwarvenFighter.ID {
		t.Fatalf("crafter given the Dwarven Fighter: %+v", b)
	}
	if b, _ := h.create(t, "support", ptr(botclient.OrcFighter.ID)); *b.Class != botclient.OrcFighter.ID {
		t.Fatalf("support given the Orc Fighter: %+v", b)
	}
	if n := len(h.list(t)); n != 4 {
		t.Fatalf("%d bots after the refusals, want 4", n)
	}
}

// TestSupervisorSetPresetClass checks the crafter and workshop presets are
// refused to a bot off the crafter line or of a class not known yet, and
// taken by one on it; other presets take any class (#846).
func TestSupervisorSetPresetClass(t *testing.T) {
	reg := openPanel(t, t.TempDir())
	for _, c := range []int32{54, 10, 53, 56, 57, 118, 117} {
		if _, err := reg.NewBot(Bot{Class: &c, Preset: "support"}); err != nil {
			t.Fatal(err)
		}
	}
	imported, err := reg.Import("old", npcMarker, 1, ImportPreset)
	if err != nil {
		t.Fatal(err)
	}
	h := startSupervisor(t, reg, newClock(), 3, presetClassConfig)
	tests := []struct {
		name    string
		account string
		preset  string
		want    error
	}{
		{"scavenger to workshop", "hz1", "workshop", ErrPresetClass},
		{"scavenger to crafter", "hz1", "crafter", ErrPresetClass},
		{"human mystic to workshop", "hz2", "workshop", ErrPresetClass},
		{"fortune seeker to crafter", "hz7", "crafter", ErrPresetClass},
		{"class not known yet to workshop", imported[0].Account, "workshop", ErrPresetClass},
		{"dwarven fighter to workshop", "hz3", "workshop", nil},
		{"artisan to workshop", "hz4", "workshop", nil},
		{"warsmith to crafter", "hz5", "crafter", nil},
		{"maestro to crafter", "hz6", "crafter", nil},
		{"scavenger stays support", "hz1", "support", nil},
		{"class not known yet to support", imported[0].Account, "support", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := h.list(t)[tt.account].Preset
			err := h.sup.SetPreset(t.Context(), tt.account, tt.preset)
			if !errors.Is(err, tt.want) || (err == nil) != (tt.want == nil) {
				t.Fatalf("SetPreset = %v, want %v", err, tt.want)
			}
			want := tt.preset
			if tt.want != nil {
				want = before
			}
			if got := h.list(t)[tt.account].Preset; got != want {
				t.Fatalf("preset after SetPreset %q, want %q", got, want)
			}
		})
	}
}
