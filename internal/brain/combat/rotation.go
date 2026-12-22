package combat

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The rotation runner (docs/strategy.md, Design sections 4, 7 and 9): the
// fight casts the build's steps in four passes, combat toggles follow the
// bot's MP and its fights, the critical rule tries the heal and drain steps
// before its potions, the rest rule sits with Relax, and every buff obeys the
// stack rule. Each cast goes through the one cast path (CastOn, castStep):
// one at a time, waiting for its MagicSkillUse or castTimeout, then the
// skill's reuse, under the frame bucket.

// The pass ranks of a rotation step (Step.Rank): fight casts every
// self-target step that passes first, then the enemy sustain steps (a
// SelfHPBelow step on the target), then the attacks, then the fillers
// (Step.Filler). A test holds them to botclient's.
const (
	rankSelf = iota
	rankSustain
	rankAttack
	rankFiller
)

// Skill ids of the heals and drains the critical rule tries before its
// potions that botclient does not export.
const skillLifeDrain int32 = 1090

// critSustain are the heals and drains the critical rule tries before its
// potions (docs/strategy.md, Design section 7): Self Heal, Elemental Heal,
// Divine Heal, Battle Roar, Drain Health, Vampiric Touch and Life Drain, and
// the second professions' Life Leech (SK), Steal Essence (WC), Vampiric Claw
// (SH) and Revival (WL).
var critSustain = []int32{
	botclient.SkillSelfHeal, botclient.SkillElementalHeal, botclient.SkillDivineHeal, botclient.SkillBattleRoar,
	botclient.SkillDrainHealth, botclient.SkillVampiricTouch, skillLifeDrain,
	botclient.SkillLifeLeech, botclient.SkillStealEssence, botclient.SkillVampiricClaw, botclient.SkillRevival,
}

// RotationCast is the cast of the first step of rot, fighting id at now,
// whose gates pass and whose skill is ready, in rank order: a self-target
// step only under the stack rule (buffDue), an attack or a filler only with
// MP at the reserve or more (underReserve false), a step on the leader's
// target only on that target in a party (leaderTarget), a step on another
// attacker on one the bot is not fighting (otherCast). The attack pass first
// tries the cheapest attack that kills a nearly dead monster (finisherCast).
// Idle steps are the rebuff's. ok is false when none is; a hold (Action{},
// true) when id ran out of attempts. Off: none.
func (c *Combat) RotationCast(id int32, rot []botclient.Step, underReserve bool, now time.Time) (Action, bool) {
	if c == nil || len(rot) == 0 {
		return Action{}, false
	}
	st := c.stepState(id, rot, now)
	for pass := rankSelf; pass <= rankFiller; pass++ {
		if pass == rankAttack {
			if a, ok := c.finisherCast(id, rot, st, underReserve, now); ok {
				return a, true
			}
		}
		for _, step := range rot {
			if step.Rank() != pass {
				continue
			}
			if a, ok := c.tryStep(id, step, st, underReserve, now); ok {
				return a, true
			}
		}
	}
	return Action{}, false
}

