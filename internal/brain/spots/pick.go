package spots

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// The pick: where the bot stands, the spots it may claim from there and the
// claim of one (pickSpot, spotCands, lowerCands, candsWhere, candsNear and
// scanCands of spots.go, ashore and spotsFrom of spots_ashore.go: the swim-out
// search and its gate are the walker's).

const (
	// spotArrive is how close to a spot's centre the bot has arrived.
	spotArrive = 200
	// spotRetry is how long the bot waits to pick again after finding no spot
	// free that fits.
	spotRetry = time.Minute
	// walkRetry is how long a spot whose walk ended unreachable is avoided
	// (the walker's walkRetry).
	walkRetry = time.Minute
	// spotFailMax is how many walks to spots in a row may end unreachable
	// before the bot stops looking for spotRetry (#497): each costs a route
	// search of up to walkBudget cells, and a bot the cell planner cannot route
	// from would otherwise plan to every candidate at once.
	spotFailMax = 3
)

// pickOnce claims a spot that fits the bot's level, is not avoided and that the
// bot can walk to, in place of the one it holds (#137): within MaxTravel in
// straight line, then within Wander, the nearest by the abstract graph
// (navDistance) that no bot holds, else the nearest with room. With none, it
// looks again after spotRetry and plans a trip by gatekeeper (Hooks.PlanTrip),
// giving up the spot it holds for the trip; with no trip either and no spot of
// its level that passes the model, it falls back to the highest spot under its
// level window that does (claimLower, #446), else the trip to one (lowerTrip,
// #1425), and a bot with a death penalty
// and no such fallback that holds no spot (or an earning one) farms for adena
// (claimEarn, #527), and a mystic its row gives no nuke yet with no penalty
// that holds no spot claims a starter spot by its level alone (claimStarter,
// #777); else a bot holding no spot that fits shares, past its cap, the spot in
// Wander its bots fill least (SpotPolicy.Overflow), one with every such spot at
// its limit farms beside one (SpotPolicy.Beside, farmBeside), and one that
// holds a spot that fits keeps it. A spot in another SCC is never claimed. A
// leader of its bot party claims for its whole party (spotWeight), fits its bot
// members' band (fitBand, misfit), takes its trip with its party, with nothing
// of the band in reach and no trip falls back to its own level (claimOwn, #849),
// and gives back a spot that fits neither, but for a lower one it keeps
// (keepPartyLower); with nothing of its levels taken after every yield it takes a
// spot far under them (pickPartyLower, #1373; docs/parties/spots.md). pickSpot
// (fleet.go) runs it once, twice when the fleet bar yields, and once more for
// that lower spot.
func (s *Spots) pickOnce(now time.Time) {
	defer s.closeFights(s.openFights(now))
	w := s.walker
	here, ok := w.Locate(w.Standing(now))
	s.visit.adrift = false
	if ok {
		here, ok = s.ashore(here)
		// Without a swim speed (its stats not in yet) no search ran: the pick
		// looks again, the bot is not adrift.
		s.visit.adrift = !ok && w.Breath() > 0
	}
	if s.visit.lowPass {
		if ok {
			s.claimPartyLower(here, now, true)
		}
		return
	}
	if !ok {
		s.claimSpot(nil, now, nil)
		return
	}
	s.claimSpot(s.spotCands(here, now), now, &here)
}

// ashore is where the bot standing at here picks its spot from: here, unless it
// stands in water. The hierarchy keeps out of water and calls that ground
// isolated, so no spot lies in its SCC: a bot in water claimed none, sent no
// move and stayed in the water for good (#809). In water it is the landing the
// bot swims out to (Walker.SwimOut) in an SCC that holds a spot within its
// travel (spotsFrom): the nearest landing may be a beach cut off from the
// island, where nothing is to be claimed. The walk to the spot swims out from
// where the bot stands. False when no landing is in reach (#971): the pick
// names that case (visit.adrift) and the bot leaves the water another way
// (Walker.LeaveWater).
func (s *Spots) ashore(here walk.NavPoint) (walk.NavPoint, bool) {
	if here.M.Kind() != nav.Isolated {
		return here, true
	}
	w := s.walker.Size()
	from := toLoc(here.At)
	if !w.Nav().Water.Contains(from.X, from.Y, from.Z) {
		return here, true
	}
	// Per landing, not per SCC: an SCC as large as the island holds spots out of
	// travel from some of its shores and in travel from others.
	route, ok := w.SwimOut(from, walk.SwimFor{}, s.spotsFrom)
	if !ok {
		return walk.NavPoint{}, false
	}
	return w.Locate(fromLoc(route[len(route)-1]))
}

