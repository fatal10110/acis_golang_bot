package main

// halves is the hook of botregistry.OrganizerConfig.NewBrain and
// botregistry.Config.NewBrain: whether account's run of the named preset plays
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
