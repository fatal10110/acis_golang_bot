package spots

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// bandRefusals counts for the leader's band line (logNoBandSpot, #1373):
// how many spots of the map fit the levels lo to hi of its band by level
// (band_spots) and how many of them the pick from here refuses at each step of
// its scan. Each spot is counted once, by the first step that refuses it, in the
// order of scanCands and spotFitsBand, so with no candidate they add up to
// band_spots:
//   - held: the bot holds it (the scan looks for another);
//   - route: avoided for the walk the route question refused (routeAvoidSpot);
//   - avoided: avoided for a failed walk or a death;
//   - far: its centre is past the persona's MaxTravel and Wander in straight line
//     (only a gatekeeper trip reaches it);
//   - closed: not open now (spotOpen);
//   - covered: a pack a death taught the bot to pass over;
//   - model: the pack fight kills the bot before its margin (packOdds);
//   - member: a wide band's lowest member does not last it (bandPackFits);
//   - bars: the death breaker or the fleet's record bars it;
//   - nav: no walkable ground of it in the bot's SCC (spotPoint) or no walk to
//     it (navDistance).
//
// The claim cap has no count: with no candidate no spot got as far as a claim.
// The trip, which the pick asked for before and which planned none, is read by
// two more, outside the sum:
//   - far_fit: how many of the far spots are open, not covered and pass the
//     model (bandPackFits). The bars are not asked of them. A trip's goals may
//     also be spots counted under nav (no walk from here, but a gatekeeper may
//     land beside them), so only with both 0 has no trip a goal;
//   - gates: the gatekeepers within MaxTravel in straight line, where a trip's
//     first walk may end (trip's SearchPath); 0 is no trip from here.
//
// It asks of a spot in reach only what the scan asked of it, and of a far one
// only what reads no pick state, so it changes nothing the pick reads (the fleet
// bar records a refusal once a spot). It must run before claimOwn or leaveSpot
// change what the bot holds, and within the pick's memo, which holds the terms
// of the spots the scan and the trip's search already worked out.
//
// It returns the line's attributes, to be asked for only for a line that is
// written and before the pick's memo is closed: far_fit runs the model over the
// far spots, which nothing else in the pick need have asked, so it waits until
// then. It reads nothing claimOwn or leaveSpot change.
func (s *Spots) bandRefusals(here walk.NavPoint, now time.Time) (attrs func() []any) {
	v, p, self := &s.visit, &s.p.Spots, &s.w.Self
	lo, hi, _ := s.fitBand()
	far := max(float64(p.MaxTravel), float64(p.Wander))
	var n struct {
		spots, held, route, avoided, far, closed, covered, model, member, bars, nav, gates int
	}
	var farSpots []*datapack.Spot
	spots := s.registry().Spots()
	for i := range spots {
		sp := &spots[i]
		if !p.FitsBand(sp, lo, hi) {
			continue
		}
		n.spots++
		switch {
		case v.held && i == v.idx:
			n.held++
			continue
		case v.avoid.Held(i, now):
			if until, ok := v.route.avoided[i]; ok && until.Equal(v.avoid[i]) {
				n.route++
			} else {
				n.avoided++
			}
			continue
		case math.Sqrt(float64(horizontal2(here.At, Point{X: sp.Center.X, Y: sp.Center.Y}))) > far:
			n.far++
			farSpots = append(farSpots, sp)
			continue
		case !s.spotOpen(sp, now):
			n.closed++
			continue
		case v.pack.covers(sp, int(self.Level), self.RunSpeed, now):
			n.covered++
			continue
		case !s.bandPackFits(sp, lo, hi, now):
			if margin, kill, die, ok := s.packOdds(sp, now); ok && die < margin*kill {
				n.model++
			} else {
				n.member++
			}
			continue
		case s.deathBars(sp, now):
			n.bars++
			continue
		}
		at, ok := s.spotPoint(i, here)
		if ok {
			_, ok = s.navDistance(here, at)
		}
		if !ok {
			n.nav++
		}
	}
	if m := s.travel(); m != nil {
		reach := int64(p.MaxTravel) * int64(p.MaxTravel)
		for gi := range m.Gatekeepers() {
			if horizontal2(here.At, m.Gate(gi).At()) <= reach {
				n.gates++
			}
		}
	}
	return func() []any {
		farFit := 0
		for _, sp := range farSpots {
			if s.spotOpen(sp, now) && !v.pack.covers(sp, int(self.Level), self.RunSpeed, now) && s.bandPackFits(sp, lo, hi, now) {
				farFit++
			}
		}
		return []any{
			"band_spots", n.spots, "held", n.held, "route", n.route, "avoided", n.avoided, "far", n.far, "closed", n.closed,
			"covered", n.covered, "model", n.model, "member", n.member, "bars", n.bars, "nav", n.nav,
			"far_fit", farFit, "gates", n.gates,
		}
	}
}
