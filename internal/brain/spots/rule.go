package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The rule "spot" and the handlers of the spot (ruleSpot, farmWalking, crowded
// of spots.go, reweighSpot of partyspot.go, the spot's part of the own warp).

// ready reports whether the value can play a rule: a world, a registry and the
// walker the kernel gave it.
func (s *Spots) ready() bool { return s.active() && s.registry() != nil && s.walker != nil }

// Rule is rule "spot", a rule 9 errand ahead of the persona's goal: with a spot
// registry, the bot claims a fitting spot it can walk to (pickSpot), walks there
// through the walker, moves on when it finds the spot crowded, walks back when a
// fight left it beyond the leash and outside the spot's territory (not while it
// walks around to a farm target, farmWalking), and picks a new spot once it
// outlevels its own or, sharing one past its cap, every spotRetry. At its spot
// it leaves the turn to rule "farm", which moves it on after Idle with nothing
// to fight. A bot holding none claims none while the town preparation gate holds
// it (Hooks.Preparing), and a town bot none in its town spell (Hooks.Rotate).
//
// Every move is the walker's (GoTo): one MoveBackwardToLocation per checked
// segment through the frame pacer (gateNone). A walk that ends unreachable gives
// the spot up for walkRetry, spotFailMax of them in a row wait spotRetry
// (failedWalk), and a fruitless search waits spotRetry, so a bot that cannot get
// anywhere stops sending and stops planning. It matches nothing for a feature
// that is off.
func (s *Spots) Rule(now time.Time) (botclient.Action, bool) {
	if !s.ready() {
		return botclient.Action{}, false
	}
	r, self, v := s.registry(), &s.w.Self, &s.visit
	if self.InCombat {
		return botclient.Action{}, false
	}
	if view.InBotParty(s.w, s.slot()) && !view.Leading(s.w) {
		// A member follows its leader: it never claims nor farms beside.
		return botclient.Action{}, false
	}
	if !v.farming() {
		// Ground no walk or trip leaves: nothing below, nor any errand of the
		// rules ahead, moves the bot off it, so the recall comes before the
		// gates that hold a pick.
		if a, ok := s.LeaveCutOff(now); ok {
			s.noteCutOff(now)
			return a, true
		}
	}
	if s.rotates(now) {
		// A town bot's town spell, a workshop's cycle: no spot.
		return botclient.Action{}, false
	}
	if s.earnGaveUp(now) {
		// The earning mode gave up: no spot, the bot holds in town.
		return s.holdInTown(now)
	}
	if !v.farming() && s.hooks.Preparing != nil && s.hooks.Preparing() {
		// The town preparation gate: no spot before the errands ahead stocked the
		// bot up.
		return botclient.Action{}, false
	}
	if v.farming() && s.hooks.SiegeBlocks != nil && s.hooks.SiegeBlocks(v.at, now) {
		// Its spot lies in a running battlefield it does not fight in: given back,
		// and spotOpen passes over the battlefield's spots until the siege ends
		// (docs/pvp/siege.md "Not taking part").
		s.leaveSpot()
	}
	if v.farming() && s.switchedOff(now) {
		// Its maker's monsters are gone until the day or night turns again: given
		// back, and spotOpen passes over that half.
		s.logger().Info("spot switched off by day or night, given back", "spot", s.spotAt(v.idx).Maker)
		s.leaveSpot()
	}
	if s.repicks(now) {
		s.pickSpot(now)
		// A demand claim that took a gatekeeper (#1769) starts no walk to its spot: rule
		// "travel" has the bot from the next tick.
		if v.farming() && s.hooks.TripActive != nil && s.hooks.TripActive() {
			return botclient.Action{}, true
		}
	}
	if !v.farming() {
		if v.adrift {
			// In water with no landing in reach (#971): the pick has no walk to
			// plan, so the bot reads a Scroll of Escape or asks /unstuck.
			return s.walker.LeaveWater(now)
		}
		return botclient.Action{}, false
	}
	if v.arrived {
		leash, pos := int64(s.p.Spots.Leash), self.Position(now)
		if horizontal2(pos, v.at) <= leash*leash || inTerritory(&r.Spots()[v.idx], pos) || self.Moving(now) || s.farmWalking(now) {
			return botclient.Action{}, false
		}
	}
	a, st := s.walker.GoTo(v.at, spotArrive, walk.Place, now)
	switch st {
	case walk.Walking:
		return a, true
	case walk.Unreachable:
		// The walk the abstract graph promised does not hold (blocked, desync, a
		// closed door): the walker refuses this spot for walkRetry anyway, so
		// look for another, or after spotFailMax in a row wait spotRetry first.
		s.failedWalk(now)
		return botclient.Action{}, false
	}
	if v.arrived {
		return botclient.Action{}, false
	}
	v.arrived, v.failed = true, v.failed[:0]
	if s.hooks.Arrived != nil {
		s.hooks.Arrived()
	}
	if s.hooks.Anchor != nil {
		s.hooks.Anchor(self.Position(now))
	}
	if s.hooks.StayArrive != nil {
		s.hooks.StayArrive(now)
	}
	if s.crowded(v.at, now) {
		s.moveOn(now, s.p.Spots.AvoidFor)
		return botclient.Action{}, true
	}
	return botclient.Action{}, false
}

// rotates reports whether a town spell or a workshop's cycle holds the bot
// (Hooks.Rotate, Hooks.WorkshopRotate).
func (s *Spots) rotates(now time.Time) bool {
	return s.hooks.Rotate != nil && s.hooks.Rotate(now) || s.hooks.WorkshopRotate != nil && s.hooks.WorkshopRotate(now)
}

// farmWalking reports whether the bot is under way to the stand point it fights
// its farm target from: the target lies within the leash or inside the spot's
// territory (#447), the walk to it need not (around a wall, a rock, a slope).
// Walked back to the spot from a segment's end beyond the leash, the bot set out
// again on the same walk at the next decision, back and forth with no attack
// (#269). The walk ends at the stand point, or unreachable, which blacklists the
// target (EngageWalk); the leash holds again from there.
func (s *Spots) farmWalking(now time.Time) bool {
	w, c := s.walker, s.combat
	id := c.EngageTarget()
	if id == 0 || s.hooks.FarmTarget == nil {
		return false
	}
	return (w.Purpose() == walk.Melee || w.Purpose() == walk.Ranged) && w.Status() == walk.Walking &&
		horizontal2(w.Dest(), c.EngageStand()) <= walk.SameDest*walk.SameDest && id == s.hooks.FarmTarget(now)
}

// crowded reports whether Persona.Spots.Crowd players or more stand within Leash
// of the spot's centre at, party members aside and less the other bots holding
// the spot or farming beside it: the registry's cap already counts the holders,
// so a spot under its cap is not crowded by its own holders, and the bots beside
// it went there knowing it full (SpotPolicy.Beside). A leader's own weight (its
// party) is no other bot's; a party farming there is its players and its weight
// alike.
func (s *Spots) crowded(at Point, now time.Time) bool {
	p := &s.p.Spots
	if p.Crowd <= 0 {
		return false
	}
	leash := int64(p.Leash) * int64(p.Leash)
	n := 0
	for id, o := range s.w.Objects {
		if o.Kind != botclient.KindPlayer || o.Dead || s.w.Party.Members[id] != nil {
			continue
		}
		if horizontal2(o.Position(now), at) <= leash {
			n++
		}
	}
	r := s.registry()
	return n-(r.Held(s.visit.idx)+r.Beside(s.visit.idx)-s.visit.claimWeight()) >= p.Crowd
}

// inTerritory reports whether p lies inside spot sp's territory, within its
// height band: the maker spreads its monsters over the whole territory, which
// can be far wider than the leash (oren23_2018_04 spans about 4000 by 6000), so a
// bot held at the centre would see them fought and never reach one (#447). The
// leash still bounds a spot with no territory.
func inTerritory(sp *datapack.Spot, p Point) bool {
	t := sp.Territory
	return t != nil && p.Z >= t.MinZ && p.Z <= t.MaxZ && t.Contains(datapack.Point{X: p.X, Y: p.Y})
}

// Reweigh moves the count the bot holds or farms beside to its weight in one
// step, keeping the spot: on every event (a window add or delete, the party's
// end) and slot change (the handler reweighSpot). A held count weighed up may
// pass the spot's cap; the rule then looks for room for the party (overClaimed).
func (s *Spots) Reweigh() {
	if !s.active() || s.registry() == nil || !s.visit.farming() {
		return
	}
	v := &s.visit
	old, n := v.claimWeight(), s.spotWeight()
	if n == old {
		return
	}
	s.registry().Reweigh(v.idx, v.beside, old, n)
	v.weight = n
}

// Warped is the bot's own teleport, a correction in place too: somewhere else,
// walk to the spot again (the handler spotArrived of the own warp). A Fast one is a
// correction in place, which takes the bot nowhere; any other landing of a claim
// that took a gatekeeper (byGate) drops the spots its walk from the start passed.
func (s *Spots) Warped(e facts.OwnWarp) {
	if s == nil {
		return
	}
	v := &s.visit
	v.arrived = false
	if !e.Fast && v.byGate {
		v.way, v.byGate = v.way[:0], false
	}
}

// Dry is the walker's call when LeaveWater finds the bot out of water: the pick
// that found no landing in reach is over.
func (s *Spots) Dry() {
	if s != nil {
		s.visit.adrift = false
	}
}
