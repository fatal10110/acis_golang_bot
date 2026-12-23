package townhops

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

type (
	// Point and Destination are botclient's, named here for the signatures.
	Point       = botclient.Point
	Destination = botclient.Destination
)

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: the town policy and the features are read
	// from it when a method runs.
	Persona *botclient.Persona
	// Cfg holds the travel map and the spot registry (nil: no hop and no
	// rotation).
	Cfg *botclient.BrainConfig
	// Rand is the kernel's generator, shared with the idle drift: the draws of
	// the spells and of the destination come from it in the present brain's
	// order.
	Rand *rand.Rand
	// Trip starts the hop and holds the gatekeepers left alone; Spots gives up
	// the spot a farming spell over leaves; Status finds the town nearest the
	// bot. Each is nil when its feature is off, and its methods answer then as
	// a feature that is off.
	Trip   *trip.Trip
	Spots  *spots.Spots
	Status *status.Status
}

// TownHops is the town hops of one bot, owned by the brain's goroutine.
type TownHops struct {
	d Deps
	// farm is set during the farming spell; until is when the spell under way
	// ends, zero before the first decision (townRota).
	farm  bool
	until time.Time
	// hopAt is when the next town hop is due, zero before the first decision
	// and while a hop is planned or the rotation restarts it.
	hopAt time.Time
	// towns are the travel map's towns, read once.
	towns []Point
}

// New is the town hops of the bot d describes.
func New(d Deps) *TownHops { return &TownHops{d: d} }

// on reports whether the feature can decide: it needs the bot and its persona.
func (t *TownHops) on() bool {
	return t != nil && t.d.World != nil && t.d.Persona != nil && t.d.Cfg != nil
}

// hops reports whether the persona hops between towns: it has the feature and
// its policy sets a spell between hops (TownPolicy.HopMax).
func (t *TownHops) hops() bool {
	return t.on() && t.d.Persona.Has(botclient.FeatureTownHops) && t.d.Persona.Town.HopMax > 0
}

// rotates reports whether the bot rotates between town and farming spells: a
// persona that hops between towns and has town spells, and a brain with a spot
// registry. A workshop rotates on its own.
func (t *TownHops) rotates() bool {
	return t.hops() && t.d.Persona.Town.StayMax > 0 && t.d.Cfg.Spots != nil && !view.Workshops(t.d.Persona, t.d.Cfg.Travel)
}

// TownSpell reports whether a rotating bot is in its town spell, with no
// advance of the rotation (the status's and the party's fact). False for a bot
// that does not rotate.
func (t *TownHops) TownSpell() bool { return t.rotates() && !t.farm }

// FarmSpell reports whether a rotating bot is in its farming spell, with no
// advance (rest's fact): the rotation's flag, false before the first decision.
func (t *TownHops) FarmSpell() bool { return t != nil && t.farm }

// Town is the centre of a bot that lives in town, the idle drift's anchor
// (idleCenter): the travel map's town nearest from, for a persona that hops
// between towns with no spot registry, or a rotating one in its town spell. No
// centre for any other bot, or a bot with no town on the map.
func (t *TownHops) Town(from Point) (Point, bool) {
	if !t.hops() || !(t.d.Cfg.Spots == nil || t.TownSpell()) {
		return Point{}, false
	}
	if p := t.d.Status.NearestTown(from); p != nil {
		return *p, true
	}
	return Point{}, false
}

// Rotate advances the rotation at now and reports whether the bot is in its
// town spell. The first call starts a town spell; a town spell over starts the
// farming spell; a farming spell over with the bot in town (its supply trip
// home, a death) starts the next town spell, gives up any spot still held and
// restarts the idle spell to the next hop (PlanHop arms it at its next check),
// which the farming spell left due. False for a bot that does not rotate.
func (t *TownHops) Rotate(now time.Time) bool {
	if !t.rotates() {
		return false
	}
	p := &t.d.Persona.Town
	switch {
	case t.until.IsZero():
		t.farm, t.until = false, now.Add(t.spell(p.StayMin, p.StayMax))
	case !t.farm && !now.Before(t.until):
		t.farm, t.until = true, now.Add(t.spell(p.FarmMin, p.FarmMax))
	case t.farm && !now.Before(t.until) && t.inTown(now):
		t.farm, t.until = false, now.Add(t.spell(p.StayMin, p.StayMax))
		t.d.Spots.Leave()
		t.hopAt = time.Time{}
	}
	return !t.farm
}

// FarmNow starts a rotating bot's farming spell at now, ending its town spell
// or restarting a farming spell already over: an order to a spot is obeyed at
// once, not after the town spell, and does not send the bot home on its
// arrival. A farming spell under way goes on.
func (t *TownHops) FarmNow(now time.Time) {
	if !t.rotates() || t.farm && now.Before(t.until) {
		return
	}
	p := &t.d.Persona.Town
	t.farm, t.until = true, now.Add(t.spell(p.FarmMin, p.FarmMax))
}