// tryStep is the cast of step, fighting id at now with gate state st, when it
// goes: not Idle, an attack or a filler only with MP at the reserve or more,
// its gates pass, its skill is ready with its reagent carried (castReady) and
// the guards do not hold it, a self-target step only under the stack rule (on
// a skill not casterCentered, once the bot selected itself), a step on the
// leader's target only on that target, a step on another attacker on one the
// bot is not fighting, and, while Ultimate Defense holds the bot (immobile), a
// step on another only in cast range. Only an attack uses up the opener. ok is
// false when it does not.
func (c *Combat) tryStep(id int32, step botclient.Step, st kit.StepState, underReserve bool, now time.Time) (Action, bool) {
	r := step.Rank()
	if step.Idle || (r == rankAttack || r == rankFiller) && underReserve ||
		!kit.Passes(step, st) || !c.castReady(step.Skill, now) ||
		step.Target != botclient.TargetSelf && c.stepHeld(id, step.Skill, now) ||
		step.Target != botclient.TargetSelf && c.immobile(now) && !c.castInRange(id, step.Skill, now) {
		return Action{}, false
	}
	switch step.Target {
	case botclient.TargetSelf:
		self := c.w.Self.ObjectID
		if !c.buffDue(self, step.Skill, now) {
			return Action{}, false
		}
		// A skill of datapack target ONE (Mental Shield) lands on the selected
		// creature, the opponent mid-fight (server
		// handler/target/cast_rejection.go oneCastRejection): the bot selects
		// itself first and casts it once selected (sideCasting). A skill
		// without datapack data goes as it is.
		sk, ok := view.SkillData(c.w, c.travel, step.Skill)
		a := c.CastOn(self, step.Skill, ok && !casterCentered(sk.Target), now)
		if a.Kind() == botclient.ActSelect {
			c.side = sideCast{target: self, skill: step.Skill}
		}
		return a, true
	case botclient.TargetLeaderTarget:
		if !c.leaderTarget(id) {
			return Action{}, false
		}
	case botclient.TargetOtherAttacker:
		return c.otherCast(id, step.Skill, now)
	}
	return c.castStep(id, step.Skill, r == rankAttack, now), true
}

// casterCentered reports whether the server casts a skill of datapack target
// t on or around the caster whatever it has selected: the SELF, PARTY, ALLY
// and CLAN handlers ignore the selection (server
// handler/target/target_handlers_single.go selfHandler, group.go). Any other
// target (ONE, PARTY_MEMBER) takes the selected creature.
func casterCentered(t string) bool {
	switch t {
	case "SELF", "PARTY", "ALLY", "CLAN":
		return true
	}
	return false
}

// CasterCentered is casterCentered for the features above (the rebuff row's kit
// buffs).
func CasterCentered(t string) bool { return casterCentered(t) }

// leaderTarget reports whether id is the target of a TargetLeaderTarget step:
// the creature the leader last attacked while the bot assists one, any target
// while it assists no one.
func (c *Combat) leaderTarget(id int32) bool {
	if c.hooks.Assist == nil {
		return true
	}
	assisted, target := c.hooks.Assist()
	return assisted == 0 || id == target
}

// otherCast is the first step of a TargetOtherAttacker step with skill,
// fighting id at now: select the first attacker by object id that is neither
// id nor the last one a side cast went to nor one the bot is restrained from
// (Restrained), and cast skill on it once it is the target (sideCasting). ok
// is false with no such attacker.
func (c *Combat) otherCast(id, skill int32, now time.Time) (Action, bool) {
	others := slices.Sorted(slices.Values(c.Attackers(now)))
	i := slices.IndexFunc(others, func(o int32) bool { return o != id && o != c.sided && !c.Restrained(o) })
	if i < 0 {
		return Action{}, false
	}
	o := others[i]
	c.side, c.sided = sideCast{target: o, skill: skill}, o
	if c.w.Target == o {
		return c.SideCasting(o, now)
	}
	return selectAction(o, c.w.Self.Position(now)), true
}

// SideCasting is the side cast due on target t, the bot's target, at now,
// which the fight sends before it selects its own target again: a hold while a
// cast is in flight. ok is false when none is due on t, or its skill is not
// ready or t may no longer be fought (or the bot is restrained from it). A
// side cast on the bot itself is a self step of target ONE (tryStep), cast
// while its buff is still due. Off: none.
func (c *Combat) SideCasting(t int32, now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	sc := c.side
	if sc.target == 0 || sc.target != t {
		return Action{}, false
	}
	s := &c.w.Self
	if s.Casting(now) || c.CastPending(now) {
		return Action{}, true
	}
	c.side = sideCast{}
	if t == s.ObjectID {
		if !c.castReady(sc.skill, now) || !c.buffDue(t, sc.skill, now) {
			return Action{}, false
		}
		return c.CastOn(t, sc.skill, true, now), true
	}
	if !c.castReady(sc.skill, now) || !c.MayFight(t, now) || c.Restrained(t) || c.stepHeld(t, sc.skill, now) {
		return Action{}, false
	}
	return c.castStep(t, sc.skill, false, now), true
}

