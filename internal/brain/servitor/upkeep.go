package servitor

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The servitor upkeep (docs/servitors.md sections 3 and 4, #759): the summon,
// Servitor Heal, the servitor buffs, the lifetime's upkeep checkpoints and the
// spot a servitor dies at too often.
const (
	// summonRetry spaces the summon casts: one per summonRetry, whatever came
	// of the last (a refusal, SystemMessage 113, 580 or "cannot summon in
	// combat", starts no reuse, cast/controller.go CanCast; damage breaks the
	// 15 s cast). The summon's own reuse is 20 s.
	summonRetry = 30 * time.Second
	// upkeepHorizon is how close, in lifetime, the next upkeep checkpoint is
	// due: within one fight, at the lifetime a second of combat costs
	// (summonTimeLostActive 1000 ms). The bot starts no pull while a due
	// checkpoint is one it cannot pay (UpkeepBlocks).
	upkeepHorizon = 30 * time.Second
	// defaultBuffTime is a servitor buff's time when its datapack entry names
	// none: 1140, 1139, 1141, 1144, 1145 and 1146 all last 1200 s
	// (skills/1100-1199.xml).
	defaultBuffTime = 1200 * time.Second
	// buffRetry is the least time between two casts of one servitor buff on one
	// servitor, as the kit buffs' (botclient support.go buffRetry).
	buffRetry = time.Minute
)

// buffKey names a servitor buff: the servitor's object id and the skill.
type buffKey struct{ target, skill int32 }

// upkeep is the record of the summons, the servitor buffs and the servitor
// deaths. The brain goroutine owns it.
type upkeep struct {
	// summonAt is when the last summon cast went out (summonRetry).
	summonAt time.Time
	// buffSent and buffed are when a servitor buff went out (buffRetry) and
	// when its cast started (its MagicSkillUse; the buff's time runs from
	// there), keyed by the servitor's object id and the skill: a new servitor
	// has none.
	buffSent, buffed map[buffKey]time.Time
	// casting is the servitor buff whose cast is in flight until castEnd (its
	// MagicSkillUse plus its hit time): the bot's own MagicSkillCanceled before
	// then drops its buffed record, so it is due again after buffRetry.
	casting buffKey
	castEnd time.Time
	// died is the servitor whose death counted, deaths the spots and times of
	// the deaths within ServitorDeathWindow.
	died   int32
	deaths []death
}

// death is a servitor's death at a farming spot (its index in the spot
// registry).
type death struct {
	spot int
	at   time.Time
}

// Reagent is an item and the count of it: what a summon costs.
type Reagent struct {
	Item, Count int32
}

// upkeepCost is what one upkeep checkpoint of a servitor of summon skill level
// sk costs; the zero value for a summon that pays none: no item or no
// checkpoint (summon/lifetime.go InitialNextConsumeTime), or a count of 0
// (live_lifecycle.go TickServitor pays only above 0).
func upkeepCost(sk datapack.Skill) Reagent {
	if sk.ItemConsumeIDOT <= 0 || sk.ItemConsumeCountOT <= 0 || sk.ItemConsumeSteps <= 0 {
		return Reagent{}
	}
	return Reagent{Item: sk.ItemConsumeIDOT, Count: sk.ItemConsumeCountOT}
}

// summonFrom is the first summon of list the bot can cast now (view.SummonFrom:
// corpse's summons are chosen by the same function, so it is no hook).
func (s *Servitor) summonFrom(list []int32) datapack.SkillRef {
	return view.SummonFrom(s.w, s.travel, list)
}

// Life is what one full life of the kit's summon skill id costs at the level
// the bot knows it: the cast plus steps+1 checkpoints, the last at remaining 0
// (upkeepNext). The restock (the shop's reagent count) counts it as one cast
// (docs/servitors.md section 4). Off: none.
func (s *Servitor) Life(id int32) []Reagent {
	if s == nil || s.travel == nil {
		return nil
	}
	k, ok := s.w.Skills[id]
	if !ok {
		return nil
	}
	sk := s.travel.Skills()[datapack.SkillRef{ID: id, Level: k.Level}]
	var out []Reagent
	if sk.ItemConsumeID > 0 && sk.ItemConsumeCount > 0 {
		out = append(out, Reagent{Item: sk.ItemConsumeID, Count: sk.ItemConsumeCount})
	}
	if u := upkeepCost(sk); u.Count > 0 {
		out = append(out, Reagent{Item: u.Item, Count: u.Count * (sk.ItemConsumeSteps + 1)})
	}
	return out
}

// upkeepNext is the remaining lifetime, in ms, at which the servitor next pays
// its upkeep, from its remaining and total lifetime and its summon's steps: the
// checkpoints are total - k*(total/(steps+1)) for k from 1 to steps+1, the last
// at 0 when steps+1 divides total, and one is paid on the tick that takes the
// remaining from above it to at or below it (summon/lifetime.go Tick), so at
// remaining exactly on one it is paid already. Not ok past the last, or for a
// summon without checkpoints.
func upkeepNext(remaining, total int64, steps int32) (int64, bool) {
	if steps <= 0 || total <= 0 || remaining < 0 {
		return 0, false
	}
	step := total / int64(steps+1)
	if step <= 0 {
		return 0, false
	}
	k := max((total-remaining)/step+1, 1)
	if k > int64(steps)+1 {
		return 0, false
	}
	return total - k*step, true
}

// summonOf is the summon skill level the bot's servitor v came from: the kit's
// Summons at the levels up to the one the bot knows whose npcId is v's
// template, ok false for none (a summon the kit does not list). Its corpse
// summons (CorpseKit.Summons) count too: a corpse servitor pays its upkeep as
// any.
func (s *Servitor) summonOf(v *botclient.Servitor) (datapack.Skill, bool) {
	if s.travel == nil {
		return datapack.Skill{}, false
	}
	skills := s.travel.Skills()
	kit := s.build().Kit
	for _, id := range slices.Concat(kit.Summons, kit.Corpse.Summons) {
		k, ok := s.w.Skills[id]
		if !ok {
			continue
		}
		for l := min(k.Level, botclient.EnchantLevels); l >= 1; l-- {
			if sk, ok := skills[datapack.SkillRef{ID: id, Level: l}]; ok && sk.NPCID == v.TemplateID {
				return sk, true
			}
		}
	}
	return datapack.Skill{}, false
}

// UpkeepBlocks reports whether the bot starts no new pull at now: its live
// servitor's next upkeep checkpoint is due within upkeepHorizon of its last
// lifetime bar (SetSummonRemainTime) and the bot cannot pay it, so the servitor
// would leave mid-fight (docs/servitors.md section 3, "Lifetime and upkeep").
// The bot lets it run out between fights and never unsummons it. False before
// the first lifetime bar and for a servitor that pays no upkeep. Off: false.
func (s *Servitor) UpkeepBlocks() bool {
	if s == nil {
		return false
	}
	v := view.LiveServitor(s.w)
	if v == nil || v.Lifetime <= 0 {
		return false
	}
	sk, ok := s.summonOf(v)
	if !ok {
		return false
	}
	cost := upkeepCost(sk)
	if cost.Count == 0 || view.Carried(s.w, cost.Item) >= cost.Count {
		return false
	}
	next, ok := upkeepNext(v.Remaining.Milliseconds(), v.Lifetime.Milliseconds(), sk.ItemConsumeSteps)
	return ok && v.Remaining.Milliseconds()-next <= upkeepHorizon.Milliseconds()
}

// FreshPull reports whether id is a target nobody on the bot's side has engaged
// at now: it attacks neither the bot nor its servitor, no attack of the bot's
// went out on it, and the servitor fights it not. The upkeep gate
// (UpkeepBlocks) keeps the bot off such a target only, never off a fight it is
// in. Off: false.
func (s *Servitor) FreshPull(id int32, now time.Time) bool {
	if s == nil {
		return false
	}
	if id == s.combat.EngagedOn() || id == s.combat.OpenedOn() || slices.Contains(s.combat.Attackers(now), id) {
		return false
	}
	v := view.LiveServitor(s.w)
	return v == nil || (id != v.Target && id != v.Struck &&
		(id != v.AttackedBy || now.Sub(v.AttackedAt) > botclient.AttackerWindow))
}

// RuleSummon summons the servitor out of combat (docs/servitors.md section 2,
// "Rule order"): the summon the gate opens (Ready), once no servitor stands (a
// dead one stays until its PetDelete, and the server refuses a second with
// SystemMessage 580), with nothing attacking the bot, the MP of the cast and
// the skill ready, cast on itself (target SELF). Its bound: one cast per
// summonRetry, on top of the skill's reuse. Off: no match.
func (s *Servitor) RuleSummon(now time.Time) (Action, bool) {
	if s == nil {
		return Action{}, false
	}
	ref, self := s.ready, &s.w.Self
	if ref == (datapack.SkillRef{}) || s.w.Servitor != nil || self.InCombat || len(s.combat.Attackers(now)) > 0 ||
		now.Sub(s.upkeep.summonAt) < summonRetry || !s.combat.CastReady(ref.ID, now) || s.rest.Withheld(now) {
		return Action{}, false
	}
	if sk := s.travel.Skills()[ref]; int(self.MP) < sk.MPInitialConsume+sk.MPConsume {
		return Action{}, false
	}
	return s.combat.CastOn(self.ObjectID, ref.ID, false, now), true
}

// canCast reports whether the bot may cast skill on its servitor v at now: it
// knows the skill, the skill is ready with its reagent, the bot has the MP of it
// and v stands within its cast range. The SUMMON target takes the caster's own
// servitor whatever is selected (handler/target target_handlers_summon.go), so
// the cast needs no selection.
func (s *Servitor) canCast(v *botclient.Servitor, skill int32, now time.Time) bool {
	if _, known := s.w.Skills[skill]; !known || !s.combat.CastReady(skill, now) {
		return false
	}
	sk, ok := view.SkillData(s.w, s.travel, skill)
	if !ok {
		return false
	}
	self := &s.w.Self
	reach := int64(sk.CastRange)
	return int(self.MP) >= sk.MPInitialConsume+sk.MPConsume && dist2(self.Position(now), v.Position(now)) <= reach*reach
}

// heal is the Servitor Heal (ClassKit.ServitorHeal) of the servitor rule: on
// the live servitor v under Persona.ServitorHealHP, in range; while the bot is
// in combat only under half of it, so between the two it keeps to its own
// attack steps and heals once the fight is over (docs/servitors.md section 3).
// The rule runs after the critical and party heal rules, so it never outranks
// them. Its bound: the one cast in flight and the skill's reuse.
func (s *Servitor) heal(v *botclient.Servitor, now time.Time) (Action, bool) {
	h, pct := s.build().Kit.ServitorHeal, s.p.ServitorHealHP
	if h == 0 || !below(v.HP, v.MaxHP, pct) || s.w.Self.InCombat && !below(v.HP, v.MaxHP, pct/2) ||
		!s.canCast(v, h, now) {
		return Action{}, false
	}
	return s.combat.CastOn(v.ObjectID, h, false, now), true
}

// Buff is the next servitor buff (ClassKit.ServitorBuffs) the rebuff row puts
// on the live servitor: one it has not had from this bot, or whose time from
// its cast's start runs out within RebuffBefore. A servitor's effect list
// reaches its owner only in refreshes this bot does not read, so the buffs are
// timed by cast, per servitor (docs/servitors.md section 3). Its bound: one
// cast per buff and servitor per buffRetry, as the kit buffs. Off: none.
func (s *Servitor) Buff(now time.Time) (Action, bool) {
	if s == nil {
		return Action{}, false
	}
	v := view.LiveServitor(s.w)
	if v == nil {
		return Action{}, false
	}
	u := &s.upkeep
	for _, id := range s.build().Kit.ServitorBuffs {
		k := buffKey{v.ObjectID, id}
		if at, ok := u.buffed[k]; ok && now.Before(at.Add(s.buffTime(id)-s.p.RebuffBefore)) ||
			now.Sub(u.buffSent[k]) < buffRetry || !s.canCast(v, id, now) {
			continue
		}
		return s.combat.CastOn(v.ObjectID, id, false, now), true
	}
	return Action{}, false
}

// buffTime is how long buff skill lasts: its longest effect's time,
// defaultBuffTime without a datapack entry.
func (s *Servitor) buffTime(skill int32) time.Duration {
	sk, ok := view.SkillData(s.w, s.travel, skill)
	if !ok {
		return defaultBuffTime
	}
	d := time.Duration(0)
	for _, e := range sk.Effects {
		d = max(d, time.Duration(e.Time)*time.Second)
	}
	if d <= time.Second {
		return defaultBuffTime
	}
	return d
}

// UpkeepSent records a summon or servitor buff cast a going out at now (the
// kernel's sent hook for ActCast). Off: nothing.
func (s *Servitor) UpkeepSent(a Action, now time.Time) {
	if s == nil {
		return
	}
	kit := s.build().Kit
	u := &s.upkeep
	switch {
	case slices.Contains(kit.Summons, a.Skill()):
		u.summonAt = now
	case slices.Contains(kit.ServitorBuffs, a.Skill()):
		if v := s.w.Servitor; v != nil {
			u.buffSent = keepServitor(u.buffSent, v.ObjectID)
			u.buffSent[buffKey{v.ObjectID, a.Skill()}] = now
		}
	}
}

// BuffStarted records the start of the bot's cast of a servitor buff on its
// servitor (its MagicSkillUse, e.Use): the buff's time runs from there. Any
// other cast of the bot's ends the one in flight. Off: nothing.
func (s *Servitor) BuffStarted(e facts.OwnCastAnswered, now time.Time) {
	if s == nil {
		return
	}
	u := &s.upkeep
	u.casting, u.castEnd = buffKey{}, time.Time{}
	v := s.w.Servitor
	if v == nil || !slices.Contains(s.build().Kit.ServitorBuffs, e.Use.SkillID) {
		return
	}
	k := buffKey{v.ObjectID, e.Use.SkillID}
	u.buffed = keepServitor(u.buffed, v.ObjectID)
	u.buffed[k] = now
	u.casting, u.castEnd = k, now.Add(e.Use.HitTime)
}

// BuffCanceled drops the record of the servitor buff in flight when the bot's
// own cast stops at now before it hits (MagicSkillCanceled): the buff never
// landed. Off: nothing.
func (s *Servitor) BuffCanceled(e botclient.MagicSkillCanceled, now time.Time) {
	if s == nil {
		return
	}
	u := &s.upkeep
	if e.CasterID != s.w.Self.ObjectID || u.casting == (buffKey{}) {
		return
	}
	if !now.After(u.castEnd) {
		delete(u.buffed, u.casting)
	}
	u.casting, u.castEnd = buffKey{}, time.Time{}
}

// keepServitor drops from m the records of servitors other than id, making it
// when nil.
func keepServitor(m map[buffKey]time.Time, id int32) map[buffKey]time.Time {
	if m == nil {
		return make(map[buffKey]time.Time)
	}
	maps.DeleteFunc(m, func(k buffKey, _ time.Time) bool { return k.target != id })
	return m
}

// Died counts the death of the bot's servitor e.ObjectID at now
// (docs/servitors.md section 3, "Death and re-summon"): the second within
// Persona.ServitorDeathWindow at the spot the bot farms marks that spot too
// hard, as the bot's own death does (Spots.Died). One count per servitor. The
// bot's own death is the spots' (spotDied); a Die is one or the other. Off:
// nothing.
func (s *Servitor) Died(e botclient.Die, now time.Time) {
	if s == nil {
		return
	}
	v, u := s.w.Servitor, &s.upkeep
	if v == nil || v.ObjectID != e.ObjectID || u.died == e.ObjectID {
		return
	}
	u.died = e.ObjectID
	w := s.p.ServitorDeathWindow
	if w <= 0 {
		return
	}
	f := s.farm()
	if !f.Held && !f.Beside {
		return
	}
	idx := f.Spot
	u.deaths = slices.DeleteFunc(u.deaths, func(d death) bool { return now.Sub(d.at) > w || d.spot != idx })
	u.deaths = append(u.deaths, death{spot: idx, at: now})
	if len(u.deaths) < 2 || s.p.Spots.DeathAvoid <= 0 {
		return
	}
	u.deaths = nil
	if s.log != nil {
		s.log.Info("servitor died twice at the spot: too hard for it", "spot", idx)
	}
	s.died(now)
}
