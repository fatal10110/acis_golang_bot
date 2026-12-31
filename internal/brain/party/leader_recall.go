package party

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// Why a bot party's join member plans no gatekeeper trip to its leader's town
// (Trip.PlanPath answers only no), and the one way past the most common of them:
// it stands farther from every gatekeeper than the trip search walks, and a
// Scroll of Escape takes it to a town whose gatekeeper it can (#1720).

// The reasons of the line "party trip: leaving the party" (attribute reason).
const (
	noTripOff     = "no_trips"               // its persona takes no gatekeeper
	noTripKarma   = "karma"                  // a gatekeeper refuses it
	noTripReach   = "no_gatekeeper_in_reach" // none within Spots.MaxTravel of it
	noTripShunned = "gatekeeper_shunned"     // every one in reach refused it lately
	noTripTown    = "town_not_reached"       // no teleport lands in the leader's town
	noTripFare    = "fare"                   // a path, its fares over MaxPrice or the adena
	noTripWay     = "no_way"                 // gatekeepers in reach, no path by them
)

// noTrip is why one search planned nothing: fare is the path's fares (noTripFare),
// gatekeeper the distance to the nearest open one (noTripReach, -1 for none).
type noTrip struct {
	reason     string
	fare       int32
	gatekeeper int
}

// townRecall is the recall of a join member stranded out of every gatekeeper's
// reach (TripToBotLeader): due while the last decision found it so, asked when its
// Scroll of Escape went out (RecallSent), the zero time before; town is the
// leader's town it recalls for.
type townRecall struct {
	due   bool
	asked time.Time
	town  Point
}

// pending reports whether the recall asked at r.asked is still cast or awaited.
func (r townRecall) pending(w *botclient.World, now time.Time) bool {
	s := &w.Self
	return !r.asked.IsZero() && (s.Casting(now) || now.Sub(escapeWait(r.asked, s.CastEnd())) < escapeRetry)
}

// gatekeepers is the distance from at to the nearest standard gatekeeper the bot
// does not shun (-1 for none), and whether any within reach is shunned. A
// dungeon's gatekeeper stands inside it, its way out only.
func (p *Party) gatekeepers(at Point, now time.Time) (nearest int, shunned bool) {
	m := p.cfg.Travel
	nearest = -1
	for gi := range m.Gatekeepers() {
		d := int(botclient.Dist2D(at, m.Gate(gi).At()))
		if p.trip.Shunned(gi, now) {
			shunned = shunned || d <= int(p.p.Spots.MaxTravel)
			continue
		}
		if nearest < 0 || d < nearest {
			nearest = d
		}
	}
	return nearest, shunned
}

// gatekeeperInReach reports whether a gatekeeper the bot does not shun stands
// within Spots.MaxTravel of at.
func (p *Party) gatekeeperInReach(at Point, now time.Time) bool {
	d, _ := p.gatekeepers(at, now)
	return d >= 0 && d <= int(p.p.Spots.MaxTravel)
}

// whyNoTrip is why Trip.PlanPath planned no trip from here to town, hops the
// teleports left of the path it was on (Trip.Onward, read before the search).
func (p *Party) whyNoTrip(here walk.NavPoint, now time.Time, town Point, hops int) noTrip {
	switch {
	case p.trip == nil || !p.p.Has(botclient.FeatureGatekeeperTrip) || p.p.Travel.MaxPrice <= 0:
		return noTrip{reason: noTripOff}
	case p.w.Self.Karma > 0:
		return noTrip{reason: noTripKarma}
	}
	if d, shunned := p.gatekeepers(here.At, now); d < 0 || d > int(p.p.Spots.MaxTravel) {
		if shunned {
			return noTrip{reason: noTripShunned}
		}
		return noTrip{reason: noTripReach, gatekeeper: d}
	}
	if !p.landsIn(town) {
		return noTrip{reason: noTripTown}
	}
	q := trip.Query{Towns: []Point{town}, Within: botclient.StoreTownRadius, Budget: math.MaxInt32, MaxHops: hops}
	if l, ok := p.trip.SearchPath(here, now, q); ok {
		return noTrip{reason: noTripFare, fare: l.Price}
	}
	return noTrip{reason: noTripWay}
}

// landsIn reports whether a teleport of the travel map lands in town.
func (p *Party) landsIn(town Point) bool {
	m := p.cfg.Travel
	for gi := range m.Gates() {
		for _, d := range m.Gate(gi).Dests() {
			if botclient.Dist2D(d.At(), town) <= botclient.StoreTownRadius {
				return true
			}
		}
	}
	return false
}

// recallReaches reports whether a Scroll of Escape the bot carries takes it from
// from to a town it gets to town from: one in walking reach of it (onFoot, the
// leader's town itself included), else one whose gatekeepers take it there for
// fares that, with its way back (Trip.WayBack), its adena pays. The scroll lands
// in the town of the bot's region (Trip.EscapeTown).
func (p *Party) recallReaches(from, town Point) bool {
	if _, ok := p.w.Inventory.ByTemplate(scrollOfEscape); !ok {
		return false
	}
	land := p.escapeTown(from)
	if land == nil {
		return false
	}
	if p.onFoot(*land, town) {
		return true
	}
	fare, ok := p.trip.TownFare(*land, town)
	if !ok {
		return false
	}
	back, ok := p.trip.WayBack(town)
	return ok && fare+back <= view.Adena(p.w)
}

// recallToLeader is rule "follow"'s step of a stranded member's recall (townRecall):
// it stands up, waits out a cast or a stand-up, reads one Scroll of Escape and
// holds while it casts and escapeRetry after it. A member under attack reads none
// yet: the rule goes on. One UseItem a recall; the item's own gate
// (network/item_use_gate.go) is the server's.
func (p *Party) recallToLeader(now time.Time) (Action, bool) {
	s := &p.w.Self
	switch {
	case !p.follow.recall.asked.IsZero():
		return Action{}, true
	case !view.SafeToEscape(p.w, now):
		return Action{}, false
	case s.Sitting:
		return p.stand(now), true
	case s.Casting(now) || now.Sub(p.stoodAt()) < storeStandSettle:
		return Action{}, true
	}
	it, ok := p.w.Inventory.ByTemplate(scrollOfEscape)
	if !ok {
		return Action{}, false
	}
	return view.UseItemAction(it), true
}

// RecallSent is the hook of the sent list for a use of an item: the Scroll of
// Escape of a stranded member's recall went out. Off, or any other use: nothing.
func (p *Party) RecallSent(a Action, now time.Time) {
	if p == nil || a.Item() != scrollOfEscape || !p.follow.recall.due || !p.follow.recall.asked.IsZero() {
		return
	}
	p.follow.recall.asked = now
	p.info("party trip: recalling to take a gatekeeper to the leader's town", "town", p.follow.recall.town, "at", p.w.Self.Position(now))
}
