package spots

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// Past the budget, a risky demand claim is not walked (#1690), nor a crowded one whose walk
// passes a spot near counts (#1703); new brain only. A demand spot is a detour for a want,
// and the walk to it ran out of refusals: the risky walks kept so ended in a death 42 to 46
// times in 100 on runs ba0b716 and 1d1635a (docs/unfamiliar-spot-deaths.md, "The risky walk
// past the budget"), the crowded ones 22 and 41 times in 100 on nights 7 and 8
// (docs/crowded-demand-walks.md). So a bot that holds a spot that fits keeps it, and else it
// takes a lower spot that pays whose walk reads neither risky nor crowded, when one is among
// the first of claimLower's order. With neither, the claim goes on as any of its sort past the
// budget (a risky one through routeSpare): no bot is left without a spot.

const (
	// routeLowerAsks is how many spots of claimLower's order are asked about for the walk
	// that replaces a demand claim past its budget: as many as a pick run asks of its own.
	routeLowerAsks = routeRefuseMax + 1
	// routeForHeld is the line's answer for a demand claim given back past its budget
	// by a bot that keeps the spot it holds, routeForLower for one given back for a lower
	// spot, and routeSafeLower the answer for that spot, taken.
	routeForHeld   = "refused: holds a spot"
	routeForLower  = "refused: for a lower spot"
	routeSafeLower = "kept: safe lower"
)

// routeFallback replaces demand claim cl (weight w), past the budget of its walk's sort
// (risky, or crowded), with no walk at all or a safe one: done is false when it has neither,
// and cl goes on. Else kept reports whether the pick goes on with the claim returned, a
// lower one.
func (s *Spots) routeFallback(cl routeClaim, w int, crowded bool) (got routeClaim, kept, done bool) {
	f, v := &s.visit.route, &s.visit
	if cl.kind != "demand" {
		return cl, false, false
	}
	if v.held {
		if held := s.spotAt(v.idx); s.spotFits(held, f.now) || s.lowerFits(held, f.now) {
			s.routeGiveBack(cl, w, routeForHeld, crowded)
			// The pick ends here, and this bot would else pick again on its next tick.
			v.retryAt = f.now.Add(spotRetry)
			return cl, false, true
		}
	}
	low, ok := s.safeLower(cl.i, w, f.now)
	if !ok {
		return cl, false, false
	}
	s.routeGiveBack(cl, w, routeForLower, crowded)
	s.logRoute(low.i, low.kind, routeSafeLower, low.walk, low.level, low.risk, low.hard, false, f.now)
	s.setWay(&low.walk, true)
	return low, true, true
}

// routeGiveBack writes the line of claim cl with answer, crowded or not, gives its place back
// and avoids its spot.
func (s *Spots) routeGiveBack(cl routeClaim, w int, answer string, crowded bool) {
	s.logRoute(cl.i, cl.kind, answer, cl.walk, cl.level, cl.risk, cl.hard, crowded, s.visit.route.now)
	s.registry().ReleaseN(cl.i, w)
	s.routeAvoidSpot(cl.i)
}

// safeLower claims, of the first routeLowerAsks spots with room in claimLower's order of the
// ones that pay, spot skip left out, the first whose walk is routed and reads neither risky
// nor crowded. A claim is asked about first (routeTake), so the bot is where it can be asked.
func (s *Spots) safeLower(skip, w int, now time.Time) (routeClaim, bool) {
	here, _ := s.routeHere(now)
	r, asked := s.registry(), 0
	cands := s.payingLower(here, now)
	for _, c := range cands {
		if asked == routeLowerAsks {
			break
		}
		if c.I == skip {
			continue
		}
		if _, ok := r.ClaimN([]int{c.I}, w); !ok {
			continue
		}
		asked++
		walk, level, risk, hard, ok := s.routeAsk(c.I, now)
		if ok && walk.routed && risk < 0 && !s.routeCrowded(&walk, int(level), now) {
			return routeClaim{i: c.I, at: candAt(cands, c.I), kind: "lower", walk: walk, level: level, risk: risk, hard: hard}, true
		}
		r.ReleaseN(c.I, w)
	}
	return routeClaim{}, false
}

// payingLower is claimLower's candidates from here that pay (lowerWorth), in its order.
func (s *Spots) payingLower(here walk.NavPoint, now time.Time) []Cand {
	cands := s.lowerCands(here, now)
	hunt := s.lowerWorth(cands, now)
	cands = slices.DeleteFunc(cands, func(c Cand) bool { return hunt[c.I] <= 0 })
	s.sortLower(cands, s.lowerTierOf(now), hunt)
	return cands
}

// lowerTierOf is the tier claimLower ranks spot i by, lower ones first: a bot that took a
// lower trip ranks by its tiers (LowerTier), and every bot by whether it lasts with the
// neighbors attacking too (readFits), each tier split in two.
func (s *Spots) lowerTierOf(now time.Time) func(int) int {
	level, tiered := int(s.w.Self.Level), s.visit.tiered
	return func(i int) int {
		sp := s.spotAt(i)
		t := 0
		if tiered {
			t = 2 * botclient.LowerTier(level, sp.MaxLevel)
		}
		if !s.readFits(sp, now) {
			t++
		}
		return t
	}
}
