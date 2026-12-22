package combat

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// Stand point ranges of the fight's approach (docs/navigation.md, "4.
// Consumers"). An attack or a cast on a target out of range walks the bot
// straight at it, never routed (creature.go, the tracking walk), so the bot
// sends one only while that straight line is open, or the target is in range
// and in sight, and else walks to a stand point first.
const (
	// meleeStand is how far from its target a melee stand point may lie: from
	// there the server's straight approach covers the rest.
	meleeStand = 100
	// bowRange is a bow's attack range: the server's by weapon type
	// (player/character_attack.go weaponRange), not an item stat.
	bowRange = 500
	// rangedReach is the range of a cast whose skill level the travel map
	// lacks: below the common attack spell's 600.
	rangedReach = 400
	// standMargin is how far inside its reach a ranged stand point lies: the
	// walk stops within walk.Slop of it, and the target may step walk.SameDest
	// away before another one is chosen.
	standMargin = walk.Slop + walk.SameDest
	// defaultTargetHeight is a target's collision height for the sight check:
	// the server does not send a monster's.
	defaultTargetHeight = 25
)

// Reach is the range the server lets the bot attack or cast on its target
// from without walking it there first. The server adds both collision radii
// (and, to an attack, a grace of 10 or 60) to it; the bot decodes no
// collision radius, so it stays inside the bare range.
type Reach struct {
	// Rng is the range in world units; 0 is a melee attack's, or a cast that
	// must touch its target.
	Rng float64
	// Flat: the server measures it horizontally (an attack, attack/range.go
	// InPhysicalRange), else in 3D (a cast, network/magic_skill.go
	// walkToCastTarget).
	Flat bool
}

// Holds reports whether to lies strictly inside r from from, as the server's
// In2DRadius and In3DRadius check.
func (r Reach) Holds(from, to Point) bool {
	d := horizontal2(from, to)
	if !r.Flat {
		dz := int64(to.Z) - int64(from.Z)
		d += dz * dz
	}
	return float64(d) < r.Rng*r.Rng
}

// Stand is the stand point search r takes: one in sight within r less
// standMargin, or, for a range too short for that, a melee one with the
// straight line open, from where the server's approach covers the rest.
func (r Reach) Stand() (nav.StandMode, float64) {
	if rng := r.Rng - standMargin; rng > meleeStand {
		return nav.StandSight, rng
	}
	return nav.StandLine, meleeStand
}

// engageState is the stand point the fight walks to before it attacks or
// casts on target id, standFor where id stood when it was chosen, mode and
// rng the search that chose it. In a duel with no stand point passing moveOK,
// stand is zero and held is when that search ran. It is owned by the brain
// goroutine.
type engageState struct {
	id              int32
	mode            nav.StandMode
	rng             float64
	stand, standFor Point
	held            time.Time
	// skipped are the duel's stand points whose walked route failed moveOK,
	// since the search last started afresh (routeClear).
	skipped []Point
}

const (
	// duelStandRetry is how long a duel's hold for want of a stand point lasts
	// before the search runs again (the monsters around move; the opponent
	// moving walk.SameDest searches at once).
	duelStandRetry = 2 * time.Second
	// duelStandSkips is how many stand points whose walked route fails moveOK a
	// duel's chase skips before it holds for duelStandRetry.
	duelStandSkips = 3
	// duelSkipNear is how near a skipped stand point another one is skipped too:
	// its route would bend the same way.
	duelSkipNear = 100
)