// FarmOver reports whether a rotating bot's farming spell is over at now: the
// supply trip's rotation cause. It sets nothing.
func (t *TownHops) FarmOver(now time.Time) bool {
	return t.rotates() && t.farm && !now.Before(t.until)
}

// spell is a random spell between lo and hi, lo when there is no room for one
// (it draws nothing then).
func (t *TownHops) spell(lo, hi time.Duration) time.Duration {
	if hi <= lo {
		return lo
	}
	return lo + time.Duration(t.d.Rand.Int64N(int64(hi-lo)))
}

// hopSpell is a random idle spell between town hops.
func (t *TownHops) hopSpell() time.Duration {
	p := &t.d.Persona.Town
	return t.spell(p.HopMin, p.HopMax)
}

// PlanHop plans a town hop when one is due, reporting whether it did: from the
// nearest gatekeeper in walking reach with a destination in another town at a
// price the bot carries and the persona allows, to one of those destinations at
// random; a rotating bot only to one within Wander of a spot of its level. The
// idle spell to the next hop starts at the bot's first decision and again once
// the trip is over; a hop with no gatekeeper to take it waits a spell as well.
// A rotating bot hops only in its town spells, a workshop never. The trip is
// started with Trip.Begin, which the rule "travel" walks.
func (t *TownHops) PlanHop(now time.Time) bool {
	if !t.on() || t.d.Cfg.Travel == nil || !t.hops() || !t.d.Persona.Has(botclient.FeatureGatekeeperTrip) ||
		t.rotates() && t.farm || view.Workshops(t.d.Persona, t.d.Cfg.Travel) {
		// A rotating bot hops in its town spells only; a workshop never: a
		// teleport closes an open private store.
		return false
	}
	m, p := t.d.Cfg.Travel, &t.d.Persona.Town
	if t.hopAt.IsZero() {
		t.hopAt = now.Add(t.hopSpell())
		return false
	}
	if now.Before(t.hopAt) {
		return false
	}
	t.hopAt = time.Time{}
	budget := int32(min(int64(p.MaxPrice), view.Adena(t.d.World)))
	reach := int64(p.Reach) * int64(p.Reach)
	from := t.d.World.Self.Position(now)
	best, bestDist := -1, int64(math.MaxInt64)
	var bestDests []Destination
	for gi := range m.Gatekeepers() {
		g := m.Gate(gi)
		d := horizontal2(from, g.At())
		if d > reach || d >= bestDist || t.d.Trip.Shunned(gi, now) {
			continue
		}
		dests := slices.DeleteFunc(m.HopDests(g, budget), func(d Destination) bool { return !t.hopFarms(d.At()) })
		if len(dests) > 0 {
			best, bestDist, bestDests = gi, d, dests
		}
	}
	if best < 0 {
		t.hopAt = now.Add(t.hopSpell())
		return false
	}
	t.d.Trip.Begin(best, bestDests[t.d.Rand.IntN(len(bestDests))])
	return t.d.Trip.Active()
}

// hopFarms reports whether a rotating bot farms from at: a hop it takes lands
// where a spot of its level lies within reach. Every place does for a bot that
// does not rotate.
func (t *TownHops) hopFarms(at Point) bool { return !t.rotates() || t.d.Trip.FarmsNear(at) }

// inTown reports whether the bot stands in a town at now: in the town zone of a
// town of the travel map (the gatekeepers' spawns), or within
// botclient.StoreTownRadius of one. The zone carries a town past the circle
// where it reaches farther (Gludio's west part, #974); the circle still holds
// where it reaches past the zone, and for a town with no zone or a map loaded
// with none. It is not view.InTown, which is banded by height.
func (t *TownHops) inTown(now time.Time) bool {
	m := t.d.Cfg.Travel
	if m == nil {
		return false
	}
	if t.towns == nil {
		t.towns = m.Towns()
	}
	at := t.d.World.Self.Position(now)
	for _, z := range m.Zones().Towns {
		if !z.HoldsXY(at.X, at.Y) {
			continue
		}
		for _, p := range t.towns {
			if z.HoldsXY(p.X, p.Y) {
				return true
			}
		}
	}
	for _, p := range t.towns {
		if botclient.Dist2D(at, p) <= botclient.StoreTownRadius {
			return true
		}
	}
	return false
}

// horizontal2 is the squared horizontal distance between a and b.
func horizontal2(a, b Point) int64 {
	dx, dy := int64(a.X)-int64(b.X), int64(a.Y)-int64(b.Y)
	return dx*dx + dy*dy
}
