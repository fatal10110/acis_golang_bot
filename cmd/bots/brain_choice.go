package main

import (
	"cmp"
	"flag"
	"fmt"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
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
	fs.StringVar(name, "brain", "", "the brain every bot plays for this run, over the preset's own: present or new. The new brain plays only the presets whose features it has (today the hunter); the others are refused at start. Default: each preset's own, which is the present brain for every preset")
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
// brain (preset.brainName): no preset does yet.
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
// not a session of a bot that logged in and was then refused, each retry of
// which would be a login.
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
