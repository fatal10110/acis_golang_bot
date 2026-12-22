package pvp

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// CP potions, cures, the break-off and Ultimate Defense (docs/pvp/layer.md "CP,
// cures, pool, break off", "Ultimate Defense"; X6b). Against a player the PvP
// order starts here: a cure for the bot's own poison or bleed, a CP potion
// outside a duel, then, in the open world, the break-off (its ready Break step
// under the break-cast gate, then the flee). The only new sender is UseItem,
// bounded by the items' own 500 ms reuse (pvpItemReuse), one cure per effect
// seen, and the frame bucket.

// Sustain and break-off figures (docs/pvp/layer.md).
const (
	// cpPotionBelow is the CP percent under which the bot drinks a CP potion in
	// a PvP fight other than a duel.
	cpPotionBelow = 50
	// pvpItemReuse is the reuse of the CP potions and the cure items
	// (items/5500-5599.xml 5591, 5592 and items/1800-1899.xml 1831-1834,
	// reuse_delay 500): one use of each per pvpItemReuse at most.
	pvpItemReuse = 500 * time.Millisecond
	// breakHit is the scaled hit time under which a Break step always goes;
	// breakOdds the cast-break chance, in percent, under which a longer one
	// still does (the break-cast gate).
	breakHit  = 4 * time.Second
	breakOdds = 50
	// plainCure and greaterCure are the highest abnormal levels the plain and
	// greater cures remove (skills 2042-2045, negateLvl 3 and 7).
	plainCure   = 3
	greaterCure = 7
	// cureSame is how far apart two ends of one effect's skill may lie in the
	// bot's effect list and still be the effect a cure already went for:
	// AbnormalStatusUpdate carries whole seconds left.
	cureSame = 2 * time.Second
	// breakGlass and breakNormal are the class kit's spot margins of a glass
	// cannon and a normal class (the danger margins): the break-off's HP
	// percent follows them.
	breakGlass  = 3.0
	breakNormal = 2.0
)

// The CP potions and cure items (docs/pvp/server-items.md).
const (
	itemCPPotion          int32 = 5591
	itemGreaterCPPotion   int32 = 5592
	itemAntidote          int32 = 1831
	itemGreaterAntidote   int32 = 1832
	itemBandage           int32 = 1833
	itemEmergencyDressing int32 = 1834
)

// cpPotions are the CP potions, greater first.
var cpPotions = []int32{itemGreaterCPPotion, itemCPPotion}

// cure is a cure item and the highest abnormal level it removes.
type cure struct {
	item  int32
	level int
}

// cures are the cure items of each DOT kind (the negateStats they remove),
// plain first.
var cures = map[string][]cure{
	"POISON": {{itemAntidote, plainCure}, {itemGreaterAntidote, greaterCure}},
	"BLEED":  {{itemBandage, plainCure}, {itemEmergencyDressing, greaterCure}},
}

// kitBuild is the kernel's build fact, the empty build with none.
func (p *Pvp) kitBuild() botclient.Build {
	if p.build == nil {
		return botclient.Build{}
	}
	return p.build().Build
}

// pvpItem is the item the bot uses fighting player id at now: a cure for its own
// poison or bleed (duels too), else a CP potion. ok is false for none.
func (p *Pvp) pvpItem(id int32, now time.Time) (Action, bool) {
	if !p.fights(id, now) {
		return Action{}, false
	}
	if a, ok := p.cureDue(now); ok {
		return a, true
	}
	return p.cpPotion(now)
}

// used reports whether the bot used item within pvpItemReuse of now.
func (p *Pvp) used(item int32, now time.Time) bool {
	at, ok := p.combat.UsedAt(item)
	return ok && now.Sub(at) < pvpItemReuse
}

// cpPotion is a CP potion, greater first, with the bot's CP under cpPotionBelow
// outside a duel (an uncancelled duel end restores CP), once pvpItemReuse has run
// out since the last one.
func (p *Pvp) cpPotion(now time.Time) (Action, bool) {
	s := &p.w.Self
	if p.InDuel(now) || !below(s.CP, s.MaxCP, cpPotionBelow) {
		return Action{}, false
	}
	for _, id := range cpPotions {
		if p.used(id, now) {
			return Action{}, false
		}
	}
	for _, id := range cpPotions {
		if it, ok := p.w.Inventory.ByTemplate(id); ok && it.Count > 0 {
			return view.UseItemAction(it), true
		}
	}
	return Action{}, false
}

