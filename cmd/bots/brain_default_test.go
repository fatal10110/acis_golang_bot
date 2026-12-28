package main

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// everyPreset is the -preset-brains text naming every preset of the catalog on
// the brain given.
func everyPreset(name string) string {
	var entries []string
	for _, p := range presets {
		entries = append(entries, p.name+"="+name)
	}
	return strings.Join(entries, " ")
}

// brainCounts builds the panel's and the swarm's config of 40 accounts of every
// preset under choice and counts them by brain; the two paths agree.
func brainCounts(t *testing.T, choice brainChoice) map[string]int {
	t.Helper()
	shr := shared{claims: botclient.NewPartyClaims(), nav: &botclient.Nav{}}
	u := uiRunner{brains: choice, datapack: "dp", shared: shr}
	counts := map[string]int{}
	for _, p := range presets {
		for i := 1; i <= 40; i++ {
			account := fmt.Sprintf("hz%d", i)
			_, ui, err := u.botConfig(botregistry.Run{Account: account, Preset: p.name})
			if err != nil {
				t.Fatalf("%s %s: %v", p.name, account, err)
			}
			panel := newBrainConfig(t, ui, account)
			if swarm := newBrainConfig(t, swarmBotConfig(p, p.brain(shr), restShares{}, choice, account), account); swarm != panel {
				t.Fatalf("%s %s: new brain %v in a swarm, %v in the panel", p.name, account, swarm, panel)
			}
			if panel {
				counts[brainNew]++
			} else {
				counts[brainPresent]++
			}
		}
	}
	return counts
}

// TestEveryPresetPlaysTheNewBrain: the flags of a swarm and of the panel decide
// the brain of their bots (#1165): the new one with no brain flag, the present
// one under -brain present, and a split of the two under -brain-new-share,
// where a share given as 0 is every bot on the present brain, as a launch file
// written before the new brain was the default meant it.
func TestEveryPresetPlaysTheNewBrain(t *testing.T) {
	swarm := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "4", "-datapack", "dp"}
	ui := []string{"-secret-file", "s"}
	all := 40 * len(presets)
	for _, tt := range []struct {
		name  string
		args  []string
		check func(map[string]int) bool
	}{
		{"no brain flag", nil, func(c map[string]int) bool { return c[brainNew] == all }},
		{"-brain present", []string{"-brain", "present"}, func(c map[string]int) bool { return c[brainPresent] == all }},
		{"share 0", []string{"-brain-new-share", "0"}, func(c map[string]int) bool { return c[brainPresent] == all }},
		{"share 0.5", []string{"-brain-new-share", "0.5"}, func(c map[string]int) bool { return c[brainPresent] > all/3 && c[brainNew] > all/3 }},
		{"share 1", []string{"-brain-new-share", "1"}, func(c map[string]int) bool { return c[brainNew] == all }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			so, err := parseSwarmFlags(append(swarm, tt.args...), io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			uo, err := parseUIFlags(append(ui, tt.args...), io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			for command, choice := range map[string]brainChoice{"swarm": so.brains(), "ui": uo.brains()} {
				if got := brainCounts(t, choice); !tt.check(got) {
					t.Errorf("%s: bots by brain %v of %d", command, got, all)
				}
			}
		})
	}
}