// nearAny reports whether p lies within d of any of ps, in the plane.
func nearAny(p Point, ps []Point, d int64) bool {
	for _, q := range ps {
		if horizontal2(p, q) <= d*d {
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

// EngageTarget is the target the fight's stand point is for, 0 for none.
// Off: none.
func (c *Combat) EngageTarget() int32 {
	if c == nil {
		return 0
	}
	return c.engage.id
}

// EngageStand is the stand point the fight walks to, the zero point for none.
// Off: none.
func (c *Combat) EngageStand() Point {
	if c == nil {
		return Point{}
	}
	return c.engage.stand
}

// EngageWalk is the walker's packet while the bot must walk before it may
// attack or cast on id from r: the straight line to id is closed, and id is
// out of r or out of sight. The moving target is checked again at each
// decision: a stand point is chosen again once id moved walk.SameDest from
// where it stood. A target with no stand point the bot can reach is
// blacklisted for BlacklistFor, as one out of attempts. In a duel the stand
// point passes moveOK (duel ground and monster clearance,
// docs/pvp/finding.md): a point failing it is skipped like a blocked one, one
// already chosen that fails it is chosen again, and with none the bot holds
// where it stands (no walk, and no attack the server would walk for) until id
// moves or duelStandRetry passed. A hold that starts while the bot still
// walks a segment toward a point it dropped sends one move to where it
// stands first, since the server walks a sent segment to its end. In a duel
// the walked route is checked too: the walker's segment about to go out and
// the rest of its route (walk.Walker.RouteClear) must pass moveOK, else the
// stand point is skipped, the points within duelSkipNear of it with it, and
// after duelStandSkips of them the bot holds for duelStandRetry. It
// reports false when the bot may attack or cast now, and always without
// geodata (the bot acts as it would) or while Ultimate Defense holds the bot
// (immobile: no walk starts). Pacing: one walker segment per decision through
// the frame pacer (gateNone), as the walker states. Off: false.
func (c *Combat) EngageWalk(id int32, r Reach, now time.Time) (Action, bool) {
	if c == nil || c.walker == nil {
		return Action{}, false
	}
	w := c.walker.Size()
	o := c.w.Object(id)
	if w.Nav() == nil || o == nil || c.immobile(now) {
		return Action{}, false
	}
	from, to := c.w.Self.Position(now), o.Position(now)
	if w.LineOpen(from, to) {
		return Action{}, false
	}
	if r.Rng > 0 && r.Holds(from, to) && w.SightOpen(from, to, defaultTargetHeight) {
		return Action{}, false
	}
	e := &c.engage
	mode, rng := r.Stand()
	duel := c.duel().Active
	fresh := e.id != id || e.mode != mode || e.rng != rng || horizontal2(to, e.standFor) > walk.SameDest*walk.SameDest
	if fresh ||
		e.stand == (Point{}) && (!duel || e.held.IsZero() || now.Sub(e.held) >= duelStandRetry) ||
		duel && e.stand != (Point{}) && !c.moveOK(from, e.stand, now) {
		var accept func(Point) bool
		skipped := e.skipped
		if fresh || !e.held.IsZero() {
			skipped = nil
		}
		if duel {
			accept = func(p Point) bool { return c.moveOK(from, p, now) && !nearAny(p, skipped, duelSkipNear) }
		}
		st, ok := w.StandPointWhere(from, to, rng, mode, defaultTargetHeight, accept)
		switch {
		case !ok && duel:
			*e = engageState{id: id, mode: mode, rng: rng, standFor: to, held: now}
			if c.w.Self.Moving(now) {
				return c.orStay(Action{}, now), true
			}
		case !ok:
			c.unreachableTarget(id, now)
			return Action{}, true
		default:
			*e = engageState{id: id, mode: mode, rng: rng, stand: st, standFor: to, skipped: skipped}
		}
	}
	if e.stand == (Point{}) {
		return Action{}, true
	}
	purpose := walk.Melee
	if mode == nav.StandSight {
		purpose = walk.Ranged
	}
	a, st := w.GoTo(e.stand, walk.Slop, purpose, now)
	if duel && a.Kind() == botclient.ActMove && a.Walk() && !w.RouteClear(func(from, to Point) bool { return c.moveOK(from, to, now) }) {
		e.skipped = append(e.skipped, e.stand)
		e.stand = Point{}
		if len(e.skipped) >= duelStandSkips {
			e.held = now
		}
		if c.w.Self.Moving(now) {
			return c.orStay(Action{}, now), true
		}
		return Action{}, true
	}
	switch st {
	case walk.Arrived:
		return Action{}, false
	case walk.Unreachable:
		c.unreachableTarget(id, now)
		return Action{}, true
	}
	return a, true
}

// CastReach is the reach of a cast of skill at the level the bot knows it:
// its cast range from the travel map, or rangedReach when the map lacks it.
// It reports false for a negative cast range: the server casts that skill
// with no approach. Off: false.
func (c *Combat) CastReach(skill int32) (Reach, bool) {
	if c == nil {
		return Reach{}, false
	}
	r := Reach{Rng: rangedReach}
	if c.travel == nil {
		return r, true
	}
	cr, ok := c.travel.CastRanges()[datapack.SkillRef{ID: skill, Level: c.w.Skills[skill].Level}]
	switch {
	case !ok:
		return r, true
	case cr < 0:
		return Reach{}, false
	}
	return Reach{Rng: float64(cr)}, true
}

// AttackReach is the reach of the bot's attack: a bow's range while it wields
// one, else a melee attack's. Off: a melee attack's.
func (c *Combat) AttackReach() Reach {
	if c != nil && view.BowEquipped(c.w, c.travel) {
		return Reach{Rng: bowRange, Flat: true}
	}
	return Reach{}
}

// unreachableTarget blacklists id for BlacklistFor: no walk reaches a stand
// point to fight it from.
func (c *Combat) unreachableTarget(id int32, now time.Time) {
	c.blacklist.Set(id, now.Add(c.p.BlacklistFor))
	c.engage = engageState{}
}