// below reports whether cur is under pct percent of maxV; never for an unknown
// maximum.
func below(cur, maxV int32, pct int) bool {
	return maxV > 0 && int64(cur)*100 < int64(maxV)*int64(pct)
}

// cureDue is the cure of the first of the bot's own effects (by skill id) one is
// due for (cureFor) and none went for yet, its item out of its reuse.
func (p *Pvp) cureDue(now time.Time) (Action, bool) {
	maps.DeleteFunc(p.cured, func(skill int32, end time.Time) bool {
		cur, ok := p.w.Buffs[skill]
		return !ok || absDur(cur.Sub(end)) > cureSame
	})
	for _, skill := range slices.Sorted(maps.Keys(p.w.Buffs)) {
		if _, done := p.cured[skill]; done {
			continue
		}
		it, ok := p.cureFor(skill, now)
		if !ok || p.used(it.TemplateID, now) {
			continue
		}
		return view.UseItemAction(it), true
	}
	return Action{}, false
}

// cureFor is the cure item carried for the bot's own effect of skill at now: a
// poison or bleed (dotKind) with half its ticks or more left, of an abnormal
// level a carried cure removes (cureLevel), the plain cure first. ok is false for
// none.
func (p *Pvp) cureFor(skill int32, now time.Time) (botclient.Item, bool) {
	end := p.w.Buffs[skill]
	s, ok := view.SkillAt(p.travel(), skill, p.w.BuffLevels[skill])
	if !ok || end.IsZero() || !now.Before(end) {
		return botclient.Item{}, false
	}
	kind := dotKind(s)
	level, ok := cureLevel(s)
	if kind == "" || !ok {
		return botclient.Item{}, false
	}
	if lasts, _, _, _ := spanOf(s); 2*end.Sub(now) < lasts {
		return botclient.Item{}, false
	}
	for _, c := range cures[kind] {
		if level > c.level {
			continue
		}
		if it, ok := p.w.Inventory.ByTemplate(c.item); ok && it.Count > 0 {
			return it, true
		}
	}
	return botclient.Item{}, false
}

// CureSent records a UseItem of a.Item() going out at now: every effect it is the
// cure of counts as cured, one cure per effect seen. It is the sent hook
// "cureSent" on an ActUseItem. Off: nothing.
func (p *Pvp) CureSent(a Action, now time.Time) {
	if p == nil || a.Kind() != botclient.ActUseItem {
		return
	}
	for skill, end := range p.w.Buffs {
		if it, ok := p.cureFor(skill, now); ok && it.TemplateID == a.Item() {
			if p.cured == nil {
				p.cured = make(map[int32]time.Time)
			}
			p.cured[skill] = end
		}
	}
}

// dotKind is the negate kind of s, POISON or BLEED, or "" for neither: what a
// negate matches (skill/effect/hooks_buff.go negateTypeMatches), its skill type
// or its landing type. A DOT matched by neither, like the NPC Bleed 4615 (MDAM,
// stack type bleeding), no cure removes.
func dotKind(s datapack.Skill) string {
	lt := landingType(s)
	for _, k := range []string{"POISON", "BLEED"} {
		if strings.EqualFold(s.Type, k) || strings.EqualFold(lt, k) {
			return k
		}
	}
	return ""
}

// landingType is the server's resolved effect type of s (model/skill/landing.go
// LandingEffectType): its first effect's effect type, else its own, else STUN
// for PDAM and PARALYZE for MDAM, else its skill type.
func landingType(s datapack.Skill) string {
	for _, e := range s.Effects {
		if e.EffectType != "" {
			return e.EffectType
		}
	}
	if s.EffectType != "" {
		return s.EffectType
	}
	switch strings.ToUpper(strings.TrimSpace(s.Type)) {
	case "PDAM":
		return "STUN"
	case "MDAM":
		return "PARALYZE"
	}
	return s.Type
}

