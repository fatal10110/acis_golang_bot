package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang/shared/skill/formulas"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// attackerWindow is how long a creature that hit the bot counts as its
// attacker after its last hit, and the longest gap between two hits of one
// streak whose damage adds up.
const attackerWindow = 10 * time.Second

// Attacker is a creature that hit the bot recently.
type Attacker struct {
	// Damage is what its current streak of hits dealt: hits no more than
	// attackerWindow apart. A hostile cast counts as a hit of 0.
	Damage int64
	// Last is its last hit.
	Last time.Time
}

// Casting reports whether the character's own cast is still in progress at
// now: until its hit, and through its cool time, which the server counts as
// casting too (cast/controller.go CastingNow), so an action sent in it is
// answered ActionFailed and run at its end.
func (s *SelfState) Casting(now time.Time) bool {
	return now.Before(s.castEnd) || now.Before(s.coolEnd)
}

// Landing reports whether the character's own cast has not hit yet at now:
// the window the PvP guards time their Esc and their hold by.
func (s *SelfState) Landing(now time.Time) bool { return now.Before(s.castEnd) }

// SkillReady reports whether the character knows the active skill id, has
// it enabled, and its reuse is over at now.
func (w *World) SkillReady(id int32, now time.Time) bool {
	s, ok := w.Skills[id]
	return ok && !s.Passive && !s.Disabled && !now.Before(w.skillReady[id])
}

// holdSkill keeps skill id from being ready before until.
func (w *World) holdSkill(id int32, until time.Time) {
	if until.After(w.skillReady[id]) {
		w.skillReady[id] = until
	}
}

// attacking reports whether id hit the bot within attackerWindow of now.
func (w *World) attacking(id int32, now time.Time) bool {
	a := w.Attackers[id]
	return a != nil && now.Sub(a.Last) <= attackerWindow
}

// hitBy records a hit of damage on the bot by id at now.
func (w *World) hitBy(id int32, damage int32, now time.Time) {
	for k, a := range w.Attackers {
		if now.Sub(a.Last) > attackerWindow {
			delete(w.Attackers, k)
		}
	}
	a := w.Attackers[id]
	if a == nil {
		a = &Attacker{}
		w.Attackers[id] = a
	}
	a.Damage += int64(max(damage, 0))
	a.Last = now
	w.lastHit = lastHit{id: id, at: now}
	if o := w.object(id); o != nil && o.Kind != KindPlayer {
		w.lastHit.npc = o.NPCID
	}
}

// applyAttack records every hit on the bot, misses included, against the
// attacker, and places the attacker where it swings from.
func (w *World) applyAttack(e Attack, now time.Time) {
	// The server stops an attacker before it swings (ai/player.go,
	// ai/attackable.go: move.Stop before DoAttack), and Pos is where it
	// stands then (attack/controller.go snapshot): exact, unlike a walk's
	// dead-reckoned end, which a pawn walk ending on its first step in range
	// misses by up to a step. The walker's next segment goes out from it.
	if m := w.motionOf(e.AttackerID); m != nil {
		*m = stopAt(e.Pos)
	}
	if e.AttackerID == w.Self.ObjectID {
		w.Self.swingEnd = now.Add(w.swingLength())
		return
	}
	for _, h := range e.Hits {
		if h.TargetID == w.Self.ObjectID {
			w.hitBy(e.AttackerID, h.Damage, now)
		}
	}
}

