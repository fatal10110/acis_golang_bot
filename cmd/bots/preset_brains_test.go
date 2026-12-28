package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// presetBrainsRunner is a panel runner over the flags args, with the settings
// they seed applied.
func presetBrainsRunner(t *testing.T, args ...string) (uiRunner, *liveSettings, botregistry.Settings) {
	t.Helper()
	o, err := parseUIFlags(append([]string{"-secret-file", "s"}, args...), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	live := &liveSettings{auth: botclient.NewAuthority(botclient.AuthorityConfig{Clock: botclient.SystemClock{}}), ads: botclient.NewAdBoard(time.Minute, 30)}
	s := o.flagSettings()
	if err := live.apply(s); err != nil {
		t.Fatal(err)
	}
	u := uiRunner{brains: o.brains(), datapack: "dp", live: live, shared: shared{claims: botclient.NewPartyClaims(), nav: &botclient.Nav{}, travel: &botclient.TravelMap{}}}
	return u, live, s
}

// brainBuilt is the brain of the constructor u sets on r's bot.
func brainBuilt(t *testing.T, u uiRunner, r botregistry.Run) string {
	t.Helper()
	_, bot, err := u.botConfig(r)
	if err != nil {
		t.Fatalf("%s %s: %v", r.Preset, r.Account, err)
	}
	switch {
	case bot.NewSession != nil && bot.NewBrain == nil:
		return brainNew
	case bot.NewSession == nil && bot.NewBrain != nil:
		return brainPresent
	}
	t.Fatalf("%s %s: constructors %v and %v, want one", r.Preset, r.Account, bot.NewSession != nil, bot.NewBrain != nil)
	return ""
}

// TestPresetBrainsOffByDefault: with no flag and no saved setting every preset
// of the catalog plays its own brain, the new one.
func TestPresetBrainsOffByDefault(t *testing.T) {
	u, live, _ := presetBrainsRunner(t)
	if got := live.presetBrains(); len(got) != 0 {
		t.Fatalf("named %v by default, want none", got)
	}
	for _, p := range presets {
		if got := brainBuilt(t, u, botregistry.Run{Account: "hz1", Preset: p.name}); got != brainNew {
			t.Errorf("%s: %s brain by default", p.name, got)
		}
		if got := u.choice().nameOf(p.name, "hz1"); got != brainNew {
			t.Errorf("%s: named %s by default", p.name, got)
		}
	}
}

// TestPresetBrainsNamesEveryPreset: the setting takes every preset of the
// catalog.
func TestPresetBrainsNamesEveryPreset(t *testing.T) {
	for _, p := range presets {
		if _, err := botregistry.ParsePresetBrains(p.name + "=new"); err != nil {
			t.Errorf("%s: %v", p.name, err)
		}
	}
}

// TestPresetBrainsNextRun: a changed setting reaches the next bot config, both
// ways, for the named preset alone; a run the supervisor started keeps the
// brain it was given; the panel supervisor's hooks answer by the setting. The
// naming takes a preset back to the present brain, and an empty value undoes it.
func TestPresetBrainsNextRun(t *testing.T) {
	u, live, s := presetBrainsRunner(t, "-preset-brains", "hunter=present")
	var cfg botregistry.Config
	brainHooks(&cfg, "dp", u.choice)
	hunter, farmer := botregistry.Run{Account: "hz1", Preset: "hunter"}, botregistry.Run{Account: "hz2", Preset: "farmer"}
	set := func(text, want string) {
		t.Helper()
		s.PresetBrains = &text
		if err := live.apply(s); err != nil {
			t.Fatal(err)
		}
		if got := brainBuilt(t, u, hunter); got != want {
			t.Errorf("%q: hunter built %s, want %s", text, got, want)
		}
		if got := brainBuilt(t, u, farmer); got != brainNew {
			t.Errorf("%q: farmer built %s", text, got)
		}
		isNew := want == brainNew
		if got := cfg.BrainName("hunter", "hz1"); got != want || cfg.NewBrain("hunter", "hz1") != isNew || cfg.OnNewBrain("hunter", "hz1") != isNew {
			t.Errorf("%q: the hooks answer %s, %v, %v; want %s", text, got, cfg.NewBrain("hunter", "hz1"), cfg.OnNewBrain("hunter", "hz1"), want)
		}
	}
	set("hunter=present", brainPresent)
	started := hunter
	started.Brain = brainPresent
	set("hunter=new", brainNew)
	if got := brainBuilt(t, u, started); got != brainPresent {
		t.Errorf("a run started on the present brain built %s after the change", got)
	}
	set("hunter=present", brainPresent)
	set("", brainNew)
}

// TestPresetBrainsPrecedence: -brain overrides the setting both ways; a split
// run keeps a preset named new whole and draws every other, one named present
// too.
func TestPresetBrainsPrecedence(t *testing.T) {
	named := botregistry.PresetBrains{"hunter": brainNew, "farmer": brainPresent}
	for _, tt := range []struct {
		c              brainChoice
		hunter, farmer string
	}{
		{brainChoice{presets: named}, brainNew, brainPresent},
		{brainChoice{presets: named, flag: brainPresent}, brainPresent, brainPresent},
		{brainChoice{presets: named, flag: brainNew}, brainNew, brainNew},
		{brainChoice{presets: named, share: 1}, brainNew, brainNew},
		{brainChoice{presets: named, shareGiven: true}, brainNew, brainPresent},
	} {
		if h, f := tt.c.nameOf("hunter", "hz1"), tt.c.nameOf("farmer", "hz1"); h != tt.hunter || f != tt.farmer {
			t.Errorf("flag %q share %g: hunter %s farmer %s, want %s %s", tt.c.flag, tt.c.share, h, f, tt.hunter, tt.farmer)
		}
	}
}

// TestPresetBrainsSavedWinsOverFlag: the saved setting, empty too, replaces
// -preset-brains in the run's brain choice, and the start line names it.
func TestPresetBrainsSavedWinsOverFlag(t *testing.T) {
	o, err := parseUIFlags([]string{"-secret-file", "s", "-preset-brains", "hunter=present"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if got := o.brains().attrs(); !slices.Contains(got, any("hunter=present")) {
		t.Errorf("start attrs %v, want preset_brains hunter=present", got)
	}
	s := o.flagSettings()
	o.useSettings(s.Merge(botregistry.Settings{PresetBrains: new("farmer=present")}))
	if c := o.brains(); c.nameOf("hunter", "hz1") != brainNew || c.nameOf("farmer", "hz1") != brainPresent {
		t.Errorf("saved farmer=present over the flag: %v", c.presets)
	}
	o.useSettings(s.Merge(botregistry.Settings{PresetBrains: new("")}))
	if c := o.brains(); c.nameOf("hunter", "hz1") != brainNew {
		t.Errorf("saved empty over the flag: %v", c.presets)
	}
	if _, err := parseUIFlags([]string{"-secret-file", "s", "-preset-brains", "hunter=old"}, io.Discard); err == nil || !strings.Contains(err.Error(), "-preset-brains") {
		t.Errorf("hunter=old: %v", err)
	}
}

// withLackingHunter gives the hunter preset a persona the new brain cannot
// play, on the present brain of its own, so that only a naming puts it on the
// new one: the setting names catalog presets only. The tests of cmd/bots do not
// run in parallel.
func withLackingHunter(t *testing.T) {
	t.Helper()
	saved := presets
	presets = slices.Clone(presets)
	for i := range presets {
		if presets[i].name != "hunter" {
			continue
		}
		presets[i].persona = func() botclient.Persona {
			p := botclient.DefaultPersona()
			p.Features = 1 // bit 0 names no feature
			return p
		}
		presets[i].parts, presets[i].brainName = nil, ""
	}
	t.Cleanup(func() { presets = saved })
}

// TestPresetBrainsRefusesAPresetTheNewBrainLacks: the flag, the panel's change
// (with nothing else of it applied), the supervisor's preset check by the
// setting in effect and a run given the new brain refuse it.
func TestPresetBrainsRefusesAPresetTheNewBrainLacks(t *testing.T) {
	u, live, s := presetBrainsRunner(t)
	withLackingHunter(t)
	if _, err := parseUIFlags([]string{"-secret-file", "s", "-preset-brains", "hunter=new"}, io.Discard); err == nil || !strings.Contains(err.Error(), "-preset-brains hunter=new") {
		t.Errorf("flag: %v", err)
	}
	_, ads := live.ads.Limits()
	text, more := "hunter=new", int64(ads+1)
	s.PresetBrains, s.AdsPerHour = &text, &more
	if err := live.apply(s); !errors.Is(err, botregistry.ErrSetting) {
		t.Fatalf("apply: %v, want ErrSetting", err)
	}
	if _, got := live.ads.Limits(); got != ads || len(live.presetBrains()) != 0 {
		t.Errorf("after the refusal: %d ads an hour, named %v", got, live.presetBrains())
	}
	var cfg botregistry.Config
	brainHooks(&cfg, "dp", u.choice)
	if err := cfg.CheckPreset("hunter"); err != nil {
		t.Errorf("preset check with no naming: %v", err)
	}
	if _, _, err := u.botConfig(botregistry.Run{Account: "hz1", Preset: "hunter", Brain: brainNew}); err == nil {
		t.Error("a run given the new brain was built")
	}
	// A naming in effect that never passed apply.
	live.mu.Lock()
	live.session.presetBrains = botregistry.PresetBrains{"hunter": brainNew}
	live.mu.Unlock()
	if err := cfg.CheckPreset("hunter"); err == nil || !strings.Contains(err.Error(), "-preset-brains hunter=new") {
		t.Errorf("preset check: %v", err)
	}
}

// presetBrainsPanel is a data dir with an online hunter and farmer and the
// saved preset_brains setting, and a secret file.
func presetBrainsPanel(t *testing.T, saved string) (secret, dir string) {
	t.Helper()
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	secret = filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(hex.EncodeToString(key)), 0o600); err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	reg, err := botregistry.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	if err := reg.SetPanel("home", botnames.DefaultMarker); err != nil {
		t.Fatal(err)
	}
	class := botclient.StartingClasses()[0].ID
	for _, preset := range []string{"hunter", "farmer"} {
		if _, err := reg.NewBot(botregistry.Bot{Preset: preset, Class: &class, Online: true}); err != nil {
			t.Fatal(err)
		}
	}
	if saved != "" {
		if err := reg.SetSettings(botregistry.Settings{PresetBrains: &saved}); err != nil {
			t.Fatal(err)
		}
	}
	return secret, dir
}

// runPanelOnce starts `bots ui` with a cancelled context, so it dials nothing
// and stops after the start lines.
func runPanelOnce(t *testing.T, secret, dir string, more ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var stderr bytes.Buffer
	args := append([]string{"-secret-file", secret, "-data-dir", dir, "-listen", "127.0.0.1:0", "-login", "127.0.0.1:1"}, more...)
	code := runUI(ctx, args, &stderr)
	return code, stderr.String()
}

// TestPanelStartsBotsOnTheNamedPresetBrain: `bots ui` restores each bot on the
// brain -preset-brains or the saved setting names for its preset.
func TestPanelStartsBotsOnTheNamedPresetBrain(t *testing.T) {
	for _, tt := range []struct {
		name, saved string
		args        []string
	}{
		{name: "saved in the panel", saved: "hunter=present"},
		{name: "flag alone", args: []string{"-preset-brains", "hunter=present"}},
		{name: "saved over the flag", saved: "hunter=present", args: []string{"-preset-brains", "farmer=present"}},
	} {
		secret, dir := presetBrainsPanel(t, tt.saved)
		code, out := runPanelOnce(t, secret, dir, tt.args...)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", tt.name, code, out)
		}
		got := map[string]string{}
		for line := range strings.SplitSeq(out, "\n") {
			if !strings.Contains(line, `msg="bot starts"`) {
				continue
			}
			for _, p := range []string{"hunter", "farmer"} {
				if strings.Contains(line, "preset="+p+" ") {
					got[p] = line[strings.LastIndex(line, "brain=")+len("brain="):]
				}
			}
		}
		if got["hunter"] != brainPresent || got["farmer"] != brainNew {
			t.Errorf("%s: bots started on %v: %s", tt.name, got, out)
		}
	}
}

// TestPanelRestoreChecksTheSavedPresetBrain: a saved naming the new brain
// cannot play refuses the start and leaves the fleet online on disk.
func TestPanelRestoreChecksTheSavedPresetBrain(t *testing.T) {
	secret, dir := presetBrainsPanel(t, "hunter=new")
	withLackingHunter(t)
	code, out := runPanelOnce(t, secret, dir)
	if code != 1 || !strings.Contains(out, "bot home1 is marked online") || !strings.Contains(out, "saved in the panel") {
		t.Fatalf("exit %d, %q; want 1 and the refusal of home1", code, out)
	}
	reg, err := botregistry.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	for _, b := range reg.Bots() {
		if !b.Online {
			t.Errorf("bot %s went offline in the registry", b.Account)
		}
	}
}

// TestPanelDemandSwitchNeedsTheNewBrain: the panel refuses a demand switch at
// start when no bot can play the new brain, the saved setting naming every
// preset present, and takes it when a preset is left on it.
func TestPanelDemandSwitchNeedsTheNewBrain(t *testing.T) {
	for _, tt := range []struct {
		saved string
		code  int
	}{{"", 0}, {"hunter=present", 0}, {everyPreset(brainPresent), 1}} {
		secret, dir := presetBrainsPanel(t, tt.saved)
		code, out := runPanelOnce(t, secret, dir, "-demand-near-level-share", "0.5")
		if code != tt.code || (code == 1 && !strings.Contains(out, "needs bots on the new brain")) {
			t.Errorf("saved %q: exit %d, want %d: %s", tt.saved, code, tt.code, out)
		}
	}
}
