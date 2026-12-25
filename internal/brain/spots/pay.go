package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// What a death costs a spot's worth (#1572). A spot's worth is the adena an hour of the
// bot's kills there; the model bounds it only by die >= margin*kill (packFits), so a spot the
// bot barely lasts at ranked by worth alone. The recipe night (run 59b103b, 2740 stays, 1000
// bots) found the bots there: the new half's solo stays sat at die/kill 3.4 at the median and
// died 3.8 times an hour, the present half's lower stays at 18 and 1.0.
//
// A bot dies about deathsAtRatioOne/ratio times an hour at a spot where it lasts ratio kills
// (ratio = die/kill, the fight model's terms): the 2227 solo stays of both halves, whatever
// their margin row, put 8.4 an hour at ratio 1.75, 6.6 at 2.25, 4.3 at 4.5, 1.2 at 10 and 0.5
// at 16 (deaths divided by the hours over ratio: 13.9 over all of them, 14.9 from ratio 2 to
// 12). A bot dead deathSeconds a death earns the rest of the hour only: its worth is cut to
// 1 - deathsAtRatioOne*deathSeconds/3600/ratio of itself (paidShare). A spot where it lasts no
// more than deathsAtRatioOne*deathSeconds/3600 = 2.3 kills pays nothing.
//
// The share multiplies the worth, so the spots keep their order among themselves in all but
// the odds; nothing is refused: a spot that pays nothing keeps its place among those of no
// worth, and the claim's fallbacks (claimLower, the earning mode's low list) still hold it for a
// bot with none better, so no bot loses a spot it has today. KillTime has no share: the fight
// model stays the only bound of a recipe drive's hunt.
const (
	// deathsAtRatioOne is the deaths an hour of a bot that lasts one kill (see above).
	deathsAtRatioOne = 14.0
	// defaultDeathSeconds is the time a death takes from a bot, in seconds: the walk back from
	// the town it respawns in (MaxTravel 20,000 at a run speed near 130 is 2.5 minutes), the rest
	// and the rebuffs at the spot (as long again), and the exp the death penalty takes, counted
	// as the time to earn it back (the rest of the ten minutes). An estimate, not a measure: the
	// outcomes carry no time a death takes (a regression of a stay's kills on its deaths found the
	// deaths where the kills were, not what they cost). The replay (TestReplayThinSpots) prices
	// 5 and 15 minutes beside it.
	defaultDeathSeconds = 600.0
)

// deathSeconds is the time a death takes (defaultDeathSeconds); a variable only so that the
// replay (TestReplayThinSpots) prices a death at 0, the picks as they were.
var deathSeconds = defaultDeathSeconds

// paidShare is the share of its worth a spot where the bot lasts die against a kill of kill
// seconds pays after its deaths (see above): 1 for odds the model cannot judge (kill or die
// not above 0), 0 at the worst.
func paidShare(kill, die float64) float64 {
	if kill <= 0 || die <= 0 {
		return 1
	}
	return max(0, 1-deathsAtRatioOne*deathSeconds/3600*kill/die)
}

// PayShare is the share of its worth a spot pays after the bot's deaths there (payShare); 1 for a
// feature that is off. The crew's hunt value (party's ClaimHunt) is the worth times it.
func (s *Spots) PayShare(sp *datapack.Spot, now time.Time) float64 {
	if !s.active() {
		return 1
	}
	return s.payShare(sp, now)
}

// payShare is paidShare at sp by the bot's pack odds (packOdds, its row's margin), the odds the
// claim fits sp by: 1 when the model is off or has nothing to judge by.
func (s *Spots) payShare(sp *datapack.Spot, now time.Time) float64 {
	_, kill, die, ok := s.packOdds(sp, now)
	if !ok {
		return 1
	}
	return paidShare(kill, die)
}

// allThin reports whether cands are not empty and the model judges every one of them a spot where the
// bot's deaths cost all it earns (payShare 0): the claim then takes a lower spot that pays before one
// of them (claimLowerBy).
func (s *Spots) allThin(cands []Cand, now time.Time) bool {
	if len(cands) == 0 || deathSeconds <= 0 {
		return false
	}
	for _, c := range cands {
		if _, kill, die, ok := s.packOdds(s.spotAt(c.I), now); !ok || paidShare(kill, die) > 0 {
			return false
		}
	}
	return true
}
