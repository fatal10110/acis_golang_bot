package pvp

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// A summoner's servitor stands in for its owner when it is the one to kill
// (docs/pvp/targets.md "Summons and pets"). The stand-in itself is fight.go's
// StandIn; this is its two decisions and the record of the pet's heals they read.

const (
	// enemyHealerFor is how long a summon's heal on its owner keeps the summon
	// the one to kill first.
	enemyHealerFor = 60 * time.Second
	// switchFactor is how many times the owner's streak a summon's must exceed
	// for the summon to be fought before it.
	switchFactor = 2
)

// enemyHeals are the skill types of a heal a pet casts on its owner.
var enemyHeals = map[string]bool{"HEAL": true, "HOT": true, "HEAL_PERCENT": true, "BALANCE_LIFE": true}

// FirstSummon is the summon of player owner (object id) the bot fights before
// it at now, 0 for none: the owner is in sight and fightable, and the summon
// pays off (summonPays) and passes MayFight's summon rules on its own
// (maySummon: the same flag, karma, arena and friend guards as a summon whose
// owner is out of sight): Hooks.FirstSummon and combat's. Off: none.
func (p *Pvp) FirstSummon(owner int32, now time.Time) int32 {
	if p == nil {
		return 0
	}
	o := p.w.Object(owner)
	if o == nil || o.Kind != botclient.KindPlayer || o.Name == "" {
		return 0
	}
	for id, name := range p.owners {
		if name == o.Name && p.SummonOwner(id, now) == owner && p.combat.MayFight(id, now) {
			return id
		}
	}
	return 0
}

// summonPaysOff reports whether killing summon id before its owner (object id)
// pays off at now: it healed its owner within enemyHealerFor (a pet's heals undo
// the bot's damage on the owner), or both are hitting the bot and the summon's
// streak dealt more than switchFactor times the owner's (a summoner's damage is
// its servitor's), more than the owner's alone once the summon is the bot's
// target, so a close race does not flip the target: Hooks.SummonPays.
func (p *Pvp) summonPaysOff(id, owner int32, now time.Time) bool {
	if at, ok := p.petHeals[id]; ok && now.Sub(at) <= enemyHealerFor {
		return true
	}
	if !p.w.Attacking(id, now) || !p.w.Attacking(owner, now) {
		return false
	}
	s, o := p.w.Attackers[id].Damage, p.w.Attackers[owner].Damage
	if p.w.Target == id {
		return s > o
	}
	return s > switchFactor*o
}

// petHealSeen marks summon e.CasterID as healing its owner at now when e is a
// heal (enemyHeals) the summon casts on its owner in sight: a pet's Heal Trick,
// for one (target OWNER_PET): Hooks.PetHealSeen.
func (p *Pvp) petHealSeen(e botclient.MagicSkillUse, now time.Time) {
	owner := p.playerNamed(p.owners[e.CasterID])
	if owner == 0 || e.TargetID != owner {
		return
	}
	if s, ok := view.SkillAt(p.travel(), e.SkillID, e.Level); !ok || !enemyHeals[s.Type] {
		return
	}
	if p.petHeals == nil {
		p.petHeals = make(map[int32]time.Time)
	}
	p.petHeals[e.CasterID] = now
}
