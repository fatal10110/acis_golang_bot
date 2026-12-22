package pvp

import (
	"math"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Area hits and bystanders (docs/pvp/guards.md "Area hits and bystanders"): an
// area skill or a pole swing hits everyone in reach the bot may attack
// without force, so it waits while one whose death could be a PK, or whose hit
// could cancel the bot's duel, stands in reach.

// Pole reach (attack/controller.go): a pole swing hits inside the 120° cone
// the bot faces, out to its attack range (a spear's 80); a pole wielder
// repositions around its target in repositionStep steps.
const (
	poleRange      = 80
	poleHalfCone   = math.Pi / 3
	repositionStep = math.Pi / 6
)

// isDamageTypes are the server's IsDamage skill types
// (model/skill/definition.go).
var isDamageTypes = map[string]bool{
	"PDAM": true, "MDAM": true, "DRAIN": true, "BLOW": true, "CPDAMPERCENT": true,
	"DEATHLINK": true, "CHARGEDAM": true, "FATAL": true, "SIGNET_CASTTIME": true,
}

// RadiusOf is the decoded collision radius of id (the bot's own for its object
// id), 0 when none was seen. Off: 0.
func (p *Pvp) RadiusOf(id int32) float64 {
	if p == nil {
		return 0
	}
	if id == p.w.Self.ObjectID {
		return p.w.Self.CollisionRadius
	}
	return p.radii[id]
}

// areaReach is skill's area for the area rule: its radius, and whether it is
// anchored on the bot (AURA) rather than on its target (AREA, a cone); ok is
// false for a skill with no area, or one the rule leaves alone: in a duel any
// offensive area skill counts, elsewhere only a damage one.
func (p *Pvp) areaReach(skill int32, now time.Time) (radius float64, aura, ok bool) {
	s, known := view.SkillData(p.w, p.travel(), skill)
	if !known || !strings.Contains(s.Target, "AREA") && !strings.Contains(s.Target, "AURA") {
		return 0, false, false
	}
	if p.InDuel(now) && !s.Offensive || !p.InDuel(now) && !isDamageTypes[s.Type] {
		return 0, false, false
	}
	return float64(s.Radius), containsAura(s.Target), true
}

func containsAura(target string) bool { return strings.Contains(target, "AURA") }

// areaHeld reports whether the bot's area step of skill at id would reach a
// bystander at now.
func (p *Pvp) areaHeld(id, skill int32, now time.Time) bool {
	radius, aura, ok := p.areaReach(skill, now)
	if !ok {
		return false
	}
	anchor := id
	if aura {
		anchor = p.w.Self.ObjectID
	}
	at, ok := p.positionOf(anchor, now)
	if !ok {
		return false
	}
	return p.Bystander(id, at, radius+p.RadiusOf(anchor), nil, now)
}

// positionOf is where id (the bot's own object id included) is at now.
func (p *Pvp) positionOf(id int32, now time.Time) (Point, bool) {
	if id == p.w.Self.ObjectID {
		return p.w.Self.Position(now), true
	}
	o := p.w.Object(id)
	if o == nil {
		return Point{}, false
	}
	return o.Position(now), true
}

// poleWielded reports whether the bot wields a pole: its weapon's datapack
// kind.
func (p *Pvp) poleWielded() bool {
	var w botclient.Worn
	for _, it := range p.w.Inventory.Items {
		w.PutEquipped(it)
	}
	weapon := w.Weapon()
	if weapon.ObjectID == 0 || p.travel() == nil {
		return false
	}
	g, ok := p.travel().Gear()[weapon.TemplateID]
	return ok && g.Tmpl().Kind == "POLE"
}

// PoleHeld reports whether a pole swing at id from where the bot stands would
// reach a bystander at now. A swing at a monster hits no player, summon or pet,
// so outside a duel only a swing at a player or summon counts: combat's
// Hooks.PoleHeld. Off: no.
func (p *Pvp) PoleHeld(id int32, now time.Time) bool {
	if p == nil {
		return false
	}
	o := p.w.Object(id)
	if o == nil || !guarded(o) && !p.InDuel(now) || !p.poleWielded() {
		return false
	}
	return p.coneHit(id, p.w.Self.Position(now), o.Position(now), now)
}

// coneHit reports whether a pole swing from from at target id standing at to
// would reach a bystander at now.
func (p *Pvp) coneHit(id int32, from, to Point, now time.Time) bool {
	face := math.Atan2(float64(to.Y-from.Y), float64(to.X-from.X))
	return p.Bystander(id, from, poleRange+p.w.Self.CollisionRadius, &face, now)
}

// Bystander reports whether anyone but target the bot's hit could harm stands
// within reach of anchor at now, reach plus its own collision radius in 3D
// (world/visibility.go rangeBody3D), and, with face set, inside the cone of
// poleHalfCone each side of that heading. Off: no.
func (p *Pvp) Bystander(target int32, anchor Point, reach float64, face *float64, now time.Time) bool {
	if p == nil {
		return false
	}
	for id, o := range p.w.Objects {
		if id == target || o.Dead || !p.bystanderCounts(id, o, now) {
			continue
		}
		pos := o.Position(now)
		if dist3(anchor, pos) > reach+p.RadiusOf(id) {
			continue
		}
		if face != nil && (pos.X != anchor.X || pos.Y != anchor.Y) {
			d := math.Abs(math.Remainder(math.Atan2(float64(pos.Y-anchor.Y), float64(pos.X-anchor.X))-*face, 2*math.Pi))
			if d > poleHalfCone {
				continue
			}
		}
		return true
	}
	return false
}

// bystanderCounts reports whether a hit on o (object id) at now is one the
// area rule avoids: in a duel any player but the opponent, any summon or pet
// and any attackable NPC (a hit on any cancels the duel); in an arena a
// karma-free player not at least arenaEdge inside the bot's arena (outside its
// party), and a karma-free summon whose owner is not; elsewhere a flagged
// karma-free player outside its party, clan and alliance, and a summon showing
// a flag and no karma.
func (p *Pvp) bystanderCounts(id int32, o *botclient.Object, now time.Time) bool {
	if p.InDuel(now) {
		switch {
		case o.Kind == botclient.KindPlayer:
			return !p.DuelFoeOf(id, now)
		case o.Summon:
			return true
		}
		return o.Kind == botclient.KindNPC && o.Attackable
	}
	if !guarded(o) || o.Karma > 0 {
		return false
	}
	if own := p.arenaAt(p.w.Self.Position(now)); own.Arena != 0 {
		w := o
		if o.Summon {
			w = p.w.Object(p.playerNamed(p.owners[id]))
		} else if view.PartyMate(p.w, id) {
			return false
		}
		if w == nil {
			return true
		}
		at := p.arenaAt(w.Position(now))
		return at.Arena != own.Arena || at.Edge < arenaEdge
	}
	if o.Summon {
		return o.PvPFlag != 0
	}
	return o.PvPFlag != 0 && !view.PartyMate(p.w, id) && !p.clanMate(id)
}

// poleStand is the pole wielder's last reposition: the target it was for, the
// stand point and when it went out.
type poleStand struct {
	target int32
	at     Point
	sent   time.Time
}

// PoleReposition walks a pole wielder whose swing at id would reach a
// bystander to a stand point in range with none in its cone toward id, trying
// repositionStep steps around id from the nearest, each holding on the
// geodata and on duel ground; with none it holds. A new stand point goes out
// only once the bot reached the last or a swing time passed. It holds while
// Ultimate Defense holds the bot (immobile). One MoveBackwardToLocation per
// call, through the kernel's frame pacer: combat's Hooks.PoleReposition. Off:
// nothing.
func (p *Pvp) PoleReposition(id int32, now time.Time) Action {
	if p == nil {
		return Action{}
	}
	o := p.w.Object(id)
	if o == nil || view.Immobile(p.w, now) {
		return Action{}
	}
	from, to := p.w.Self.Position(now), o.Position(now)
	st := &p.stand
	if st.target == id && p.w.Self.Moving(now) && now.Sub(st.sent) < p.w.SwingLength() {
		return Action{}
	}
	ring := float64(poleRange) + p.w.Self.CollisionRadius + p.RadiusOf(id) - 10
	ring = max(min(ring, math.Sqrt(float64(dist2(from, to)))), p.w.Self.CollisionRadius+p.RadiusOf(id))
	base := math.Atan2(float64(from.Y-to.Y), float64(from.X-to.X))
	for k := 1; k <= 6; k++ {
		for _, sign := range [2]float64{1, -1} {
			pt := offset(to, base+sign*float64(k)*repositionStep, int32(math.Round(ring)))
			if p.coneHit(id, pt, to, now) || !p.MoveOK(from, pt, now) {
				continue
			}
			if p.walker.Nav() != nil && !(p.walker.SegmentOK(from, pt) && p.walker.SegmentOK(pt, from)) {
				continue
			}
			*st = poleStand{target: id, at: pt, sent: now}
			return moveAction(pt, from)
		}
	}
	return Action{}
}

// offset is the point dist away from pt in the horizontal direction angle.
func offset(pt Point, angle float64, dist int32) Point {
	return Point{
		X: pt.X + int32(math.Round(float64(dist)*math.Cos(angle))),
		Y: pt.Y + int32(math.Round(float64(dist)*math.Sin(angle))),
		Z: pt.Z,
	}
}

// moveAction is one MoveBackwardToLocation from from to to.
func moveAction(to, from Point) Action {
	var a Action
	a.SetKind(botclient.ActMove)
	a.SetPayload(botwire.EncodeMoveBackwardToLocation(to, from))
	return a
}

// dist2 is the squared horizontal distance between a and b.
func dist2(a, b Point) int64 {
	dx, dy := int64(a.X)-int64(b.X), int64(a.Y)-int64(b.Y)
	return dx*dx + dy*dy
}

// dist3 is the 3D distance between a and b.
func dist3(a, b Point) float64 {
	dz := float64(a.Z) - float64(b.Z)
	return math.Sqrt(float64(dist2(a, b)) + dz*dz)
}

// CastInRange reports whether the bot's cast of skill reaches id from where it
// stands at now; a skill cast with no approach always does: combat's
// Hooks.CastInRange. Off: yes.
func (p *Pvp) CastInRange(id, skill int32, now time.Time) bool {
	if p == nil {
		return true
	}
	r, approach := p.combat.CastReach(skill)
	return !approach || p.inReach(id, r.Rng, now)
}

// StepHeld reports whether the guards hold the bot's step of skill on id at
// now: a step out of range while the duel follow holds the bot where it
// stands, an area step with a bystander in reach, a step the pole's bystander
// rule holds, or a damage step the flag guard or the arena edge holds (the
// guards' DamageHeld, which is not on until that third lands): combat's
// Hooks.StepHeld. Off: no.
func (p *Pvp) StepHeld(id, skill int32, now time.Time) bool {
	if p == nil {
		return false
	}
	if p.hooks.DuelHeld != nil && p.hooks.DuelHeld(id, now) && !p.CastInRange(id, skill, now) {
		return true
	}
	if p.areaHeld(id, skill, now) {
		return true
	}
	if !p.damageStep(skill) {
		return false
	}
	if s, _ := view.SkillData(p.w, p.travel(), skill); s.NextActionAttack && p.PoleHeld(id, now) {
		return true
	}
	return p.hooks.DamageHeld != nil && p.hooks.DamageHeld(id, skill, now)
}

// damageStep reports whether skill is a damage step (docs/pvp/guards.md): an
// IsDamage skill or one the server follows with a swing (NextActionAttack),
// and a skill with no datapack entry, which may be either.
func (p *Pvp) damageStep(skill int32) bool {
	s, ok := view.SkillData(p.w, p.travel(), skill)
	return !ok || isDamageTypes[s.Type] || s.NextActionAttack
}