// TestPresetBrainsTakesEveryPresetBack: naming a preset present, by the flag or
// by the panel's saved setting, puts its bots and no others on the present
// brain.
func TestPresetBrainsTakesEveryPresetBack(t *testing.T) {
	for _, p := range presets {
		byFlag, err := parseUIFlags([]string{"-secret-file", "s", "-preset-brains", p.name + "=present"}, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := parseUIFlags([]string{"-secret-file", "s"}, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		saved.useSettings(saved.flagSettings().Merge(botregistry.Settings{PresetBrains: new(p.name + "=present")}))
		for how, choice := range map[string]brainChoice{"flag": byFlag.brains(), "saved": saved.brains()} {
			counts := brainCounts(t, choice)
			if counts[brainPresent] != 40 || choice.nameOf(p.name, "hz1") != brainPresent {
				t.Errorf("%s %s=present: bots by brain %v, want its 40 on the present one", how, p.name, counts)
			}
		}
	}
}

// TestStartAcceptsEveryPresetOnTheNewBrain: a start refuses no preset: the new
// brain takes the persona the catalog names and the one a bot's session gets,
// with every part, mode and switch on it.
func TestStartAcceptsEveryPresetOnTheNewBrain(t *testing.T) {
	shr := shared{claims: botclient.NewPartyClaims(), nav: &botclient.Nav{}, sevenSigns: botclient.SevenSignsPolicy{Members: []string{"Elder"}}, clanInviters: []string{"Elder"}, workshopBudget: 1, storeBudget: 1}
	full := restShares{onNeed: 1, plainHit: 1, withParty: 1, forRebuff: 1, wornGrade: 1, nearLevel: 1, attackOrder: 1}
	u := uiRunner{datapack: "dp", shared: shr, rest: full}
	var online []botregistry.Bot
	for _, p := range presets {
		if err := checkPanelPreset(p.name, "dp", brainChoice{}); err != nil {
			t.Errorf("%s: %v", p.name, err)
		}
		pvp := &botregistry.PvPModes{Duels: true, Hunt: true, Arenas: true, PK: true, War: true, Olympiad: true, Siege: true}
		cfg := u.brain(p, botregistry.Run{Account: "hz1", Preset: p.name, PvP: pvp})
		if err := brain.Supports(cfg.Persona); err != nil {
			t.Errorf("%s as a session gets it: %v", p.name, err)
		}
		online = append(online, botregistry.Bot{Account: "home-" + p.name, Preset: p.name, Online: true})
	}
	if err := checkRestoredBrains(online, brainChoice{}); err != nil {
		t.Errorf("a fleet of every preset: %v", err)
	}
}

// TestSwitchesOfTheNewBrainTakeAllBots: with no brain flag a switch only the
// new brain reads is drawn for every bot, less those of a preset named present.
func TestSwitchesOfTheNewBrainTakeAllBots(t *testing.T) {
	h, _ := findPreset("hunter")
	shr := shared{claims: botclient.NewPartyClaims(), nav: &botclient.Nav{}}
	full := restShares{wornGrade: 1}
	if err := full.checkBrains(brainChoice{}); err != nil {
		t.Fatalf("no brain flag: %v", err)
	}
	for _, tt := range []struct {
		choice brainChoice
		want   bool
	}{
		{brainChoice{}, true},
		{brainChoice{presets: botregistry.PresetBrains{"hunter": brainPresent}}, false},
	} {
		u := uiRunner{brains: tt.choice, datapack: "dp", shared: shr, rest: full}
		_, bot, err := u.botConfig(botregistry.Run{Account: "hz1", Preset: "hunter"})
		if err != nil {
			t.Fatal(err)
		}
		swarm := swarmBotConfig(h, h.brain(shr), full, tt.choice, "hz1")
		if bot.Brain.Persona.DemandWornGrade != tt.want || swarm.Brain.Persona.DemandWornGrade != tt.want {
			t.Errorf("named %v: switch %v in the panel, %v in a swarm; want %v", tt.choice.presets, bot.Brain.Persona.DemandWornGrade, swarm.Brain.Persona.DemandWornGrade, tt.want)
		}
	}
	for _, c := range []brainChoice{
		{flag: brainPresent},
		{shareGiven: true},
		{presets: mustPresetBrains(t, everyPreset(brainPresent))},
	} {
		if err := full.checkBrains(c); err == nil || !strings.Contains(err.Error(), "needs bots on the new brain") {
			t.Errorf("%+v: %v, want the refusal", c, err)
		}
	}
}

func mustPresetBrains(t *testing.T, text string) botregistry.PresetBrains {
	t.Helper()
	b, err := botregistry.ParsePresetBrains(text)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestPanelRefusesAShareThatSplitsNothing: `bots ui -brain-new-share` over a
// setting that names every preset new, or the preset of every bot of the
// registry, is refused at start; a bot left to split, or -brain without a
// share, starts.
func TestPanelRefusesAShareThatSplitsNothing(t *testing.T) {
	all := everyPreset(brainNew)
	rest := strings.TrimPrefix(all, presets[0].name+"="+brainNew+" ")
	// The presets of presetBrainsPanel's bots.
	fleet := "hunter=new farmer=new"
	const (
		everyPresetNew = "does nothing: preset_brains names every preset new"
		everyBotNew    = "does nothing: preset_brains names the preset of every bot new"
	)
	for _, tt := range []struct {
		name, saved string
		args        []string
		empty       bool
		refusal     string
	}{
		{name: "saved, every preset new", saved: all, args: []string{"-brain-new-share", "0.5"}, refusal: everyPresetNew},
		{name: "flag, every preset new, share 0", args: []string{"-preset-brains", all, "-brain-new-share", "0"}, refusal: everyPresetNew},
		{name: "saved, every bot's preset new", saved: fleet, args: []string{"-brain-new-share", "0.5"}, refusal: everyBotNew},
		{name: "one bot's preset left to split", saved: rest, args: []string{"-brain-new-share", "0.5"}},
		{name: "no bot yet, a preset left to split", args: []string{"-preset-brains", fleet, "-brain-new-share", "0.5"}, empty: true},
		{name: "no bot yet, every preset new", args: []string{"-preset-brains", all, "-brain-new-share", "0.5"}, empty: true, refusal: everyPresetNew},
		{name: "every preset new, no share", saved: all},
		{name: "way back by -brain", saved: all, args: []string{"-brain", "present"}},
	} {
		secret, dir := presetBrainsPanel(t, tt.saved)
		args := tt.args
		if tt.empty {
			// A new registry, which takes its panel's prefix from the flag.
			dir, args = t.TempDir(), append([]string{"-prefix", "hz"}, args...)
		}
		code, out := runPanelOnce(t, secret, dir, args...)
		if tt.refusal != "" {
			if code != 1 || !strings.Contains(out, tt.refusal) {
				t.Errorf("%s: exit %d, %q; want %q", tt.name, code, out, tt.refusal)
			}
		} else if code != 0 {
			t.Errorf("%s: exit %d: %s", tt.name, code, out)
		}
	}
}

// TestPanelStartsEveryPresetOnTheNewBrain: `bots ui` over a fleet marked
// online (a hunter and a farmer) accepts it with no brain flag and starts each
// on the new brain, and on the present one with -brain present.
func TestPanelStartsEveryPresetOnTheNewBrain(t *testing.T) {
	for _, tt := range []struct {
		args []string
		want string
	}{{nil, brainNew}, {[]string{"-brain", "present"}, brainPresent}} {
		secret, dir := presetBrainsPanel(t, "")
		code, out := runPanelOnce(t, secret, dir, tt.args...)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, out)
		}
		var started int
		for line := range strings.SplitSeq(out, "\n") {
			if !strings.Contains(line, `msg="bot starts"`) {
				continue
			}
			started++
			if !strings.Contains(line, " brain="+tt.want) {
				t.Errorf("args %v: %s", tt.args, line)
			}
		}
		if started != 2 {
			t.Errorf("args %v: %d bots started, want 2: %s", tt.args, started, out)
		}
	}
}

// TestBrainRefusalNamesItsCause: a preset the new brain lacks a feature of is
// refused naming the flag only when the flag asked for the new brain.
func TestBrainRefusalNamesItsCause(t *testing.T) {
	withLackingPreset(t)
	presets[len(presets)-1].brainName = brainNew
	lacking, _ := findPreset(presetLacking)
	if err := (brainChoice{}).check(lacking); err == nil || !strings.Contains(err.Error(), "preset lacking on the new brain") || strings.Contains(err.Error(), "-brain") {
		t.Errorf("its own brain: %v", err)
	}
	if err := (brainChoice{flag: brainNew}).check(lacking); err == nil || !strings.Contains(err.Error(), "-brain new: preset lacking") {
		t.Errorf("-brain new: %v", err)
	}
}
