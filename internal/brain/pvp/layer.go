package pvp

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// skillData is skill's datapack entry at the level the bot knows it; ok is false
// with no travel map or a skill it does not hold.
func (p *Pvp) skillData(skill int32) (datapack.Skill, bool) {
	return view.SkillData(p.w, p.travel(), skill)
}

// The PvP layer's record (docs/pvp/layer.md, X6): what the bot knows of its
// own casts on the players it fights, which the world model keeps from the
// MagicSkillUse, the MagicSkillCanceled and the "resisted" message of its own
// casts. The PvP order that reads it (the cast order, the kite, the
// interrupts) is the guards' third's, with the hook that runs it
// (combat's Hooks.PvPCast): it needs combat's step gates and goes through the
// one cast path.

const (
	// longCast is the template hit time from which a heal or HOT falls under
	// the long-cast rule; longCastReach is how far past a melee opponent's
	// attack range it holds the heal.
	longCast      = 4000 * time.Millisecond
	longCastReach = 150
	// rootAbnormal is the CharInfo abnormal bit of a root (AbnormalEffect
	// ROOT); disabledMask are the bits of a stun, a sleep and a root
	// (model/skill/abnormal.go).
	rootAbnormal = 0x200
	disabledMask = 0x40 | 0x80 | rootAbnormal
)

// healTypes are the skill types of a heal or HOT.
var healTypes = map[string]bool{"HEAL": true, "HOT": true, "HEAL_PERCENT": true}

// effectBits is the CharInfo abnormal bit each effect shows, which tells the
// bot it wore off (model/skill/abnormal.go).
var effectBits = map[string]int32{"Fear": 0x20, "Stun": 0x40, "Sleep": 0x80, "Mute": 0x100, "Root": rootAbnormal}

// landing is one of the bot's casts on an opponent, as long as no 139 told it
// resisted: when it lands, until when its longest effect lasts (ticks × time),
// the CharInfo bits its effects show (0 for none), whether it ticks HP (a
// DamOverTime effect) and whether it kites (a root or a run speed slow).
type landing struct {
	at, until  time.Time
	bits       int32
	dot, kites bool
}

// holds reports whether l still holds its target, whose CharInfo mask is
// abnormal, at now: before its end, and, for an effect with a bit, while the
// bit shows (or before it may show, rootLandSlack after landing).
func (l landing) holds(abnormal int32, now time.Time) bool {
	return now.Before(l.until) && (l.bits == 0 || now.Before(l.at.Add(rootLandSlack)) || abnormal&l.bits != 0)
}

// rootLandSlack is how long after its landing a root the bot cast may still
// show first in the target's CharInfo.
const rootLandSlack = 2 * time.Second

// layerFight is the layer's record of the bot's casts on one opponent: its
// skills' landings and the resists (139) per skill. It is owned by the brain
// goroutine, kept in the opponent record while the player is in sight and
// started anew when a duel with the player starts. answered is the landing of
// the opponent's cast it last answered with an interrupt; kind is the fight's
// kind at the bot's first attack, counted in bot_pvp_fights_total (fightSent),
// FightNone before it; interrupting is the landing time of the cast an
// interrupt sent answers, until its outcome counts, zero for none.
type layerFight struct {
	landed       map[int32]landing
	resists      map[int32]int
	answered     time.Time
	kind         FightKind
	interrupting time.Time
}

// ownLast is the bot's own last cast at a player: a 139 is about it, and a
// cancel of it puts back prev, the skill's landing before it (had: there was
// one).
type ownLast struct {
	target, skill int32
	prev          landing
	had           bool
}

// spanOf is how long s's effects last (the longest ticks × time), the
// CharInfo bits they show, whether one ticks HP and whether one kites.
func spanOf(s datapack.Skill) (lasts time.Duration, bits int32, dot, kites bool) {
	for _, e := range s.Effects {
		lasts = max(lasts, time.Duration(e.Time*max(e.Count, 1))*time.Second)
		bits |= effectBits[e.Name]
		dot = dot || e.Name == "DamOverTime"
		kites = kites || e.Name == "Root" || slows(e)
	}
	return lasts, bits, dot, kites
}

