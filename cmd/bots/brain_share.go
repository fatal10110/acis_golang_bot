package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// brainChoice is the brain setting of a run: -brain, which overrides every
// bot's brain, and -brain-new-share, which splits a fleet: the share of the
// bots that play the new brain, drawn by account, the others playing the
// present one. The two do not combine (validate): -brain names the brain of
// every bot for one run. presets is -preset-brains or the panel's
// preset_brains setting: the brain of single presets in place of their own.
// The zero value is each preset's own brain for every bot.
//
// A bot's brain is a function of the setting, the preset and the account
// alone (forAccount), so a restart, a restore and the next process draw the
// same brain for an account. Where a bot's config is built (newBots,
// uiRunner.run) asks for it; the checks at start (check) refuse a preset the
// new brain cannot play when any bot may draw it.
type brainChoice struct {
	// flag is -brain: empty, brainPresent or brainNew.
	flag string
	// share is -brain-new-share, 0 to 1.
	share float64
	// shareGiven is set when -brain-new-share was given, so that a share of 0
	// splits too (split): it puts the fleet on the present brain.
	shareGiven bool
	// presets names single presets' brains. It is replaced whole and never
	// written to.
	presets botregistry.PresetBrains
}

// split reports whether -brain-new-share splits the run.
func (c brainChoice) split() bool { return c.shareGiven || c.share > 0 }

// named returns p playing the brain given for it, before the share's draw:
// -brain's, else presets', else p's own, which in a split run is the present
// brain whatever the preset names: the share says who plays the new one.
func (c brainChoice) named(p preset) preset {
	if c.split() {
		p.brainName = brainPresent
	}
	p.brainName = cmp.Or(c.presets[p.name], p.brainName)
	return p.withBrain(c.flag)
}

// anyNew reports whether some bot of the run may play the new brain.
func (c brainChoice) anyNew() bool {
	return c.share > 0 || slices.ContainsFunc(presets, func(p preset) bool { return c.named(p).newBrain() })
}

// addBrainShareFlag adds -brain-new-share, the share of the bots on the new
// brain.
func addBrainShareFlag(fs *flag.FlagSet, share *float64) {
	fs.Float64Var(share, "brain-new-share", 0, "splits the fleet: the share of the bots, 0 to 1, chosen per account, that play the new brain; the others play the present brain, and 0 puts every bot on it. A preset -preset-brains names new stays wholly on the new brain. Not given, there is no split: each preset plays its own brain, the new one. Not with -brain. Every preset of the run must be one the new brain plays (see -brain), or the run is refused at start")
}

// validate checks the flag and the share, and that they are not both given.
func (c brainChoice) validate() error {
	if err := validateBrain(c.flag); err != nil {
		return err
	}
	// Written so that NaN fails too.
	if !(c.share >= 0 && c.share <= 1) {
		return fmt.Errorf("-brain-new-share %g: want 0 to 1", c.share)
	}
	if c.split() && c.flag != "" {
		return fmt.Errorf("-brain-new-share %g applies without -brain (-brain %s sets the brain of every bot)", c.share, c.flag)
	}
	return nil
}

// checkShare refuses a split that splits nothing: every preset of the
// catalog, or the preset of every one of bots, named new, so that no bot is
// left for the share to draw. bots are the panel's registry, none for a new
// one. The panel calls it at start, after its saved settings, which may name
// the presets.
func (c brainChoice) checkShare(bots []botregistry.Bot) error {
	if !c.split() {
		return nil
	}
	split := func(name string) bool { return c.presets[name] != brainNew }
	if !slices.ContainsFunc(presets, func(p preset) bool { return split(p.name) }) {
		return fmt.Errorf("-brain-new-share %g does nothing: preset_brains names every preset new", c.share)
	}
	if len(bots) > 0 && !slices.ContainsFunc(bots, func(b botregistry.Bot) bool { return split(b.Preset) }) {
		return fmt.Errorf("-brain-new-share %g does nothing: preset_brains names the preset of every bot new", c.share)
	}
	return nil
}

// forAccount returns p playing the brain account plays: -brain's when given,
// else the one presets names, else in a split run the new brain for the
// accounts in the share (brainDraw) and the present one for the rest, else the
// preset's own.
func (c brainChoice) forAccount(p preset, account string) preset {
	p = c.named(p)
	if !p.newBrain() && brainDraw(account) < c.share {
		p.brainName = brainNew
	}
	return p
}

// check refuses a preset a bot of the run may play and the new brain cannot:
// every preset under -brain new, and under a share above 0 every preset,
// whatever the account: the panel's preset check knows no account, and a
// refusal by draw would be a bot that logged in and was then refused (it
// stops for good: ErrBrainRefused).
func (c brainChoice) check(p preset) error {
	// The naming's own refusal first, which names it rather than -brain.
	if c.flag == "" && c.presets[p.name] == brainNew {
		if err := checkPresetBrains(botregistry.PresetBrains{p.name: brainNew}); err != nil {
			return err
		}
	}
	if err := checkBrain(c.named(p)); err != nil {
		if c.flag == brainNew {
			return fmt.Errorf("-brain new: %w", err)
		}
		return err
	}
	if c.share > 0 {
		if err := brain.Supports(p.persona()); err != nil {
			return fmt.Errorf("-brain-new-share %g: preset %s: %w", c.share, p.name, err)
		}
	}
	return nil
}

// brainDraw is account's place in [0, 1) for the brain share: the same on
// every call and in every process, so a bot keeps its brain across sessions
// and restarts, and independent of the FE2 rest draws (restDraw) and the
// branch draw (botclient.BranchChoice) over the same account, so the groups
// of a run that uses several can be told apart. SHA-256 with a salt of its
// own, as account names differ only in their last digits.
func brainDraw(account string) float64 {
	sum := sha256.Sum256([]byte("brain-share/" + account))
	return float64(binary.BigEndian.Uint64(sum[:8])>>11) / (1 << 53)
}

// brains is the brain setting of the swarm's flags.
func (o swarmOptions) brains() brainChoice {
	return brainChoice{flag: o.brain, share: o.brainShare, shareGiven: o.brainShareGiven}
}

// brains is the brain setting of the panel's flags.
func (o uiOptions) brains() brainChoice {
	// Parsed once already: the flag by parseUIFlags, a saved setting by the
	// registry.
	named, _ := botregistry.ParsePresetBrains(o.presetBrains)
	return brainChoice{flag: o.brain, share: o.brainShare, shareGiven: o.brainShareGiven, presets: named}
}
