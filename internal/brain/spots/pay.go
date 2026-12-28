package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What a spot's worth is paid for (#1572). A spot's worth is the adena an hour of the bot's kills
// there; the fight model bounds it only by die >= margin*kill (packFits), so a spot the bot barely
// lasts at, or one so deep its monsters die in a hit, ranked by worth alone. The recipe night (run
// 59b103b, 2740 stays, 1000 bots) found the bots there: the new half's solo stays sat at die/kill
// 3.4 at the median and died 3.8 times an hour, the present half's lower stays at 18 and 1.0.
// Two terms pay the worth for what the model leaves out; both are in the one worth the pick
// (huntValueBy), the demand hunt's value (HuntValues) and the earning mode (earnRate) share.
//
// The time between kills. 3600/kill counts every second as fighting; the run's stays killed 36 an
// hour at die/kill under 2.5 (the model: 118), 67 at 12 to 20 (256) and 82 at over 200 (1355): the
// model's kill time is 3 times too short at the edge and 16 times at the bottom of the map, so by
// the model the deepest spot, whose monsters die in a hit, always wins. The walk to the next
// monster, the loot, the rest and the respawn wait take about 40 s a kill at the deep end and 70 s
// at the edge (3600 / kills an hour, less the model's kill time): defaultKillGap adds the lower
// one to every kill (the worth is over kill + gap seconds), which bounds the kill rate a deep spot
// is credited with.
//
// The deaths. A bot dies about deathsAtRatioOne/ratio times an hour at a spot where it lasts ratio
// kills (ratio = die/kill, the fight model's terms): the 2227 solo stays of both halves, whatever
// their margin row, put 8.4 an hour at ratio 1.75, 6.6 at 2.25, 4.3 at 4.5, 1.2 at 10 and 0.5 at 16
// (deaths divided by the hours over ratio: 13.9 over all of them, 14.9 from ratio 2 to 12). A bot
// dead deathSeconds a death earns the rest of the hour only: its worth is cut to
// 1 - deathsAtRatioOne*deathSeconds/3600/ratio of itself (payPrice.share). A spot where it lasts no
// more than deathsAtRatioOne*deathSeconds/3600 = 3.5 kills (at the 900 s of defaultDeathSeconds) pays nothing.
//
// Escorts. At a spot whose aggressive monsters have escorts (Spot.Minions) a bot alone dies more an
// hour than the odds say: any hit calls the whole group, which shortens the time to a kill and fills
// more of the hour with fighting. At the same 14*kill/die the solo stays there of the night run
// e99e52e saw 1.34 times the deaths, those of the day run 00e21c3 1.49 times (plain spots 0.75 and
// 1.07; docs/unfamiliar-spot-deaths.md "Escort spots"). deathsAtRatioOneEscorted is the constant
// there: the night's 1.34, the lower of the two. Such a spot pays nothing at 4.75 kills or fewer. A
// party's odds keep the constant of the other spots: its two runs disagree.
//
// The share multiplies the worth, so the spots keep their order among themselves in all but the odds;
// nothing is refused: a spot that pays nothing keeps its place among those of no worth, and the
// claim's fallbacks (claimLower, the earning mode's lists) still hold it for a bot with none better,
// so no bot loses a spot it has today. KillTime has no price: the fight model stays the only bound of
// a recipe drive's hunt.
const (
	// deathsAtRatioOne is the deaths an hour of a bot that lasts one kill (see above).
	deathsAtRatioOne = 14.0
	// deathsAtRatioOneEscorted is deathsAtRatioOne of a bot alone at a spot with escorts (see above).
	deathsAtRatioOneEscorted = 19.0
	// defaultDeathSeconds is the time a death takes from a bot, in seconds: the walk back from
	// the town it respawns in (MaxTravel 20,000 at a run speed near 130 is 2.5 minutes), the rest
	// and the rebuffs at the spot (as long again), and the exp the death penalty takes, counted
	// as the time to earn it back (the rest of the fifteen minutes). An estimate, not a measure: the
	// outcomes carry no time a death takes (a regression of a stay's kills on its deaths found the
	// deaths where the kills were, not what they cost). It is the smallest of the replay's 5, 10 and
	// 15 minutes (TestReplayThinSpots) that leaves the new half's picks at the present half's
	// measured deaths an hour (within 20 %).
	defaultDeathSeconds = 900.0
	// defaultKillGap is the seconds between kills the worth adds to the model's kill time (see above).
	defaultKillGap = 40.0
)

