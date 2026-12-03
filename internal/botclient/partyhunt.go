package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// claimHunt is claimOrder's spot value (huntValues). A workshop leading its
// bot party values the spots by its hunt targets (huntWants: its chains'
// shortfall materials and recipe scrolls) at the party's kill rate: the kill
// time with the bot members present (partyCrew), as partyExpRates prices
// it (#1008). The candidates already fit the party's band (fitBand). A solo
// bot, or a leader of another preset, values them by its own kill time.
func (b *Brain) claimHunt(cands []spotCand, now time.Time) map[int]float64 {
	if !b.workshops() || !b.leadsBotParty() {
		return b.huntValues(cands)
	}
	bd, c := b.build(), b.partyCrew(now)
	return b.huntValuesBy(cands, func(s *datapack.Spot) (float64, bool) { return b.crewKill(s, &bd, &c) })
}

// huntLeads reports whether hunt, claimHunt's values, ranks a leader's
// spots ahead of the party's exp an hour: a workshop's party farms its
// crafting loot (#1008), so a workshop leader of a wide band ranks by its
// hunt targets wherever one of its spots has a value.
func (b *Brain) huntLeads(hunt map[int]float64) bool {
	return b.workshops() && len(hunt) > 0
}

// crewKill is the mean time in seconds a party with crew c, the bot of
// build bd among it, takes to kill a monster of s by the earning mode's
// survival bound (earnMargin): packFight over every monster, as killTime
// alone. Not ok when the party cannot last a kill there or packFight cannot
// judge it.
func (b *Brain) crewKill(s *datapack.Spot, bd *Build, c *crew) (float64, bool) {
	all := *s
	all.Mobs = s.Monsters
	kill, die, ok := b.packFight(&all, bd, earnMargin, c)
	if !ok || kill <= 0 || die < earnMargin*kill {
		return 0, false
	}
	return kill, true
}
