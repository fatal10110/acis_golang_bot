package botclient

import "slices"

// Why rule rest decided (#1068): the home run of 091417a found rest 14.2 % of
// the fleet's rule decisions and nothing to say what held the bots sitting.
// Every decision of rule "rest" has one cause, which the dashboard counts by
// preset (botmetrics.Snapshot.RestCausesByPreset), so the causes of a preset
// add up to its "preset/rest" in rules_by_preset.
type restWhy uint8

const (
	// whyHP is a rest, started or kept, with HP under its sit level (SitHP),
	// whatever else it waits for.
	whyHP restWhy = iota
	// whyMP is the same for MP under its sit level (restLevels).
	whyMP
	// whyHPBand is a rest held for HP between its sit level and its stand
	// level (StandHP): the hysteresis hold, nothing is low any more.
	whyHPBand
	// whyMPBand is the same for MP, between its sit level and its stand level.
	whyMPBand
	// whyKept is a rest another rule set (restKept: the crafter's) that rule
	// rest only keeps.
	whyKept
	// whyLeader is a member of a bot party holding a rest above its sit
	// levels while its leader has not engaged or stood: the wait the party
	// rules (rest_party.go) end.
	whyLeader
	// whyStand is the decision that stands the bot up: the rest is over, or
	// the member leaves it to stand with its leader.
	whyStand
	restWhys
)

var restWhyNames = [restWhys]string{
	whyHP: "hp", whyMP: "mp", whyHPBand: "hp_band", whyMPBand: "mp_band",
	whyKept: "kept", whyLeader: "leader", whyStand: "stand",
}

// String is the cause's name on the dashboard.
func (w restWhy) String() string { return restWhyNames[w] }

// RestCauseNames are the causes of a rest decision the dashboard counts
// (botmetrics.Names.RestCauses).
func RestCauseNames() []string { return slices.Clone(restWhyNames[:]) }

// restHeldWhy is the cause of a rest that stays: its resources c hold it at
// now, lowHP and lowMP what is under its sit level (as ruleRest judged them
// after the party rules), band the part of the rest above the sit levels.
func (b *Brain) restHeldWhy(c restCause, lowHP, lowMP bool) restWhy {
	switch {
	case lowHP:
		return whyHP
	case lowMP:
		return whyMP
	case c&restKept != 0:
		return whyKept
	case b.inBotParty() && !b.leading():
		return whyLeader
	case c&restHP != 0 && below(b.world.Self.HP, b.world.Self.MaxHP, b.build().Thresholds.StandHP):
		return whyHPBand
	}
	return whyMPBand
}
