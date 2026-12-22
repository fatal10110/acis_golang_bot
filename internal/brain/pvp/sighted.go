package pvp

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

const (
	// bowRange is a bow's attack range: the server's by weapon type
	// (player/character_attack.go weaponRange), not an item stat.
	bowRange = 500
	// sightedReach is how near a player of a Sighted step's Vs comes before the
	// bot puts the step's buff up out of combat: twice a bow's reach
	// (bowRange), so an archer closing in is still out of its own reach when
	// the cast (112 Deflect Arrow: hitTime 1500, skills/0100-0199.xml) lands,
	// and one passing farther off in the bot's known list does not trigger it.
	sightedReach = 2 * bowRange
	// buffRetry is how long a buff cast waits before the same one is cast
	// again on the same target (support.go's).
	buffRetry = time.Minute
)

// SightedBuff is the out-of-combat cast of the first Sighted self step of
// steps (the knights' 112 Deflect Arrow vs A, #557) on the bot at now: due
// while a player of one of the step's archetypes the bot may fight
// (SightedFoe) is within sightedReach and the step's gates pass against it,
// under the stack rule (combat's BuffDue), with the skill ready and no cast of
// it within buffRetry (Hooks.BuffedAt). One cast per buff: the effect lasts 20
// minutes and the stack rule holds the next until it runs low. The cast goes
// through combat's CastOn, the one cast path (the wait for the bot's own
// MagicSkillUse, the skill's reuse, the frame pacer). Off: none.
func (p *Pvp) SightedBuff(steps []botclient.Step, now time.Time) (Action, bool) {
	if p == nil {
		return Action{}, false
	}
	self := p.w.Self.ObjectID
	for _, step := range steps {
		if !step.Sighted || step.Target != botclient.TargetSelf || len(step.Vs) == 0 || !p.combat.CastReady(step.Skill, now) ||
			!p.combat.BuffDue(self, step.Skill, now) || p.hooks.BuffedAt != nil && now.Sub(p.hooks.BuffedAt(self, step.Skill)) < buffRetry {
			continue
		}
		for _, id := range slices.Sorted(maps.Keys(p.opponents)) {
			r := p.opponents[id]
			if !slices.Contains(step.Vs, r.Archetype) || !p.inReach(id, sightedReach, now) || !p.SightedFoe(id, now) ||
				!kit.Passes(step, p.combat.StepState(id, steps, now)) {
				continue
			}
			sk, _ := view.SkillData(p.w, p.travel(), step.Skill)
			return p.combat.CastOn(self, step.Skill, sk.Target != "SELF", now), true
		}
	}
	return Action{}, false
}

// inReach reports whether a hit of reach rng from the bot reaches id at now:
// the 3D distance within rng and both collision radii.
func (p *Pvp) inReach(id int32, rng float64, now time.Time) bool {
	o := p.w.Object(id)
	return o != nil && dist3(p.w.Self.Position(now), o.Position(now)) <= rng+p.w.Self.CollisionRadius+p.RadiusOf(id)
}
