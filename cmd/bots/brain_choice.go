package main

import (
	"cmp"
	"flag"
	"fmt"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The two brains a bot can play (docs/composition.md, "A second brain"): the
// present one (internal/botclient) and the new one (internal/brain, D70).
const (
	brainPresent = "present"
	brainNew     = "new"
)

// addBrainFlag adds -brain, the one-run override of every preset's brain.
func addBrainFlag(fs *flag.FlagSet, name *string) {
	fs.StringVar(name, "brain", "", "the brain every bot plays for this run, over the preset's own: present or new. The new brain plays a preset only when it has every feature the preset names (today every preset of the catalog); a preset it lacks a feature of is refused at start. The workshop's own stores do not open on the new brain until its store sessions land (#1164): it crafts without them. Default: each preset's own, which is the present brain for every preset. -brain-new-share splits a fleet instead and does not combine with this flag")
}

// validateBrain checks a -brain value: empty (each preset's own), present or
// new.
func validateBrain(name string) error {
	switch name {
	case "", brainPresent, brainNew:
		return nil
	}
	return fmt.Errorf("-brain %q: want %s or %s", name, brainPresent, brainNew)
}

// withBrain returns p playing the brain override names, p's own when override
// is empty. The preset's own is the present brain until a preset names its
// brain (preset.brainName): no preset does yet. A share of a fleet on the new
// brain is brainChoice's.
func (p preset) withBrain(override string) preset {
	p.brainName = cmp.Or(override, p.brainName)
	return p
}

// newBrain reports whether p's bots play the new brain.
func (p preset) newBrain() bool { return p.brainName == brainNew }

// checkBrain refuses a preset the brain it plays cannot play: the new brain
// takes a persona only when it has every feature the persona names
// (brain.Supports). It runs where a run starts (a swarm's presets, a panel
// run and the panel's preset check) so that a refusal is an error at start,
// not a session of a bot that logged in and was then refused (that bot stops
// for good: ErrBrainRefused).
func checkBrain(p preset) error {
	if !p.newBrain() {
		return nil
	}
	if err := brain.Supports(p.persona()); err != nil {
		return fmt.Errorf("-brain new: preset %s: %w", p.name, err)
	}
	return nil
}

// forBrain sets the constructor of a bot of p's sessions on cfg: the present
// brain's by default, the new brain's for a preset that plays it.
func (p preset) forBrain(cfg *botclient.BotConfig) {
	if p.newBrain() {
		cfg.NewSession = brain.Session
		return
	}
	cfg.NewBrain = botclient.NewBrain
}

// checkPanelPreset is the panel's preset check (botregistry.Config.
// CheckPreset): the preset runs with the datapack the panel loaded and plays
// the brain the setting names (brainChoice.check).
func checkPanelPreset(name, datapack string, choice brainChoice) error {
	if err := validatePersona(name, datapack); err != nil {
		return err
	}
	p, _ := findPreset(name)
	return choice.check(p)
}

// checkRestoredBrains refuses a panel start in which a bot marked online
// plays a preset the flag's brain cannot play. The supervisor restores every
// online bot, and a run that ends in an error it does not retry marks its bot
// offline in the registry for good: one start with -brain new must not take
// the fleet offline on disk (#1157 asks for the override for one run). It runs
// before the supervisor, so the registry stays as it was.
func checkRestoredBrains(bots []botregistry.Bot, choice brainChoice) error {
	for _, b := range bots {
		if !b.Online {
			continue
		}
		p, ok := findPreset(b.Preset)
		if !ok {
			continue // the run reports an unknown preset
		}
		if err := choice.check(p); err != nil {
			return fmt.Errorf("bot %s is marked online: %w", b.Account, err)
		}
	}
	return nil
}