// spotsFrom reports whether any spot within the bot's travel of here (the
// straight line candsWhere bounds) lies in here's SCC (spotPoint), whether it
// fits the bot or not: the claim's fallbacks take spots that do not. The
// distance comes first, so only spots near here cost a spotPoint, and that is
// cached per spot and SCC.
func (s *Spots) spotsFrom(here walk.NavPoint) bool {
	p := &s.p.Spots
	far := max(float64(p.MaxTravel), float64(p.Wander))
	spots := s.registry().Spots()
	for i := range spots {
		sp := &spots[i]
		if math.Sqrt(float64(horizontal2(here.At, Point{X: sp.Center.X, Y: sp.Center.Y}))) > far {
			continue
		}
		if _, ok := s.spotPoint(i, here); ok {
			return true
		}
	}
	return false
}

// navDistance is the walking distance from from to to in world units by the
// abstract graph, every door open and nothing refined (docs/navigation.md,
// "Distances for ranking"); false when to is not in from's SCC or the search ran
// out of its budget. From ground in no abstract SCC (one way out) it is the
// straight-line distance to a to that ground reaches at all: the walker drops
// into an SCC first.
func (s *Spots) navDistance(from, to walk.NavPoint) (float64, bool) {
	h := s.walker.Nav().Hier
	if from.M.Kind() == nav.OneWayOut {
		if !h.Reachable(from.M, to.M) {
			return 0, false
		}
		return math.Sqrt(float64(horizontal2(from.At, to.At))), true
	}
	d, err := h.Distance(from.M, to.M)
	if err != nil {
		return 0, false
	}
	// Distance counts step costs: tenths of a cell.
	return float64(d) * cellSize / 10, true
}

// SpotDest is where the bot walks for spot i when it is told to go there: its
// centre on walkable ground in the bot's SCC (SpotPoint), else the centre as
// the datapack has it, which the walker finds unreachable. The zero point for
// a feature that is off or no spot i.
func (s *Spots) SpotDest(i int, now time.Time) Point {
	if !s.active() || s.walker == nil || s.Spot(i) == nil {
		return Point{}
	}
	sp := s.spotAt(i)
	if here, ok := s.walker.Locate(s.walker.Standing(now)); ok {
		if at, ok := s.spotPoint(i, here); ok {
			return at.At
		}
	}
	return Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z}
}

// spotCands are the spots that fit the bot (a leader: its bot members' band,
// fitBand) standing at here, are not avoided and lie in its SCC within Wander in
// straight line, but the one it holds.
func (s *Spots) spotCands(here walk.NavPoint, now time.Time) []Cand {
	lo, hi, _ := s.fitBand()
	return s.candsNear(here, now, func(sp *datapack.Spot, now time.Time) bool { return s.spotFitsBand(sp, lo, hi, now) })
}

// lowerCands are the spots under the bot's level window that pass the model
// (lowerFits) the bot may claim standing at here, as spotCands.
func (s *Spots) lowerCands(here walk.NavPoint, now time.Time) []Cand {
	return s.candsNear(here, now, s.lowerFits)
}

// candsWhere are the spots fit passes, as spotCands, asking fit of every spot
// the bot does not hold or avoid, whatever its distance: for a fit that learns
// something of each spot it is asked of.
func (s *Spots) candsWhere(here walk.NavPoint, now time.Time, fit func(*datapack.Spot, time.Time) bool) []Cand {
	return s.scanCands(here, now, fit, true)
}

// candsNear is candsWhere for a fit that is only a verdict: it asks the cheap
// checks first, so fit (the pack-fight model) runs only on the spots within the
// pick's straight-line reach, and never on one beyond it.
func (s *Spots) candsNear(here walk.NavPoint, now time.Time, fit func(*datapack.Spot, time.Time) bool) []Cand {
	return s.scanCands(here, now, fit, false)
}

// scanCands is the loop of candsWhere (fitFirst) and candsNear.
func (s *Spots) scanCands(here walk.NavPoint, now time.Time, fit func(*datapack.Spot, time.Time) bool, fitFirst bool) []Cand {
	v, p := &s.visit, &s.p.Spots
	far := max(float64(p.MaxTravel), float64(p.Wander))
	spots := s.registry().Spots()
	var cands []Cand
	for i := range spots {
		sp := &spots[i]
		if (v.held && i == v.idx) || v.avoid.Held(i, now) || fitFirst && !fit(sp, now) {
			continue
		}
		line := math.Sqrt(float64(horizontal2(here.At, Point{X: sp.Center.X, Y: sp.Center.Y})))
		if line > far || !fitFirst && !fit(sp, now) {
			continue
		}
		at, ok := s.spotPoint(i, here)
		if !ok {
			continue
		}
		if d, ok := s.navDistance(here, at); ok {
			cands = append(cands, Cand{I: i, D: d, Line: line, At: at.At})
		}
	}
	return cands
}

// candAt is where the bot walks for candidate spot i.
func candAt(cands []Cand, i int) Point {
	for _, c := range cands {
		if c.I == i {
			return c.At
		}
	}
	return Point{}
}
