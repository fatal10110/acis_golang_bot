package spots

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// visit is the bot's farming spot (rule "spot", the other half's): the type
// of botclient's spotVisit, with the fields the fit and value half reads and
// the claims write. The claim it holds is counted in the SpotRegistry. The
// brain goroutine owns it.
type visit struct {
	// idx is the spot held, when held, and at its centre on walkable ground
	// inside its territory, in the bot's SCC when it was claimed (spotPoint):
	// where the bot walks and stays.
	idx  int
	held bool
	// weight is how many places of the spot the bot took (spotWeight): 1 solo,
	// its party for a leader; the zero value is 1 (claimWeight).
	weight int
	// beside is set while the bot farms spot idx with no claim
	// (SpotPolicy.Beside); it is counted in the registry's beside counts, not
	// its held ones. held and beside are never both set.
	beside bool
	at     Point
	// lower is set while the spot held is a fallback under the bot's level
	// window (claimLower): the bot looks again every spotRetry for one of its
	// level.
	lower bool
	// tiered is set by a lower trip (lowerTrip) and cleared when the bot claims a
	// spot of its level: claimLower ranks the lower spots by the tiers the trip
	// chose its goal by (botclient.LowerTier), instead of the highest monsters
	// first (#1457).
	tiered bool
	// demand is set while the spot held is a lower spot claimed for a want
	// (demandCands, DH1): a live want claim holds it (demandHolds).
	demand bool
	// earning is set while the spot held is an earning spot (claimEarn, #527):
	// the bot looks again every spotRetry for one that fits.
	earning bool
	// arrived is set once the bot reached the spot's centre.
	arrived bool
	// ordered is when an order put the bot on the spot held (GoTo), zero for a
	// spot it claimed itself: only a later day or night change takes an ordered
	// spot from it (switchedOff).
	ordered time.Time
	// fights is the running pick's memo of the spots' pack fights, nil between
	// picks (fightMemo).
	fights *fightMemo
	// fleet is the fleet bar's state across a pick.
	fleet fleetPass
	// pack is the pack its deaths taught it to pass over.
	pack packBound
	// route is the route question's state across a pick run (pickRouted); way are the
	// aggressive spots the route to the spot held passes (routeAsk) and hazard the spots a
	// death on the way taught the bot to read risky, until a time (learnRoute); wide the
	// spots of the route of any death on the way, which a leader of bot members reads
	// risky when they are near its level (routeRisk); killer is the monster of the death
	// NoteDeath noted last.
	route routePass
	way   []int
	// byGate is set while the walk way was read on is to be replaced by a gatekeeper's
	// (#1769): the trip's landing drops way, and a trip that never teleports leaves it,
	// the bot walking there after all.
	byGate bool
	hazard kit.Holds[int]
	wide   kit.Holds[int]
	killer killer

	// toBand is whether the pick that is running may claim a spot of the band for a
	// demand party's leader, or is one for its hunt spot alone (pickSpot).
	toBand bool
	// lowPass is set while the running pick claims a party's lower fallback alone
	// (pickPartyLower).
	lowPass bool

	// retryAt is when the bot may look for a spot again after finding none.
	retryAt time.Time
	// avoid are the spots the bot moved on from, until a time.
	avoid kit.Holds[int]
	// failed are the spots of the bot's current run of walks that ended
	// unreachable (failedWalk), oldest first, each once: avoided while the run
	// lasts, until a walk arrives or no candidate is left.
	failed []int
	// earn is the earning mode's measure of its own kills and its give-up
	// (earnGaveUp, #772).
	earn earnWindow
	// why is why the bot's latest pick left it no spot (logNoSpot, #905), ""
	// after a pick that claimed one; logged and loggedAt are the reason the last
	// INFO line gave and when.
	why, logged string
	loggedAt    time.Time
	// far are the far walk's route verdicts by spot (claimFar, #915); farUnsafe
	// is set when the latest pick routed far spots and found no walk to one
	// safe.
	far       map[int]farRoute
	farUnsafe bool
	// adrift is set when the latest pick found the bot in water with no landing
	// in reach (ashore, #971): the rule gets it out another way (LeaveWater).
	adrift bool
}

// farming reports whether the bot has a spot to farm: one it holds or one it
// farms beside.
func (v *visit) farming() bool { return v.held || v.beside }

// claimWeight is how many places the spot farmed takes in the registry.
func (v *visit) claimWeight() int { return max(v.weight, 1) }

// Cand is a spot the bot may claim: its index, the walk there by the abstract
// graph (navDistance), the straight line there, and its centre on walkable
// ground (SpotPoint).
type Cand struct {
	I       int
	D, Line float64
	At      Point
}

// packBound is the pack a death at one taught the bot to pass over
// (SpotPolicy.PackShare), until a time.
type packBound struct {
	// pack is the smallest spotPack covered, above how many levels over the
	// bot its aggressive monsters stand at least.
	pack  float64
	above int
	// fast covers only the packs the bot cannot outrun: it died at one, so
	// that a flee might yet save it from a slower one. A death at a pack it
	// outran covers them all.
	fast  bool
	until time.Time
}

// covers reports whether s is a pack the bound has a bot of level that runs at
// run pass over at now.
func (k *packBound) covers(s *datapack.Spot, level int, run int32, now time.Time) bool {
	return now.Before(k.until) && s.Aggressive > 0 && spotPack(s) >= k.pack && s.AggroLevel-level >= k.above &&
		(!k.fast || s.RunSpeed >= float64(run))
}

// spotPack is how many of s's aggressive monsters a fight there likely draws:
// those of them, spread evenly over its territory, within its aggro range plus
// its clan call range of the bot, as a monster that sees the bot attacks it
// (npc hostile_target.go) and calls the members of its clan within ClanRange
// around it (npc/clan.go), and the neighbors the bot has about it there
// (Spot.NeighborCount, which is already the monsters within reach). A spot
// with no aggressive monster of its own has no pack.
func spotPack(s *datapack.Spot) float64 {
	if s.Aggressive == 0 || s.Area <= 0 {
		return 0
	}
	r := float64(s.AggroRange + s.ClanRange)
	return float64(s.Aggressive)*min(1, math.Pi*r*r/s.Area) + s.NeighborCount()
}