// Sustain is the cast of the build's first heal or drain step (critSustain, a
// SelfHPBelow step) whose gates pass and whose skill is ready at now: on the
// bot, or on its target while it may fight it and is not restrained from it
// (Restrained: no drain). ok is false when none is, or while a cast is in
// flight. Off: none.
func (c *Combat) Sustain(now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	s := &c.w.Self
	if s.Casting(now) || c.CastPending(now) {
		return Action{}, false
	}
	id, rot := c.w.Target, c.kitOf().Rotation
	st := c.stepState(id, rot, now)
	for _, step := range rot {
		if step.SelfHPBelow == 0 || !slices.Contains(critSustain, step.Skill) || !kit.Passes(step, st) ||
			!c.castReady(step.Skill, now) || c.longCastHeld(step.Skill, now) {
			continue
		}
		switch step.Target {
		case botclient.TargetSelf:
			return c.CastOn(s.ObjectID, step.Skill, false, now), true
		case botclient.TargetEnemy:
			if id == 0 || id == s.ObjectID || !c.MayFight(id, now) || c.Restrained(id) || c.stepHeld(id, step.Skill, now) {
				continue
			}
			// The server refuses a seated cast (magic_skill.go, ErrSitting):
			// stand up first, as CastOn does.
			if s.Sitting {
				return c.toggle(now), true
			}
			return c.castStep(id, step.Skill, false, now), true
		}
	}
	return Action{}, false
}

// Sustaining reports whether a heal or drain of critSustain the bot cast is
// still in flight at now: the critical rule drinks no potion over it. Off: no.
func (c *Combat) Sustaining(now time.Time) bool {
	return c != nil && (c.w.Self.Casting(now) || c.CastPending(now)) && slices.Contains(critSustain, c.castSkill)
}

// toggleSettling reports whether a cast of toggle skill went out within
// toggleSettle of now: its new state may not have reached the bot yet, and a
// second cast would undo the first.
func (c *Combat) toggleSettling(skill int32, now time.Time) bool {
	return c.toggled.Settling(skill, now)
}

// ToggleCast is the cast that switches a combat toggle of toggles at now: on
// while fighting with MP above its bound and its weapon worn (Toggle.Weapons)
// and, for a servitor toggle, its servitor out and alive (Toggle.Servitor),
// off with MP under it, with another weapon, without the servitor or out of a
// fight (docs/strategy.md, Design section 9). A toggle the bot's class does
// not regenerate the drain of (ToggleCovered, #1240) is not turned on; one
// already on follows the rules above. Each switch waits for the last one to
// settle; ok is false when none is due. Off: none.
func (c *Combat) ToggleCast(toggles []botclient.Toggle, fighting bool, now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	s := &c.w.Self
	var worn string
	if slices.ContainsFunc(toggles, func(t botclient.Toggle) bool { return len(t.Weapons) > 0 }) {
		worn, _ = c.wornKind()
	}
	for _, t := range toggles {
		on := kit.ToggleOn(c.w, t.Skill)
		armed := fighting && (len(t.Weapons) == 0 || slices.Contains(t.Weapons, worn)) && (!t.Servitor || view.LiveServitor(c.w) != nil)
		switch {
		case on && armed && !below(s.MP, s.MaxMP, t.MPAbove),
			!on && (!armed || !above(s.MP, s.MaxMP, t.MPAbove) || !botclient.ToggleCovered(s.ClassID, t.Skill, s.Level)),
			c.toggleSettling(t.Skill, now) || !c.castReady(t.Skill, now):
			continue
		}
		return c.CastOn(s.ObjectID, t.Skill, false, now), true
	}
	return Action{}, false
}

