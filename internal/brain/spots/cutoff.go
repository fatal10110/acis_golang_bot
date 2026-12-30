package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// cutOff is the latest verdict of CutOff: the point it was asked about and the
// answer. A bot cut off stands, so the search runs once for it.
type cutOff struct {
	known, off bool
	at         Point
}

// CutOff reports whether the bot stands on dry ground from which the abstract
// graph reaches no gatekeeper, and no spot lies within the pick's reach
// (#1678): a closed pocket, an island in the water, a basin only the sea leads
// into. No walk and no trip starts there, whatever the bot's level or adena, so
// only a recall takes it off. The verdict is a fact of the ground: price and the
// model play no part. A bot in water swims out instead (ashore,
// Walker.LeaveWater). False for a feature that is off, without navigation, a
// travel map or a spot registry, and off the navigation.
func (s *Spots) CutOff(now time.Time) bool {
	if !s.active() || s.walker == nil || s.registry() == nil || s.travel() == nil {
		return false
	}
	w := s.walker.Size()
	if w.Nav() == nil || w.InWater(now) {
		return false
	}
	here, ok := w.Locate(w.Standing(now))
	if !ok {
		return false
	}
	if !s.cut.known || s.cut.at != here.At {
		s.cut = cutOff{known: true, at: here.At, off: !s.wayFrom(here)}
	}
	return s.cut.off
}

// wayFrom reports whether a gatekeeper is reachable from here, one way drops
// included, or a spot within the pick's straight-line reach is walkable,
// whether the bot's trip search or pick would take it or not. The gatekeepers
// come first: the first of them answers for ordinary ground.
//
// Cost: a gatekeeper's place is located once for the process
// (Hierarchy.LocatePlace), and a spot's point once for its SCC in the shared
// registry, the points the pick itself asks for (spotsFrom). No place beyond the
// reach is located: asking every spot of the map took 34 s on the owner's
// geodata.
func (s *Spots) wayFrom(here walk.NavPoint) bool {
	return s.gateFrom(here) || s.spotsFrom(here)
}

// gateFrom reports whether a gatekeeper is reachable from here, one way drops
// included.
func (s *Spots) gateFrom(here walk.NavPoint) bool {
	h, m := s.walker.Size().Nav().Hier, s.travel()
	for gi := range m.Gates() {
		if at, ok := s.locatePlace(m.Gate(gi).At()); ok && h.Reachable(here.M, at.M) {
			return true
		}
	}
	return false
}

// WayFrom reports whether ground here has a way out, the walker's
// Hooks.WayFrom (#1684): wayFrom, true for a feature that cannot tell (off,
// without a spot registry or a travel map).
func (s *Spots) WayFrom(here walk.NavPoint) bool {
	return !s.judges() || s.wayFrom(here)
}

// GateFrom reports whether a gatekeeper is reachable from here, the walker's
// Hooks.GateFrom: where the walk off ground with no way may land (#1684); true
// for a feature that cannot tell.
func (s *Spots) GateFrom(here walk.NavPoint) bool {
	return !s.judges() || s.gateFrom(here)
}

// judges reports whether the feature can tell ground with a way from ground
// without one.
func (s *Spots) judges() bool {
	return s.active() && s.walker != nil && s.registry() != nil && s.travel() != nil
}

// Leaving reports whether the bot is on its way off cut off ground
// (Walker.Leaving).
func (s *Spots) Leaving() bool { return s.active() && s.walker != nil && s.walker.Leaving() }

// noteCutOff records cut off ground as why the bot holds no spot (Status.NoSpot)
// and logs it once per noSpotLogEvery, as logNoSpot does.
func (s *Spots) noteCutOff(now time.Time) {
	v, self := &s.visit, &s.w.Self
	v.why = noSpotCutOff
	if v.why == v.logged && now.Sub(v.loggedAt) < noSpotLogEvery {
		return
	}
	v.logged, v.loggedAt = v.why, now
	s.logger().Info(v.why, "char_level", self.Level, "class", self.ClassID, "adena", view.Adena(s.w))
}

// LeaveCutOff takes a bot standing on cut off ground off it
// (Walker.LeaveGround); nothing for any other, and nothing while it moves. The
// spot rule asks it for a solo bot that holds no spot, rule "follow" for a
// member whose walk to its leader ended unreachable. A walk off it under way
// (Walker.Leaving) goes on whatever the ground: it swims, where CutOff is
// false, and no pick or walk to a leader takes its turn until it lands.
func (s *Spots) LeaveCutOff(now time.Time) (botclient.Action, bool) {
	if s.Leaving() {
		return s.walker.LeaveGround(now)
	}
	if !s.active() || s.w.Self.Moving(now) || !s.CutOff(now) {
		return botclient.Action{}, false
	}
	return s.walker.LeaveGround(now)
}
