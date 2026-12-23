package partybuffer

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// CombatRebuff is the row "combat rebuff": it renews a buffer's kit buffs between
// swings in a long fight (#949): a bot of a party whose kit puts a buff on other
// members, in combat with nothing hitting it, no cast in flight, standing and
// with MP at or above SitMP (the heals' reserve), puts up a kit buff due on a
// patient as row "rebuff" would (Buffs.KitRebuff). Toggles, Idle steps and
// servitor buffs wait for the fight's end. Pacing: one cast at a time through
// combat's CastOn, each buff on each target at most every buffRetry. Off, or
// with combat or buffs off: no match.
func (f *PartyBuffer) CombatRebuff(now time.Time) (Action, bool) {
	if !f.active() || f.combat == nil || f.buffs == nil {
		return Action{}, false
	}
	s, bd := &f.w.Self, f.build()
	if !s.InCombat || s.Sitting || !f.w.Party.In() || !slices.ContainsFunc(bd.Kit.Buffs, memberBuff) ||
		s.Casting(now) || f.combat.CastPending(now) || below(s.MP, s.MaxMP, bd.Thresholds.SitMP) || len(f.combat.Attackers(now)) > 0 {
		return Action{}, false
	}
	return f.buffs.KitRebuff(bd.Kit.Buffs, now)
}

// RebuffCost is the MP one round of a buffer's rebuffs takes: every buff of kit
// it knows, due or not, once for each patient at now it goes on (a Party buff
// once), at what the server charges a cast: mpInitialConsume and mpConsume, and
// for a dance or song its nextDanceCost for each one of the round, all of them
// up. The server's MP consume rates are not read. A cubic summon is left out: it
// goes by its own cycle. Not ok with a buff it knows that the datapack does not
// hold. Off: 0, false.
func (f *PartyBuffer) RebuffCost(buffs []botclient.Buff, now time.Time) (mp int, ok bool) {
	if !f.active() {
		return 0, false
	}
	weapon := kit.BuffWeapon(buffs, f.wornKind)
	patients := f.combat.Patients(now)
	dances, perDance := 0, 0
	for _, bf := range buffs {
		if _, known := f.w.Skills[bf.Skill]; !known || bf.Cubic != 0 {
			continue
		}
		casts := 0
		for _, id := range patients {
			if f.buffFor(bf, id, weapon, view.ClassOf(f.w, id)) {
				casts++
			}
		}
		if bf.Party {
			casts = min(casts, 1)
		}
		if casts == 0 {
			continue
		}
		sk, held := view.SkillData(f.w, f.travel, bf.Skill)
		if !held {
			return 0, false
		}
		mp += casts * (sk.MPInitialConsume + sk.MPConsume)
		if sk.Dance {
			dances += casts
			perDance += casts * sk.NextDanceCost
		}
	}
	return mp + dances*perDance, true
}

// BuffsMissing are the kit buffs of a buffer in a party missing at now on each
// patient, the bot included, by name: those it knows and the stack rule finds no
// effect for (combat's BuffDueWithin with no RebuffBefore). Nil for a bot in no
// party or that is no buffer. Off: nil.
func (f *PartyBuffer) BuffsMissing(now time.Time) map[string][]int32 {
	if !f.active() {
		return nil
	}
	p, s := &f.w.Party, &f.w.Self
	buffs := f.build().Kit.Buffs
	if !p.In() || !slices.ContainsFunc(buffs, memberBuff) {
		return nil
	}
	weapon := kit.BuffWeapon(buffs, f.wornKind)
	out := make(map[string][]int32)
	add := func(id int32, name string, class int32) {
		for _, bf := range buffs {
			if _, known := f.w.Skills[bf.Skill]; known && bf.Cubic == 0 && f.buffFor(bf, id, weapon, class) && f.combat.BuffDueWithin(id, bf.Skill, 0, now) {
				out[name] = append(out[name], bf.Skill)
			}
		}
	}
	add(s.ObjectID, s.Name, s.ClassID)
	for id, m := range p.Members {
		if m.HP > 0 {
			add(id, m.Name, m.ClassID)
		}
	}
	return out
}

// LapseEvent is the handler "buffLapse" of PartySpelled, which runs before the
// world applies it: it counts the kit buffs a party member's PartySpelled drops,
// each kit buff of the bot's that went on the member (buffFor) and that its last
// list held and this one does not lapsed (expired, or stripped by a death). Each
// counts on the bot's metrics and in its window of the last hour (BuffsLapsed).
// Off: nothing.
func (f *PartyBuffer) LapseEvent(e botclient.PartySpelled, now time.Time) {
	if !f.active() || e.Kind != botclient.PartySpelledPlayer {
		return
	}
	m := f.w.Party.Members[e.ObjectID]
	if m == nil || m.Buffs == nil {
		return
	}
	buffs := f.build().Kit.Buffs
	weapon := kit.BuffWeapon(buffs, f.wornKind)
	for _, bf := range buffs {
		if _, had := m.Buffs[bf.Skill]; !had || !f.buffFor(bf, e.ObjectID, weapon, m.ClassID) ||
			slices.ContainsFunc(e.Effects, func(x botclient.Effect) bool { return x.SkillID == bf.Skill }) {
			continue
		}
		f.lapses = append(f.lapsesWithin(now), now)
		f.metrics.BuffLapsed()
	}
}

// BuffsLapsed counts the kit buffs that lapsed within the last hour of now
// (Status.BuffsLapsed). Off: 0.
func (f *PartyBuffer) BuffsLapsed(now time.Time) int {
	if f == nil {
		return 0
	}
	return len(f.lapsesWithin(now))
}

// lapsesWithin are the bot's lapse times within lapseWindow of now, dropping the
// older ones.
func (f *PartyBuffer) lapsesWithin(now time.Time) []time.Time {
	i := 0
	for i < len(f.lapses) && now.Sub(f.lapses[i]) >= lapseWindow {
		i++
	}
	f.lapses = f.lapses[i:]
	return f.lapses
}
