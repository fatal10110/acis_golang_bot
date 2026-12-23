package combat

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The party heal of the combat feature (the present support.go's row 3 and
// the helpers it calls): ruleHeal heals the first patient under a ready
// heal's HP percent, in or out of combat. The heal skills are the build's
// (ClassKit.Heals); every cast goes through CastOn.

// partyBuffReach is how far from the bot a party member takes its Party buff
// or heal (the present support.go's const): the members a party skill reaches.
// The party buffer's lane takes the constant over with its file.
const partyBuffReach = 1000

// supportAllowed reports whether the bot may heal or buff member id (o): the
// pvp feature's gate when it is on, else the persona's policy (a member with
// neither a PvP flag nor karma, or any with SupportFlagged).
func (c *Combat) supportAllowed(id int32, o *botclient.Object, now time.Time) bool {
	if c.hooks.SupportAllowed != nil {
		return c.hooks.SupportAllowed(id, o, now)
	}
	return c.p.PvP.MaySupport(o)
}

// partySkillHeld reports whether a party skill (a Party buff, a party heal)
// must wait at now: a party member it would land on, within partyBuffReach,
// is one the bot may not support (a flagged or karma one with the support
// gate off, its duel opponent).
func (c *Combat) partySkillHeld(now time.Time) bool {
	from := c.w.Self.Position(now)
	for id := range c.w.Party.Members {
		o := c.w.Object(id)
		if o == nil || o.Dead || horizontal2(from, o.Position(now)) > partyBuffReach*partyBuffReach {
			continue
		}
		if !c.supportAllowed(id, o, now) {
			return true
		}
	}
	return false
}

// PartySkillHeld is partySkillHeld for the features above (the rebuff row's Party
// buffs). Off: false.
func (c *Combat) PartySkillHeld(now time.Time) bool { return c != nil && c.partySkillHeld(now) }

// patients are the party members the bot supports at now, in order: the
// leader, the bot, then the others by object id. A member out of sight, dead,
// or refused by the support gate (supportAllowed) is left out.
func (c *Combat) patients(now time.Time) []int32 {
	self := c.w.Self.ObjectID
	p := &c.w.Party
	ids := []int32{self}
	others := slices.Sorted(maps.Keys(p.Members))
	if p.In() && p.LeaderID != self && slices.Contains(others, p.LeaderID) {
		ids = []int32{p.LeaderID, self}
	}
	for _, id := range others {
		if id != p.LeaderID {
			ids = append(ids, id)
		}
	}
	return slices.DeleteFunc(ids, func(id int32) bool { return id != self && !c.maySupport(id, now) })
}

// Patients is patients for the features above (the party buffer). Off: none.
func (c *Combat) Patients(now time.Time) []int32 {
	if c == nil {
		return nil
	}
	return c.patients(now)
}

// MaySupport is maySupport for the features above (the party buffer's walk to a
// member). Off: false.
func (c *Combat) MaySupport(id int32, now time.Time) bool {
	return c != nil && c.maySupport(id, now)
}

// maySupport reports whether the bot may heal or buff party member id at now:
// in sight, alive and allowed by the support gate (supportAllowed).
func (c *Combat) maySupport(id int32, now time.Time) bool {
	o := c.w.Object(id)
	return o != nil && !o.Dead && c.supportAllowed(id, o, now)
}

// healSkill is the build's first HP heal ready at now whose HP percent member
// id is under, and whose member count is; ok is false for none.
func (c *Combat) healSkill(id int32, now time.Time) (h botclient.Heal, ok bool) {
	hp, maxHP := view.Vitals(c.w, id)
	if hp <= 0 {
		return botclient.Heal{}, false
	}
	held := c.partySkillHeld(now)
	for _, h := range c.kitOf().Heals {
		if h.MP || h.Members > 0 && held {
			continue
		}
		if below(hp, maxHP, h.HP) && c.castReady(h.Skill, now) && !c.longCastHeld(h.Skill, now) && (h.Members == 0 || c.patientsUnder(h.HP, now) >= h.Members) {
			return h, true
		}
	}
	return botclient.Heal{}, false
}

// patientsUnder is how many of the patients within partyBuffReach of the bot,
// the bot included, are alive with HP under pct: those a party heal reaches.
func (c *Combat) patientsUnder(pct int, now time.Time) int {
	s := &c.w.Self
	from := s.Position(now)
	n := 0
	for _, id := range c.patients(now) {
		if o := c.w.Object(id); id != s.ObjectID && (o == nil || horizontal2(from, o.Position(now)) > partyBuffReach*partyBuffReach) {
			continue
		}
		if hp, maxHP := view.Vitals(c.w, id); hp > 0 && below(hp, maxHP, pct) {
			n++
		}
	}
	return n
}

// Heal heals member id at now when a heal is ready for its HP: a party heal is
// cast on the bot, any other on id. It reports false when none is. Off: none.
func (c *Combat) Heal(id int32, now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	h, ok := c.healSkill(id, now)
	switch {
	case !ok:
		return Action{}, false
	case h.Members > 0:
		return c.CastOn(c.w.Self.ObjectID, h.Skill, false, now), true
	}
	return c.CastOn(id, h.Skill, true, now), true
}

// RuleHeal is the rule 3 heal of the party, the row "heal": the first patient
// under a ready heal's HP percent is healed, in or out of combat. With MP
// under SitMP a bot out of combat, or sitting, leaves it to rule 6: it likely
// could not pay for the heal, and standing for it would only toggle it up and
// down against the rest. Pacing: the one cast in flight (castTimeout), the
// skill's reuse and the frame pacer. Off: no match.
func (c *Combat) RuleHeal(now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	s := &c.w.Self
	if len(c.kitOf().Heals) == 0 || (s.Sitting || !s.InCombat) && below(s.MP, s.MaxMP, c.thresholds().SitMP) {
		return Action{}, false
	}
	ids := c.patients(now)
	for _, id := range ids {
		if a, ok := c.Heal(id, now); ok {
			return a, true
		}
	}
	// A heal in flight is waited out while anyone still needs one: the heal's
	// own skill is held until its MagicSkillUse, and nothing else may retarget
	// or move the bot meanwhile.
	if (s.Casting(now) || c.CastPending(now)) && slices.ContainsFunc(ids, c.wounded) {
		return Action{}, true
	}
	return c.mpHeal(ids, now)
}

// mpHeal is RuleHeal's MP pass, after no patient got an HP heal: over the
// patients ids in their order, the first one other than the bot, alive and of
// a class that does not know Recharge (RechargeClasses), under a ready MP
// heal's MP percent gets it. A party member's MP is the party window's; it
// reports false for none.
func (c *Combat) mpHeal(ids []int32, now time.Time) (Action, bool) {
	for _, id := range ids {
		m := c.w.Party.Members[id]
		if id == c.w.Self.ObjectID || m == nil || m.HP <= 0 || slices.Contains(botclient.RechargeClasses, m.ClassID) {
			continue
		}
		for _, h := range c.kitOf().Heals {
			if h.MP && below(m.MP, m.MaxMP, h.HP) && c.castReady(h.Skill, now) && !c.longCastHeld(h.Skill, now) {
				return c.CastOn(id, h.Skill, true, now), true
			}
		}
	}
	return Action{}, false
}

// wounded reports whether member id is alive and under the HP percent of an HP
// heal the bot knows.
func (c *Combat) wounded(id int32) bool {
	hp, maxHP := view.Vitals(c.w, id)
	return hp > 0 && slices.ContainsFunc(c.kitOf().Heals, func(h botclient.Heal) bool {
		_, known := c.w.Skills[h.Skill]
		return known && !h.MP && below(hp, maxHP, h.HP)
	})
}