// payPrice is what a spot's worth is paid for: the seconds a death takes (death), the seconds
// between two kills (gap) and the deaths an hour at odds of one of a bot alone at a spot with escorts
// (escorted; 0 takes deathsAtRatioOne there too). The zero value is the worth as it was: all of the
// hour spent killing, no death costing anything. A Spots has the defaults (New); the replay
// (TestReplayThinSpots) and the specs of the rule set theirs.
type payPrice struct{ death, gap, escorted float64 }

var defaultPrice = payPrice{death: defaultDeathSeconds, gap: defaultKillGap, escorted: deathsAtRatioOneEscorted}

// share is the share of its worth a spot where the bot lasts die against a kill of kill seconds
// pays after its deaths (see above): 1 for odds the model cannot judge (kill or die not above 0), 0
// at the worst.
func (p payPrice) share(kill, die float64) float64 {
	return p.shareAtOne(deathsAtRatioOne, kill, die)
}

// shareOn is share at spot sp: with the price of its escorts for a bot alone at a spot that has them.
func (p payPrice) shareOn(sp *datapack.Spot, alone bool, kill, die float64) float64 {
	atOne := deathsAtRatioOne
	if alone && p.escorted > 0 && len(sp.Minions) > 0 {
		atOne = p.escorted
	}
	return p.shareAtOne(atOne, kill, die)
}

// shareAtOne is share with atOne the deaths an hour of a bot that lasts one kill.
func (p payPrice) shareAtOne(atOne, kill, die float64) float64 {
	if kill <= 0 || die <= 0 {
		return 1
	}
	return max(0, 1-atOne*p.death/3600*kill/die)
}

// shareOf is the share of its worth sp pays a bot whose fight there is kill against die, with the
// crew it has at now.
func (s *Spots) shareOf(sp *datapack.Spot, kill, die float64, now time.Time) float64 {
	c := s.crew(now)
	return s.price.shareOn(sp, len(c.Attackers) == 0 && len(c.Healers) == 0, kill, die)
}

// killsAnHour is the kills an hour of a bot that takes kill seconds to a kill and gap more
// between two.
func killsAnHour(kill, gap float64) float64 { return 3600 / (kill + gap) }

// KillsAnHour is the kills an hour of a bot that takes kill seconds to a kill, with the time between
// kills the worth counts (the crew's hunt value, party's ClaimHunt, is the worth over it).
// 0 for a feature that is off.
func (s *Spots) KillsAnHour(kill float64) float64 {
	if !s.active() {
		return 0
	}
	return killsAnHour(kill, s.price.gap)
}

// PayShare is the share of its worth a spot pays after the bot's deaths there (payShare); 1 for a
// feature that is off. The crew's hunt value (party's ClaimHunt) is the worth times it.
func (s *Spots) PayShare(sp *datapack.Spot, now time.Time) float64 {
	if !s.active() {
		return 1
	}
	return s.payShare(sp, now)
}

// payShare is the share at sp by the bot's pack odds (packOdds, its row's margin), the odds the
// claim fits sp by: 1 when the model is off or has nothing to judge by.
func (s *Spots) payShare(sp *datapack.Spot, now time.Time) float64 {
	_, kill, die, ok := s.packOdds(sp, now)
	if !ok {
		return 1
	}
	return s.shareOf(sp, kill, die, now)
}

// allThin reports whether cands are not empty and the model judges every one of them a spot where the
// bot's deaths cost all it earns (payShare 0): the claim then takes a lower spot that pays before one
// of them (claimLowerBy).
func (s *Spots) allThin(cands []Cand, now time.Time) bool {
	if len(cands) == 0 || s.price.death <= 0 {
		return false
	}
	for _, c := range cands {
		sp := s.spotAt(c.I)
		if _, kill, die, ok := s.packOdds(sp, now); !ok || s.shareOf(sp, kill, die, now) > 0 {
			return false
		}
	}
	return true
}
