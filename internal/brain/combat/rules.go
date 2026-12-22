package combat

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The rows of the combat feature in the play table (docs/new-brain.md section
// 3): critical (rule 3, the survival rule), outnumbered (rule 4) and attacked
// (rule 5), and heal (support.go). Each is supplied under its name by the
// kernel's entry and runs on the brain's goroutine, with the present brain's
// bodies. A row of a feature above reads that feature's fact (Hooks), a nil one
// being the feature off.

func (c *Combat) escaping(now time.Time) bool {
	return c.hooks.Escaping != nil && c.hooks.Escaping(now)
}

func (c *Combat) inOlympiad(now time.Time) bool {
	return c.hooks.InOlympiad != nil && c.hooks.InOlympiad(now)
}

// drinkPotion is the persona's first potion carried, once the potions' reuse
// has run out at now since the bot drank any of them; false when none is.
func (c *Combat) drinkPotion(now time.Time) (Action, bool) {
	return view.DrinkPotion(c.w, c.p.Potions, c.UsedAt, now)
}

// RuleCritical is the row "critical", rule 3: in combat with HP critical, cast
// a ready heal or drain step whose gates pass (Sustain, standing up first),
// else drink a potion whose reuse has run out, else heal itself (Heal), else
// flee away from the target unless FleeOutrun holds it in the fight (mayFlee),
// which leaves the turn to the fight rules. With two or more attackers on the
// bot and HP under CrowdedHP it heals or drains, else drinks a potion, early,
// standing, and leaves the turn to the next rules when none is ready. No potion
// goes out over a heal or drain in flight (Sustaining), and no heal or drain
// during a recall (Hooks.Escaping). Against a player it fights (Hooks.PvPFoe)
// it does not flee: the PvP layer's break-off decides (docs/pvp/layer.md). Nor
// in a duel, which never kills: a run would stray from the other side and
// cancel it (duel/duel.go disturbed), as a party duel's defeated member, frozen
// at 1 HP until its side's end, would; nor in an Olympiad match. The potions'
// reuse is view.PotionReuse, read from the record of the UseItems sent
// (ItemSent). Pacing: one frame per decision through the frame pacer. Off: no
// match.
func (c *Combat) RuleCritical(now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	s := &c.w.Self
	if !s.InCombat {
		return Action{}, false
	}
	th := c.thresholds()
	esc := c.escaping(now)
	if !below(s.HP, s.MaxHP, th.CriticalHP) {
		if s.Sitting || !below(s.HP, s.MaxHP, th.CrowdedHP) || len(c.Attackers(now)) < 2 {
			return Action{}, false
		}
		if !esc {
			if a, ok := c.Sustain(now); ok {
				return a, true
			}
			if c.Sustaining(now) {
				return Action{}, true
			}
		}
		return c.drinkPotion(now)
	}
	if !esc {
		if a, ok := c.Sustain(now); ok {
			return a, true
		}
		if c.Sustaining(now) {
			return Action{}, true
		}
	}
	if !s.Sitting {
		if a, ok := c.drinkPotion(now); ok {
			return a, true
		}
	}
	if esc {
		// A heal or a run away sent mid-recall would run after the teleport
		// (ruleEscape); the potion above does not wait.
		return Action{}, true
	}
	if a, ok := c.Heal(s.ObjectID, now); ok {
		return a, true
	}
	pvpFoe := c.hooks.PvPFoe != nil && c.hooks.PvPFoe(now)
	if !c.mayFlee(now) || pvpFoe || c.duel().Active || c.inOlympiad(now) {
		return Action{}, false
	}
	return c.flee(c.w.Target, now), true
}

// partyFoe is the party fight's pick, 0 for none.
func (c *Combat) partyFoe(now time.Time) int32 {
	if c.hooks.PartyFoes == nil {
		return 0
	}
	return c.hooks.PartyFoes.PartyFoe(now)
}

// RuleOutnumbered is the row "outnumbered", rule 4: hit by two or more
// attackers, flee from the hardest hitter with HP under OutmatchedHP while it
// may (mayFlee), after the kit's step on another attacker roots or sleeps the
// next one (restrainOther), else fight it. A target that is one of the
// attackers is kept until the hardest hitter has dealt more than switchFactor
// times its damage. Restraint (Restrained, D59) roots or sleeps no low
// monster, and fights the first attacker it is not restrained from instead,
// else flees while it may. A party fight picks its own target (Hooks.PartyFoes)
// unless the bot is the party's healer (Hooks.SelfHealer). Pacing: one frame
// per decision through the frame pacer. Off: no match.
func (c *Combat) RuleOutnumbered(now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	s := &c.w.Self
	if !s.InCombat {
		return Action{}, false
	}
	hits := c.Attackers(now)
	if len(hits) < 2 {
		return Action{}, false
	}
	if below(s.HP, s.MaxHP, c.thresholds().OutmatchedHP) && c.mayFlee(now) {
		if a, ok := c.restrainOther(hits[0], now); ok {
			return a, true
		}
		return c.flee(hits[0], now), true
	}
	selfHealer := c.hooks.SelfHealer != nil && c.hooks.SelfHealer()
	if !selfHealer && c.partyFoe(now) != 0 {
		// A party fight picks its own target ("party fight").
		return Action{}, false
	}
	if s.Sitting {
		return c.toggle(now), true
	}
	id, cur := hits[0], c.w.Target
	if cur != id && slices.Contains(hits, cur) && c.damageOf(id, now) <= switchFactor*c.damageOf(cur, now) {
		id = cur
	}
	if c.Restrained(id) {
		i := slices.IndexFunc(hits, func(h int32) bool { return !c.Restrained(h) })
		switch {
		case i >= 0:
			id = hits[i]
		case c.mayFlee(now):
			return c.flee(hits[0], now), true
		default:
			return Action{}, false
		}
	}
	return c.fight(id, now), true
}

// RuleAttacked is the row "attacked", rule 5: in combat, stand up and fight
// back. The selected target is fought while the PvP policy allows it and
// nothing else is hitting the bot; otherwise the hardest hitter is selected. An
// attack on a target the policy no longer allows (a player who unflagged) is
// dropped. Hit only by creatures it may not fight (blacklisted), the bot runs
// away. With no one left to fight, it defends a party mate (DefendTarget), then
// assists the party leader (AssistTarget), or else leaves the turn to the loot
// it queued (rule 8, LootQueued). A monster the bot is restrained from
// (Restrained, D59) is never fought: it is left to the party's hitters.
// Pacing: one frame per decision through the frame pacer. Off: no match.
func (c *Combat) RuleAttacked(now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	s := &c.w.Self
	if !s.InCombat {
		return Action{}, false
	}
	if s.Sitting {
		return c.toggle(now), true
	}
	id := c.w.Target
	if c.hooks.FirstSummon != nil {
		if sm := c.hooks.FirstSummon(id, now); sm != 0 {
			// Its summon stands in for the target (standIn).
			id = sm
		}
	}
	fightable := c.MayFight(id, now) && !c.Restrained(id)
	hits := slices.DeleteFunc(c.Attackers(now), c.Restrained)
	switch {
	case !fightable && id != 0 && c.engaged == id:
		return c.disengage(now), true
	case fightable && (len(hits) == 0 || c.w.Attacking(id, now)):
		return c.fight(id, now), true
	case len(hits) > 0:
		return c.fight(hits[0], now), true
	}
	if id := c.unfought(now); id != 0 {
		return c.flee(id, now), true
	}
	if c.hooks.DefendTarget != nil {
		if id := c.hooks.DefendTarget(now); id != 0 && !c.Restrained(id) {
			return c.fight(id, now), true
		}
	}
	if c.hooks.AssistTarget != nil {
		if id := c.hooks.AssistTarget(now); id != 0 && !c.Restrained(id) {
			return c.fight(id, now), true
		}
	}
	// The combat stance outlasts the kill: queued loot goes to rule 8 now, while
	// it is still locked to the bot (the server's killrewards.go).
	return Action{}, c.hooks.LootQueued == nil || !c.hooks.LootQueued(now)
}