// cureLevel is the abnormal level a cure must reach to remove s (hooks_buff.go
// negateLevelAllows): the lower of its set levels, effectAbnormalLvl counting
// only with a landing type (the server's candidate carries LandingEffectType,
// skill/effect/core.go). ok is false with neither set: no level-limited cure
// removes it.
func cureLevel(s datapack.Skill) (level int, ok bool) {
	if landingType(s) != "" && s.EffectAbnormalLevel >= 0 {
		level, ok = s.EffectAbnormalLevel, true
	}
	if s.AbnormalLevel >= 0 && (!ok || s.AbnormalLevel < level) {
		level, ok = s.AbnormalLevel, true
	}
	return level, ok
}

// absDur is d's magnitude.
func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// breakHP is the HP percent under which the bot breaks off (docs/pvp/rows.md
// "Breaks off at"): tank 20, normal 30, glass cannon 40, by the class's spot
// margin (ClassKit.SpotMargin), which names the same three.
func breakHP(margin float64) int {
	switch {
	case margin >= breakGlass:
		return 40
	case margin >= breakNormal:
		return 30
	}
	return 20
}

// breaksOff reports whether the bot breaks off its fight with player id at now
// (docs/pvp/layer.md "Break off"): in the open world only (no duel, Olympiad
// match or arena), its CP gone, its HP under breakHP, no heal or potion ready
// (sustainReady), its pool fraction under id's (losing), and able to get away
// (outruns); else it fights on, Ultimate Defense included.
func (p *Pvp) breaksOff(id int32, rot []botclient.Step, st kit.StepState, now time.Time) bool {
	s := &p.w.Self
	if p.InDuel(now) || p.inOlympiad(now) || p.InArena(now) || s.CP > 0 ||
		!below(s.HP, s.MaxHP, breakHP(p.kitBuild().Kit.SpotMargin)) {
		return false
	}
	return p.losing(id) && !p.sustainReady(rot, st, now) && p.outruns(id, now)
}

// breakAway is the break-off from player id at now: the first Break step of rot
// that is due (breakDue: on id only in cast range) and goes, else M10's flee away
// from id.
func (p *Pvp) breakAway(id int32, rot []botclient.Step, st kit.StepState, now time.Time) Action {
	st.Breaking = true
	bot, opp, fighters := p.Fighters(id)
	for _, step := range rot {
		if !step.Break || step.Target == botclient.TargetEnemy && !p.breakDue(id, step.Skill, bot, opp, fighters, now) {
			continue
		}
		if a, ok := p.combat.TryStep(id, step, st, false, now); ok {
			return a
		}
	}
	return p.combat.Flee(id, now)
}

// breakDue reports whether the bot's Break step of skill goes on player id at now:
// none while its last landing still holds id, a slow none while any slow of the
// bot still holds id (docs/pvp/rows.md, "Ice Bolt unless the opponent is still
// slowed"), a control step only when due (controlDue: a sleep under the sleep
// rule, at MinLand or more), only when it reaches id from where the bot stands
// (breakReaches), and only under the break-cast gate (breakCastOK).
func (p *Pvp) breakDue(id, skill int32, bot, opp charmodel.Fighter, fighters bool, now time.Time) bool {
	s, ok := p.skillData(skill)
	if !ok || !p.breakReaches(id, s, skill, now) {
		return false
	}
	if r := p.opponents[id]; r != nil {
		if l, ok := r.fight.landed[skill]; ok && l.holds(r.Abnormal, now) {
			return false
		}
		if _, bits, _, kites := spanOf(s); kites && bits&rootAbnormal == 0 {
			for _, l := range r.fight.landed {
				if l.kites && l.bits&rootAbnormal == 0 && l.holds(r.Abnormal, now) {
					return false
				}
			}
		}
	}
	if isControl(s) && !p.controlDue(id, skill, bot, opp, fighters, now) {
		return false
	}
	return p.breakCastOK(id, s, skill, bot, opp, fighters, now)
}