// applyMagicSkillUse starts the bot's own cast and its skill's reuse: the
// cast hits after the hit time (its cool time is Brain.castCool's: the world
// has no datapack), and the skill is ready again its reuse after the
// cast starts, as the server disables it at the cast's start
// (cast/controller.go chargeStart: DisableSkill(plan.ReuseKey,
// plan.ReuseDelay); #975). A cast at
// the bot by a monster counts as a hit; a player's or a summon's counts only
// when its skill is offensive, which the brain tells from the datapack
// (Brain.castSeen).
//
// Another caster stands where it casts from when the hit time proves the
// server stopped it first; the bot's own cast is stood by the brain, which
// knows whether it asked for it (Brain.standCaster).
func (w *World) applyMagicSkillUse(e MagicSkillUse, now time.Time) {
	if e.CasterID == w.Self.ObjectID {
		w.Self.castEnd, w.Self.coolEnd = now.Add(e.HitTime), time.Time{}
		w.holdSkill(e.SkillID, now.Add(e.Reuse))
		return
	}
	// A monster, folk NPC, summon, pet or player stops before a cast whose
	// template hit time is over 50 ms (ai/attackable.go thinkCast,
	// npc/folk_cast.go castOn, ai/summon.go thinkCastLocked,
	// cast/request.go stopForCast), and CasterPos is where it stands when the
	// broadcast goes out (BroadcastSkillUse reads Position then). castStopsFrom
	// is the hit time in the packet that proves the template one. Script
	// casts (cast/ai_call_skill.go CallSkill, CastUnchecked) do not stop and
	// the packet cannot tell them apart: the caster's next move corrects it.
	if o := w.object(e.CasterID); o != nil && e.HitTime >= castStopsFrom {
		o.move = stopAt(e.CasterPos)
	}
	if e.TargetID != w.Self.ObjectID {
		return
	}
	if o := w.object(e.CasterID); o != nil && o.Kind == KindNPC && !o.Summon && o.Attackable {
		w.hitBy(e.CasterID, 0, now)
	}
}

// flagged reports whether a player is PvP flagged or has karma: the players
// anyone may attack without a forced attack.
func flagged(o *Object) bool {
	return o.Kind == KindPlayer && (o.PvPFlag != 0 || o.Karma > 0)
}

// applySkillList replaces the skill set.
func (w *World) applySkillList(e SkillList) {
	clear(w.Skills)
	for _, s := range e.Skills {
		w.Skills[s.ID] = s
	}
}

// swingKind is how the held weapon swings, which sets how long a swing
// lasts (attack/controller.go DoAttack).
type swingKind uint8

const (
	// swingSingle is every other weapon and none: its hits land together,
	// halfway through (a pole's sweep too).
	swingSingle swingKind = iota
	// swingDual is dual swords and dual fists: two hits.
	swingDual
	// swingBow is one shot.
	swingBow
)

// swingKindOf is how weapon template it swings.
func swingKindOf(it datapack.Item) swingKind {
	switch {
	case charmodel.DualSwing([]datapack.Item{it}):
		return swingDual
	case it.Kind == "BOW":
		return swingBow
	}
	return swingSingle
}

// swingTime is how long a swing of a weapon of kind at attack speed pAtkSpd
// lasts, until the server stops counting the bot as attacking
// (attack/controller.go DoAttack, formulas.SwingTiming over
// formulas.TimeBetweenAttacks): both halves of the attack time for a single
// hit, three of its quarters for a dual, the whole of it for a bow. No hit
// lands later, so the guards take it for the landing too. A bow's reuse is
// not part of it: the server moves, equips and picks up through the reuse
// (finishBow), and only the next attack, which it re-runs itself, waits it
// out. An attack speed not known yet (no UserInfo) takes slowSwing, longer
// than any usual swing.
func swingTime(pAtkSpd int32, kind swingKind) time.Duration {
	if pAtkSpd <= 0 {
		return slowSwing
	}
	millis := formulas.TimeBetweenAttacks(int(pAtkSpd))
	if kind != swingBow {
		_, millis = formulas.SwingTiming(millis, kind == swingDual)
	}
	return time.Duration(millis) * time.Millisecond
}

// swingLength is swingTime of the bot's attack speed and of the weapon it
// holds, a single hit's while nothing tells the weapon (World.heldSwing).
func (w *World) swingLength() time.Duration {
	kind := swingSingle
	if w.heldSwing != nil {
		kind = w.heldSwing()
	}
	return swingTime(w.Self.PAtkSpd, kind)
}

// heldSwing is how the weapon the bot holds swings: a single hit with no
// weapon, no travel map or a template the map does not know.
func (b *Brain) heldSwing() swingKind {
	w, _ := b.wornWeapon()
	return w.swing
}

// slowSwing is the swing of an unknown attack speed: 500000/200 ms.
const slowSwing = 2500 * time.Millisecond
