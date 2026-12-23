package partybuffer

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// BuffReach is the row "buff reach": it walks a buffer member of its bot party
// toward a living member whose kit buff is due but out of its reach (reachTarget):
// out of combat, not leading, under no order, on no errand or party trip. Row
// "rebuff" casts once the member is in reach. A walk that ends unreachable holds
// the next for buffRetry. Pacing: the walker's GoTo, one segment per decision
// through the frame pacer; no cast. Off, or with no walker: no match.
func (f *PartyBuffer) BuffReach(now time.Time) (Action, bool) {
	if !f.active() || f.walker == nil || f.stand == nil {
		return Action{}, false
	}
	s, v := &f.w.Self, &f.walk
	if s.InCombat || now.Before(v.heldUntil) || view.Leading(f.w) || !view.InBotParty(f.w, view.Slot(f.cfg)) ||
		f.orders.Staying() || f.orders.Following() != 0 || f.orders.Assisting() != 0 ||
		f.hooks.PartyTrip != nil && f.hooks.PartyTrip() || f.onErrand != nil && f.onErrand() || f.rest.Withheld(now) {
		v.id = 0
		return Action{}, false
	}
	id, at, ok := f.reachTarget(now)
	if !ok {
		v.id = 0
		return Action{}, false
	}
	if s.Sitting {
		return f.stand.Action(now), true
	}
	repath := int64(f.p.Follow.Repath)
	if v.id != id || dist2(v.anchor, at) > repath*repath {
		v.id, v.anchor = id, at
	}
	a, st := f.walker.GoTo(v.anchor, buffWalkArrive, walk.Place, now)
	switch st {
	case walk.Unreachable:
		v.id, v.heldUntil = 0, now.Add(buffRetry)
		return Action{}, false
	case walk.Arrived:
		return Action{}, false
	}
	return a, true
}

// reachTarget is the first living member of the bot's party, by object id,
// within GatherRange plus partyBuffReach of the bot (a member farther is behind:
// the leader's gather brings it in) on whom a kit buff of the bot is due that
// row "rebuff" cannot cast from where the bot stands: a Party buff with the
// member past partyBuffReach, or any buff with the member out of sight; at is
// where it stands (MateAt). A buff the bot could not cast now (CastReady,
// buffRetry, a held party skill) walks nowhere.
func (f *PartyBuffer) reachTarget(now time.Time) (id int32, at Point, ok bool) {
	s := &f.w.Self
	buffs := f.build().Kit.Buffs
	if !slices.ContainsFunc(buffs, memberBuff) {
		return 0, Point{}, false
	}
	weapon, held, from := kit.BuffWeapon(buffs, f.wornKind), f.combat.PartySkillHeld(now), s.Position(now)
	far := int64(f.p.Lead.WithDefaults().GatherRange) + partyBuffReach
	for _, k := range slices.Sorted(maps.Keys(f.w.Party.Members)) {
		m := f.w.Party.Members[k]
		pos, seen, known := f.MateAt(k, now)
		if m.HP <= 0 || !known || dist2(from, pos) > far*far || seen && !f.combat.MaySupport(k, now) {
			continue
		}
		near := seen && dist2(from, pos) <= partyBuffReach*partyBuffReach
		for _, bf := range buffs {
			if !f.buffFor(bf, k, weapon, m.ClassID) || near || seen && !bf.Party || bf.Party && held {
				continue
			}
			on := k
			if bf.Party {
				on = s.ObjectID
			}
			if f.combat.BuffDue(k, bf.Skill, now) && f.combat.CastReady(bf.Skill, now) && now.Sub(f.buffs.BuffedAt(on, bf.Skill)) >= buffRetry {
				return k, pos, true
			}
		}
	}
	return 0, Point{}, false
}

// buffFor reports whether kit buff bf goes on patient id of class at all, the
// bot wielding weapon: a Self buff, a cubic summon and a non-Party buff of a
// caster-centred datapack target only on the bot, and only a buff that fits
// (Buff.Fits). As the present kitBuffFor, so a member's buff is due by combat's
// BuffDue (a cubic summon is never a member's).
func (f *PartyBuffer) buffFor(bf botclient.Buff, id int32, weapon string, class int32) bool {
	if id != f.w.Self.ObjectID {
		sk, known := view.SkillData(f.w, f.travel, bf.Skill)
		if !memberBuff(bf) || !bf.Party && known && combat.CasterCentered(sk.Target) {
			return false
		}
	}
	return bf.Fits(weapon, class)
}

// wornKind is the datapack kind of the weapon the bot wields, FIST with none
// (the class's fists) and "" for one the travel map does not know (a third copy,
// with combat's and buffs').
func (f *PartyBuffer) wornKind() string {
	var w botclient.Worn
	for _, it := range f.w.Inventory.Items {
		w.PutEquipped(it)
	}
	kind := "FIST"
	if it := w.Weapon(); it.ObjectID != 0 {
		kind = ""
		if f.travel != nil {
			if tmpl, ok := f.travel.WornTemplate(it.TemplateID); ok {
				kind = tmpl.Kind
			}
		}
	}
	return kind
}