// Relax is the cast of the kit's Relax at now in place of a plain sit
// (docs/strategy.md, Design section 9): known and ready, with MP not under
// SitMP (a bot resting on MP sits plainly). ok is false when the bot sits
// plainly; a hold while a Relax cast settles. Off: sits plainly.
func (c *Combat) Relax(now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	s := &c.w.Self
	r := c.kitOf().Relax
	switch {
	case r == 0:
		return Action{}, false
	case c.toggleSettling(r, now):
		return Action{}, true
	case kit.ToggleOn(c.w, r) || !c.castReady(r, now) || below(s.MP, s.MaxMP, c.thresholds().SitMP):
		return Action{}, false
	}
	return c.CastOn(s.ObjectID, r, false, now), true
}

// SitDown sits the bot to rest at now: its combat toggles off first (the
// server refuses a toggle while seated, SystemMessage 31), then Relax, else a
// plain sit; nothing while a cast is in flight. Off: nothing.
func (c *Combat) SitDown(now time.Time) Action {
	if c == nil || c.w.Self.Casting(now) || c.CastPending(now) {
		return Action{}
	}
	if a, ok := c.ToggleCast(c.kitOf().Toggles, false, now); ok {
		return a
	}
	if a, ok := c.Relax(now); ok {
		return a
	}
	return c.toggle(now)
}

// IdleStep is the cast of the first Idle step of rot on the bot whose gates
// pass and whose skill is ready at now (Focused Force between fights). Off:
// none.
func (c *Combat) IdleStep(rot []botclient.Step, now time.Time) (Action, bool) {
	if c == nil || !slices.ContainsFunc(rot, func(s botclient.Step) bool { return s.Idle }) {
		return Action{}, false
	}
	self := c.w.Self.ObjectID
	st := c.stepState(0, rot, now)
	for _, step := range rot {
		if step.Idle && step.Target == botclient.TargetSelf && kit.Passes(step, st) && c.castReady(step.Skill, now) {
			return c.CastOn(self, step.Skill, false, now), true
		}
	}
	return Action{}, false
}

// effectsOf are patient id's effects and their levels: the bot's own, or a
// party member's; nil for neither.
func (c *Combat) effectsOf(id int32) (botclient.Buffs, map[int32]int32) {
	if id == c.w.Self.ObjectID {
		return c.w.Buffs, c.w.BuffLevels
	}
	if m := c.w.Party.Members[id]; m != nil {
		return m.Buffs, m.BuffLevels
	}
	return nil, nil
}

// buffDue reports whether the buff skill may go out on patient id at now under
// the stack rule (docs/strategy.md, Design section 4).
func (c *Combat) buffDue(id, skill int32, now time.Time) bool {
	buffs, levels := c.effectsOf(id)
	return view.BuffDue(c.w, c.p, c.travel, buffs, levels, skill, now)
}

// BuffDue is buffDue for the features above (the rebuff, the party buffer).
// Off: not due.
func (c *Combat) BuffDue(id, skill int32, now time.Time) bool {
	return c != nil && c.buffDue(id, skill, now)
}

// BuffDueWithin is BuffDue with before in place of RebuffBefore: with none,
// whether the buff is missing. Off: not due.
func (c *Combat) BuffDueWithin(id, skill int32, before time.Duration, now time.Time) bool {
	if c == nil {
		return false
	}
	buffs, levels := c.effectsOf(id)
	return view.BuffDueWithin(c.w, c.travel, buffs, levels, skill, before, now)
}

// below reports whether cur is under pct percent of maxV; never for an
// unknown maximum.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}

// above reports whether cur is over pct percent of maxV; never for an unknown
// maximum.
func above(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 > int64(maxV)*int64(pct)
}