// breakReaches reports whether the bot's Break step of skill (its datapack entry
// s) reaches player id from where the bot stands at now: a cast the server
// anchors on the caster (an AURA, auraHandler.FinalTarget, or a casterCentered
// target) always does, any other only in cast range (CastInRange). Out of range
// the server walks the caster to its target first, back toward the foe the
// break-off flees.
func (p *Pvp) breakReaches(id int32, s datapack.Skill, skill int32, now time.Time) bool {
	return strings.Contains(s.Target, "AURA") || combat.CasterCentered(s.Target) || p.CastInRange(id, skill, now)
}

// breakCastOK is the break-cast gate on the bot's Break step of skill (its
// datapack entry s) at player id at now (docs/pvp/layer.md): it goes when no hit
// of id can break it (not magic: damage breaks only a magic cast,
// docs/pvp/server-casts.md "Cast break"), its scaled hit time is under breakHit,
// id is stunned, asleep or rooted (its CharInfo mask), id is melee and cannot
// reach the bot before it lands (the gap past a pole's reach, the longest melee
// one, over id's run speed), or the chance id's hits break it inside its
// interrupt window is under breakOdds. Else the bot flees at once.
func (p *Pvp) breakCastOK(id int32, s datapack.Skill, skill int32, bot, opp charmodel.Fighter, fighters bool, now time.Time) bool {
	hit := p.hitTime(skill)
	if !s.Magic || hit < breakHit {
		return true
	}
	r, o, self := p.opponents[id], p.w.Object(id), &p.w.Self
	if r == nil || o == nil {
		return false
	}
	if r.Abnormal&disabledMask != 0 {
		return true
	}
	if r.Archetype == charmodel.Melee && o.RunSpeed > 0 {
		gap := dist3(self.Position(now), o.Position(now)) - poleRange - self.CollisionRadius - p.RadiusOf(id)
		if time.Duration(gap/float64(o.RunSpeed)*float64(time.Second)) > hit {
			return true
		}
	}
	return fighters && charmodel.CastBreakOdds(opp, bot, hit-escLead) < breakOdds
}

// losing reports whether the bot's pool fraction (HP and CP over their maxima) is
// under player id's by its pool estimate (pool). An opponent of no known HP is
// not: blind HP errs toward fighting on.
func (p *Pvp) losing(id int32) bool {
	pool, ok := p.pool(id)
	s, r := &p.w.Self, p.opponents[id]
	if !ok || s.MaxHP <= 0 {
		return false
	}
	return float64(s.HP+s.CP)*float64(r.MaxHP+r.MaxCP) < pool*float64(s.MaxHP+s.MaxCP)
}

// sustainReady reports whether a heal or potion of the bot is ready at now: a
// heal of the kit's Heals, an HP potion out of its reuse, or a heal or drain step
// of rot whose gates pass in st and whose skill is ready, as rule 3's sustain
// picks them.
func (p *Pvp) sustainReady(rot []botclient.Step, st kit.StepState, now time.Time) bool {
	if p.combat.HealReady(now) || p.combat.PotionReady(now) {
		return true
	}
	return slices.ContainsFunc(rot, func(step botclient.Step) bool {
		return step.SelfHPBelow > 0 && p.combat.Sustains(step.Skill) && kit.Passes(step, st) &&
			p.combat.CastReady(step.Skill, now) && !p.LongCastHeld(step.Skill, now)
	})
}

// outruns reports whether the bot gets away from player id at now: not locked in
// place (immobile), and, with FleeOutrun, faster than id (CharInfo against
// UserInfo run speeds) and every other attacker (mayFlee).
func (p *Pvp) outruns(id int32, now time.Time) bool {
	if view.Immobile(p.w, now) || !view.MayFlee(p.w, p.p, now) {
		return false
	}
	if !p.p.FleeOutrun {
		return true
	}
	o := p.w.Object(id)
	return o == nil || o.RunSpeed < p.w.Self.RunSpeed
}

// PvPFoe reports whether the bot's target at now is a player it fights: rule 3
// leaves the flee from it to the PvP layer's break-off: combat's Hooks.PvPFoe.
// Off: no.
func (p *Pvp) PvPFoe(now time.Time) bool {
	if p == nil {
		return false
	}
	t := p.w.Target
	return t != 0 && p.fights(t, now)
}
