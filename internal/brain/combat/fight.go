package combat

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// attackAction is the attack on id: a click, or the forced attack of a player
// not attackable without force.
func attackAction(id int32, from Point, forced bool) Action {
	var a Action
	a.SetKind(botclient.ActAttack)
	a.SetObject(id)
	if forced {
		a.SetPayload(botwire.EncodeAttackRequest(id, from))
	} else {
		a.SetPayload(botwire.EncodeAction(id, from))
	}
	return a
}

// mayFlee reports whether a run away at now could end the fight: always, but
// with FleeOutrun while a live creature attacking the bot runs as fast as it or
// faster.
func (c *Combat) mayFlee(now time.Time) bool { return view.MayFlee(c.w, c.p, now) }

// unfought is the hardest hitter among the live creatures attacking the bot at
// now that it blacklisted, or 0 when there is none. A player the PvP policy
// leaves alone is not one, holding is that policy's answer, but while the bot
// has karma: then any attacker MayFight refuses is one, hits and hostile casts
// alike, and the bot flees it (docs/pvp/karma.md "With karma"). What MayFight
// refuses is mayFightKind's: without pvp's Fight the fallback's.
func (c *Combat) unfought(now time.Time) int32 {
	var (
		id     int32
		damage int64
	)
	for k, a := range c.w.Attackers {
		o := c.w.Object(k)
		if o == nil || o.Dead || !c.w.Attacking(k, now) {
			continue
		}
		refused := !c.mayFightKind(k, o, now)
		karma := c.w.Self.Karma > 0 && refused
		if !karma && !c.blacklist.Held(k, now) {
			continue
		}
		// A summon MayFight refuses is held off, not fled, while the bot has no
		// karma (docs/pvp/targets.md "Summons and pets").
		if o.Summon && c.w.Self.Karma == 0 && refused {
			continue
		}
		if id == 0 || a.Damage > damage || a.Damage == damage && k < id {
			id, damage = k, a.Damage
		}
	}
	return id
}

// restrainOther is the cast of the kit's first step on another attacker
// (TargetOtherAttacker: Dryad Root) that goes at now, the bot fleeing id: an
// outnumbered healer roots or sleeps the second attacker before it leaves
// (owner decision on #975), once per attacker (otherCast). It holds while that
// cast is in flight on the attacker it selected, so the flee's move does not
// cut it. The MP reserve does not hold it: the bot is leaving the fight. ok is
// false with no such step that goes.
func (c *Combat) restrainOther(id int32, now time.Time) (Action, bool) {
	other := slices.DeleteFunc(slices.Clone(c.kitOf().Rotation), func(st botclient.Step) bool { return st.Target != botclient.TargetOtherAttacker })
	if len(other) == 0 {
		return Action{}, false
	}
	if a, ok := c.SideCasting(c.w.Target, now); ok {
		return a, true
	}
	if t := c.w.Target; t != 0 && t == c.sided && (c.w.Self.Casting(now) || c.CastPending(now)) {
		return Action{}, true
	}
	return c.RotationCast(id, other, false, now)
}

// knowsNuke reports whether the character knows the skill of one of rot's
// attack steps as an active skill: a caster that knows none melees whatever its
// Melee policy, as before its row (a mystic seeded or trained without its
// nukes would otherwise stand by while its leader fights).
func (c *Combat) knowsNuke(rot []botclient.Step) bool {
	return slices.ContainsFunc(rot, func(st botclient.Step) bool {
		s, ok := c.w.Skills[st.Skill]
		return ok && !s.Passive && st.Rank() == rankAttack
	})
}

// Fight attacks id: cast a side cast due on the selected attacker
// (SideCasting) or select id, switch a combat toggle that is due (ToggleCast),
// then cast the first ready step of the build's rotation whose gates pass
// (RotationCast: self-target steps, sustain, then attacks with MP at MPReserve
// or more; Hooks.PvPCast's PvP order against a player), or click it once for
// melee as the kit's Melee policy allows, side stepping when stuck. Either goes
// out only while the straight line to id is open, else the bot walks to a stand
// point first (EngageWalk). A target out of attempts is blacklisted instead.
// While Ultimate Defense holds the bot (immobile) no walk starts: no stand
// point, chase or side step. Nothing goes out at a monster the bot is
// restrained from (Restrained, D59): no select, cast, servitor order or swing.
// Pacing: one frame per decision through the frame pacer; a cast waits for its
// MagicSkillUse (castTimeout) and the skill's reuse; an attack is clicked once
// (engaged) and the side step waits stuckAfter. Off: nothing.
func (c *Combat) Fight(id int32, now time.Time) Action {
	if c == nil {
		return Action{}
	}
	return c.fight(id, now)
}

