package main

import (
	"cmp"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// halves is the hook of botregistry.OrganizerConfig.NewBrain: whether account's run of the named preset plays
// the new brain, so that the organizer keeps the two halves of a split run out
// of each other's parties (Candidate.NewBrain). Nil unless the share is
// strictly between 0 and 1: under -brain, with no share or with all of them,
// every bot plays one brain, and the plans stay what they were. The half is
// the draw the bot's own config uses (forAccount), never a second one.
func (c brainChoice) halves() func(preset, account string) bool {
	if !(c.share > 0 && c.share < 1) {
		return nil
	}
	return func(preset, account string) bool {
		p, ok := findPreset(preset)
		return ok && c.forAccount(p, account).newBrain()
	}
}

// brainHooks sets the panel supervisor's preset check and brain hooks, each
// reading choice, the setting in effect, when the supervisor asks: the hooks at
// a run's start, which keeps the answers. NewBrain answers in a run on one
// brain too, alike for every bot: the presets' brains may differ, and change,
// without a share.
func brainHooks(cfg *botregistry.Config, datapack string, choice func() brainChoice) {
	cfg.CheckPreset = func(name string) error { return checkPanelPreset(name, datapack, choice()) }
	onNew := func(preset, account string) bool { return choice().onNew(preset, account) }
	cfg.NewBrain, cfg.OnNewBrain = onNew, onNew
	cfg.BrainName = func(preset, account string) string { return choice().nameOf(preset, account) }
}

// onNew is the hook of botregistry.OrganizerConfig.OnNewBrain and botregistry.Config.OnNewBrain:
// whether account's run of the named preset plays the new brain, in any run (nameOf), for the
// recipe drive, which draws only those bots (#1552).
func (c brainChoice) onNew(preset, account string) bool { return c.nameOf(preset, account) == brainNew }

// nameOf is the hook of botregistry.Config.BrainName: the brain account's run of
// the named preset plays, brainPresent or brainNew, read from the constructor
// botConfig sets on its bot (preset.forBrain over forAccount's preset), the one
// the session builds its brain with, never from a brain. Unlike halves it is
// set for every run, split or not. A preset the catalog does not hold names no
// brain.
func (c brainChoice) nameOf(preset, account string) string {
	p, ok := findPreset(preset)
	if !ok {
		return ""
	}
	var cfg botclient.BotConfig
	c.forAccount(p, account).forBrain(&cfg)
	if cfg.NewSession != nil {
		return brainNew
	}
	return brainPresent
}

// attrs are the run's brain setting as the start line of a swarm or a panel
// logs it: the brain given for the run, or the presets' own, and the share on
// the new brain, "none" in a run that is not split.
func (c brainChoice) attrs() []any {
	var share any = "none"
	if c.split() {
		share = c.share
	}
	attrs := []any{"brain", cmp.Or(c.flag, "preset's own"), "brain_new_share", share}
	if len(c.presets) > 0 {
		attrs = append(attrs, "preset_brains", c.presets.String())
	}
	return attrs
}