// slows reports whether e lowers its target's run speed.
func slows(e datapack.Effect) bool {
	return slices.ContainsFunc(e.Funcs, func(f datapack.StatFunc) bool {
		return f.Stat == "runSpd" && f.Op == "mul" && f.Value < 1
	})
}

// layerCast keeps the bot's own cast e at now in its target's opponent
// record: the skill's landing while its effects last, and the cast a 139 will
// be about.
func (p *Pvp) layerCast(e botclient.MagicSkillUse, now time.Time) {
	r := p.opponents[e.TargetID]
	if r == nil {
		p.last = ownLast{}
		return
	}
	f := &r.fight
	prev, had := f.landed[e.SkillID]
	p.last = ownLast{target: e.TargetID, skill: e.SkillID, prev: prev, had: had}
	s, ok := view.SkillAt(p.travel(), e.SkillID, e.Level)
	if !ok {
		return
	}
	lasts, bits, dot, kites := spanOf(s)
	if lasts == 0 {
		return
	}
	if f.landed == nil {
		f.landed = make(map[int32]landing)
	}
	at := now.Add(e.HitTime)
	f.landed[e.SkillID] = landing{at: at, until: at.Add(lasts), bits: bits, dot: dot, kites: kites}
}

// castCanceled takes back the bot's own last cast at a player when the server
// cancels it before its hit (MagicSkillCanceled goes to the caster too:
// server network/magic_skill.go broadcastCastAborted): its landing never
// comes, the skill's earlier one is put back. A cancel at or after the hit is
// about another cast: the landing stays.
func (p *Pvp) castCanceled(now time.Time) {
	l := p.last
	p.last = ownLast{}
	r := p.opponents[l.target]
	if r == nil {
		return
	}
	g, ok := r.fight.landed[l.skill]
	if !ok || !now.Before(g.at) {
		return
	}
	if l.had {
		r.fight.landed[l.skill] = l.prev
		return
	}
	delete(r.fight.landed, l.skill)
}

// resisted keeps a 139 (the target resisted the bot's effect): the bot's last
// cast at a player did not land, one more resist of its skill this fight.
func (p *Pvp) resisted() {
	l := p.last
	r := p.opponents[l.target]
	if r == nil {
		return
	}
	p.last = ownLast{}
	f := &r.fight
	delete(f.landed, l.skill)
	if f.resists == nil {
		f.resists = make(map[int32]int)
	}
	f.resists[l.skill]++
}

// LongCastHeld reports whether the long-cast rule holds the bot's heal of
// skill at now (docs/pvp/layer.md "PvP order"): a heal or HOT of template hit
// time longCast or more while a melee player the bot fights, not stunned,
// asleep or rooted (its CharInfo mask), stands within its attack range plus
// longCastReach. The opponent's weapon is not kept, so a pole's range, the
// longest melee reach, stands for it: combat's Hooks.LongCastHeld. Off: no.
func (p *Pvp) LongCastHeld(skill int32, now time.Time) bool {
	if p == nil {
		return false
	}
	s, ok := view.SkillData(p.w, p.travel(), skill)
	if !ok || !healTypes[s.Type] || s.HitTime < longCast {
		return false
	}
	for id, r := range p.opponents {
		if r.Archetype == charmodel.Melee && r.Abnormal&disabledMask == 0 && p.fights(id, now) && p.inReach(id, poleRange+longCastReach, now) {
			return true
		}
	}
	return false
}

// Opponent is the record of player id in sight, nil for none. The caller may
// read it and the guards, the break-off and the gear write their own fields;
// it must not keep it past the player's DeleteObject. Off: nil.
func (p *Pvp) Opponent(id int32) *Opponent {
	if p == nil {
		return nil
	}
	return p.opponents[id]
}

// Opponents are the records of the players in sight by object id: the caller
// must not change the map. Off: none.
func (p *Pvp) Opponents() map[int32]*Opponent {
	if p == nil {
		return nil
	}
	return p.opponents
}

// Archetype is the PvP archetype of player id by its last CharInfo, and
// whether the bot has a record of it: combat's Hooks.Archetype. Off: unknown.
func (p *Pvp) Archetype(id int32) (charmodel.Archetype, bool) {
	if p == nil {
		return 0, false
	}
	r := p.opponents[id]
	if r == nil {
		return 0, false
	}
	return r.Archetype, true
}