func (c *Combat) fight(id int32, now time.Time) Action {
	if c.Restrained(id) {
		return Action{}
	}
	s := &c.w.Self
	from := s.Position(now)
	if c.hooks.PkFightBack != nil {
		c.hooks.PkFightBack(id, now)
	}
	if t := c.w.Target; id != t {
		if a, ok := c.SideCasting(t, now); ok {
			return a
		}
		if c.engaged != 0 && c.engaged == t && !c.MayFight(t, now) {
			return c.disengage(now)
		}
		if c.hooks.SelectPending != nil && c.hooks.SelectPending(id, now) {
			return Action{}
		}
		return selectAction(id, from)
	}
	// The servitor goes first onto the bot's target (docs/servitors.md section
	// 2); its order does not wait for a cast in flight.
	if c.hooks.ServitorOrder != nil {
		if a, ok := c.hooks.ServitorOrder(id, now); ok {
			return a
		}
	}
	if s.Casting(now) || c.CastPending(now) {
		return Action{}
	}
	forced := c.forced(id, now)
	kt, th := c.kitOf(), c.thresholds()
	// An MP rest the party's gap holds off: as under the reserve, no toggle on,
	// and no rotation unless a monster is on the bot (RestWithheld).
	withheld := c.hooks.RestWithheld != nil && c.hooks.RestWithheld(now)
	if a, ok := c.ToggleCast(kt.Toggles, !withheld, now); ok {
		return a
	}
	if kt.ServitorLead && c.opened != id && c.engaged != id && c.hooks.ServitorLeading != nil && c.hooks.ServitorLeading(id, now) {
		// The servitor takes the monster's hate first.
		return Action{}
	}
	underReserve := withheld || below(s.MP, s.MaxMP, th.MPReserve)
	cast := c.RotationCast
	if o := c.w.Object(id); o != nil && o.Kind == botclient.KindPlayer && c.hooks.PvPCast != nil {
		// Against a player: the PvP layer over the row (docs/pvp/layer.md, D35),
		// for every preset.
		cast = c.hooks.PvPCast
	}
	if !withheld || len(c.Attackers(now)) > 0 {
		// orderAgainst leaves a player's row as it is.
		if a, ok := cast(id, c.orderAgainst(id, kt.Rotation), underReserve, now); ok {
			return a
		}
	}
	if !kt.Melee.Allows(underReserve, !c.w.Party.In()) && c.knowsNuke(kt.Rotation) {
		return Action{}
	}
	r := c.AttackReach()
	// The guards (docs/pvp/guards.md): a pole wielder whose swing would reach a
	// bystander repositions or holds; no swing the flag guard, the arena edge or
	// the duel follow holds.
	if c.hooks.PoleHeld != nil && c.hooks.PoleHeld(id, now) {
		if c.hooks.PoleReposition == nil {
			return Action{}
		}
		return c.hooks.PoleReposition(id, now)
	}
	if c.hooks.SwingHeld != nil && c.hooks.SwingHeld(id, now) {
		return Action{}
	}
	if c.immobile(now) && !c.meleeInRange(id, now) {
		// Ultimate Defense: no chase, a move would only idle the bot.
		return Action{}
	}
	if c.engaged != id {
		if c.exhausted(id, now) {
			return Action{}
		}
		if a, walk := c.EngageWalk(id, r, now); walk {
			return a
		}
		return attackAction(id, from, forced)
	}
	if s.Moving(now) {
		// The server chases the target as it moves; one that stepped into water
		// would pull the bot in past its breath (#884): walk to a dry stand
		// point instead, or give the target up and stop where the bot stands.
		if o := c.w.Object(id); o != nil && c.walker != nil && c.walker.Size().ChaseWet(s.Position(now), o.Position(now)) {
			if a, walk := c.EngageWalk(id, r, now); walk {
				return c.orStay(a, now)
			}
		}
		c.progressAt = now
		return Action{}
	}
	// The target moved where the straight line to it is closed: walk to a new
	// stand point (the move drops the attack; it goes out again from there).
	if a, walk := c.EngageWalk(id, r, now); walk {
		return a
	}
	if now.Sub(c.progressAt) >= stuckAfter && !c.immobile(now) {
		return c.sideStep(id, now)
	}
	return Action{}
}

// meleeInRange is Hooks.MeleeInRange: false without pvp.
func (c *Combat) meleeInRange(id int32, now time.Time) bool {
	return c.hooks.MeleeInRange != nil && c.hooks.MeleeInRange(id, now)
}
