// Package idle holds rule "idle" of the new brain (docs/new-brain.md section 1,
// layer 1; #1157), the port of botclient's ruleIdle and driftPoint: with
// nothing else to do, now and then a small move around where the bot lives, a
// turn, an emote or a sit; a bot sitting idle stands up instead.
//
// The brain's goroutine owns an Idle. The rule returns one frame, which the
// kernel's send paces (the frame bucket); nothing here sends, and a frame is
// one of the three the server takes from a player on foot: a
// MoveBackwardToLocation, a RequestActionUse (sit or stand) or a
// RequestSocialAction. Every exported method is safe on a nil receiver and
// answers as an idle that is off.
package idle

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// driftTries is how many drift points Drift draws before the drift gives up
// for a turn.
const driftTries = 4

// Hooks are the facts of the features above, which each of them sets for its
// own field when the kernel wires it. nil on a feature that is off: its
// caller checks.
type Hooks struct {
	// Town is the centre of a bot that lives in town (townhops): the travel
	// map's town nearest from, and false for none. Unset, no bot lives in town
	// and the drift stays around the anchor.
	Town func(from botclient.Point) (botclient.Point, bool)
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Rand draws the chance, the move and the angle.
	Rand *rand.Rand
	// Walker is the walker the kernel built for the brain.
	Walker *walk.Walker
	// Stand is the brain's one sit/stand toggle.
	Stand *kit.SitStand
	// Combat is the combat a turn steps through; nil while it is off, and a
	// turn then draws nothing.
	Combat *combat.Combat
	Hooks  Hooks
}

// Idle is the idle drift of one bot.
type Idle struct {
	w      *botclient.World
	p      *botclient.Persona
	rng    *rand.Rand
	walker *walk.Walker
	stand  *kit.SitStand
	combat *combat.Combat
	hooks  Hooks

	// anchor is where the idle drift stays around: where the bot logged in, landed from a
	// teleport or arrived at its spot.
	anchor botclient.Point
}

// New is the idle of the bot in d.World.
func New(d Deps) *Idle {
	return &Idle{w: d.World, p: d.Persona, rng: d.Rand, walker: d.Walker, stand: d.Stand, combat: d.Combat, hooks: d.Hooks}
}

// Hooks are the facts the features above set. Off: nil.
func (i *Idle) Hooks() *Hooks {
	if i == nil {
		return nil
	}
	return &i.hooks
}

// Start is the feature's start: the anchor is where the bot stands as the
// session starts. Off: nothing.
func (i *Idle) Start(now time.Time) {
	if i != nil {
		i.anchor = i.w.Self.Position(now)
	}
}

// Warped is the handler "anchor" of the bot's own teleport: the drift stays
// around where the server put it, a correction in place too. Off: nothing.
func (i *Idle) Warped(e facts.OwnWarp) { i.Anchor(e.Pos) }

// Anchor moves the anchor to p: where the bot arrived at its spot, or was held
// in town after the earn give-up (spots' Hooks.Anchor). Off: nothing.
func (i *Idle) Anchor(p botclient.Point) {
	if i != nil {
		i.anchor = p
	}
}

// center is where the idle drift from from stays around: the town of a bot
// that lives in town, else the anchor.
func (i *Idle) center(from botclient.Point) botclient.Point {
	if i.hooks.Town != nil {
		if t, ok := i.hooks.Town(from); ok {
			return t
		}
	}
	return i.anchor
}

// Rule is rule "idle", the last of the table: now and then a small move around
// the centre (a stroll in the open, Drift), a turn, an emote or a sit; a bot
// sitting idle stands up instead. Off: no match.
func (i *Idle) Rule(now time.Time) (botclient.Action, bool) {
	if i == nil {
		return botclient.Action{}, false
	}
	s, p := &i.w.Self, i.p
	if s.InCombat || s.Moving(now) {
		return botclient.Action{}, false
	}
	if w := i.walker; w.Purpose() == walk.Idle && w.Status() == walk.Walking && w.Dest() != (botclient.Point{}) {
		// The drift under way goes on, segment by segment.
		if a, st := w.GoTo(w.Dest(), walk.Slop, walk.Idle, now); st == walk.Walking {
			return a, true
		}
	}
	if i.rng.Float64() >= p.IdleChance {
		return botclient.Action{}, false
	}
	if s.Sitting {
		return i.stand.Action(now), true
	}
	from := s.Position(now)
	angle := i.rng.Float64() * 2 * math.Pi
	switch r := i.rng.IntN(10); {
	case r < 5:
		if to, ok := i.Drift(from, angle); ok {
			if a, st := i.walker.GoTo(to, walk.Slop, walk.Idle, now); st == walk.Walking {
				return a, true
			}
		}
		// No drift from here (no geodata, or nowhere to go): a turn, or
		// nothing when no turn step holds on the geodata.
		return i.combat.TurnAround(angle, now), true
	case r < 7:
		return i.combat.TurnAround(angle, now), true
	case r < 9 && len(p.Emotes) > 0:
		return emoteAction(p.Emotes[i.rng.IntN(len(p.Emotes))]), true
	default:
		return i.stand.Action(now), true
	}
}

// Drift is where an idle drift from from walks: a point within IdleRadius of
// the centre, first along angle, then along fresh random angles, up to
// driftTries of them. On geodata the point is ground of the bot's SCC (InSCC)
// in the open (Open: no roof, upper floor or deck over it), and, while the bot
// stands in the open within the radius, one straight checked segment away
// (SegmentOK): a drift is a stroll in the open, never a route into a building
// or round a wall (#617). A bot beyond the radius (out in the field, or just
// landed) routes back toward the centre, and a bot under a roof (logged in or
// sent indoors) routes out to the open. Without geodata the first point is
// taken as it is. Off: none.
func (i *Idle) Drift(from botclient.Point, angle float64) (botclient.Point, bool) {
	if i == nil {
		return botclient.Point{}, false
	}
	p, w := i.p, i.walker
	center := i.center(from)
	r := int64(p.IdleRadius)
	near := horizontal2(from, center) <= r*r && w.Open(from)
	for n := range driftTries {
		if n > 0 {
			angle = i.rng.Float64() * 2 * math.Pi
		}
		dist := int32(float64(p.IdleRadius) * math.Sqrt(i.rng.Float64()))
		to := offset(center, angle, dist)
		to.Z = from.Z
		to = w.InSCC(from, to)
		if w.Nav() == nil {
			return to, true
		}
		if !w.Open(to) || near && !w.SegmentOK(from, to) {
			continue
		}
		return to, true
	}
	return botclient.Point{}, false
}

// emoteAction is the social action id.
func emoteAction(id int32) botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActEmote)
	a.SetPayload(botwire.EncodeRequestSocialAction(id))
	return a
}

// offset is the point dist away from p in the horizontal direction angle.
func offset(p botclient.Point, angle float64, dist int32) botclient.Point {
	return botclient.Point{
		X: p.X + int32(math.Round(float64(dist)*math.Cos(angle))),
		Y: p.Y + int32(math.Round(float64(dist)*math.Sin(angle))),
		Z: p.Z,
	}
}

// horizontal2 is the squared horizontal distance between a and b.
func horizontal2(a, b botclient.Point) int64 {
	dx, dy := int64(a.X)-int64(b.X), int64(a.Y)-int64(b.Y)
	return dx*dx + dy*dy
}
