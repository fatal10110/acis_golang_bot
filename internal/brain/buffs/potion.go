package buffs

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// potion is the build's buff potion (GearClass.BuffPotion) and its datapack
// entry; false when the build drinks none or the travel map knows no such potion.
func (f *Buffs) potion() (int32, botclient.BuffPotion, bool) {
	id := view.GearClass(f.build()).BuffPotion
	if id == 0 || f.travel == nil {
		return 0, botclient.BuffPotion{}, false
	}
	bp, ok := f.travel.BuffPotions()[id]
	return id, bp, ok
}

// PotionRule drinks the build's buff potion (potion) at the bot's spot, or a
// member of a bot party beside its leader (besideLeader), out of combat with no
// attacker on it and standing, while no effect of the potion's stack type with
// an equal or higher order is on the bot (covered): a support bot's Haste or
// Acumen, the Newbie Guide's beginner buffs or the potion's own effect. One
// UseItem goes out per potion, then none for buffPotionWait unless its effect
// shows, the use read from combat's record of the items used (UsedAt); the frame
// pacer bounds the rest. Off, or with combat off (whose record bounds it): no
// match.
func (f *Buffs) PotionRule(now time.Time) (Action, bool) {
	if !f.active() {
		return Action{}, false
	}
	s := &f.w.Self
	farm := f.spots.Farm()
	atSpot := (farm.Held || farm.Beside) && farm.Arrived
	if !atSpot && !f.besideLeader(now) || s.InCombat || s.Sitting || len(f.combat.Attackers(now)) > 0 {
		return Action{}, false
	}
	id, bp, ok := f.potion()
	if !ok {
		return Action{}, false
	}
	if at, used := f.combat.UsedAt(id); used && now.Sub(at) < buffPotionWait {
		return Action{}, false
	}
	if f.covered(bp.Stack(), now) {
		return Action{}, false
	}
	it, ok := f.w.Inventory.ByTemplate(id)
	if !ok || it.Count <= 0 {
		return Action{}, false
	}
	return view.UseItemAction(it), true
}

// besideLeader reports whether the bot is a join member of its bot party off its
// leader's gatekeeper trip, its leader within partyBuffReach of it, in sight or
// at its last reported position: it holds no spot to drink at, and is where the
// party is (#1092). Town is no bar: the member goes where its leader goes.
func (f *Buffs) besideLeader(now time.Time) bool {
	if f.cfg == nil || !view.InBotParty(f.w, view.Slot(f.cfg)) || view.Leading(f.w) || f.hooks.PartyTrip != nil && f.hooks.PartyTrip() || f.hooks.MateAt == nil {
		return false
	}
	at, ok := f.hooks.MateAt(f.w.Party.LeaderID, now)
	return ok && dist2(f.w.Self.Position(now), at) <= partyBuffReach*partyBuffReach
}

// covered reports whether an effect on the bot that has not run out at now has
// the stack type of want with an equal or higher order, at the level the bot's
// abnormals list it at: the server would not land want over it.
func (f *Buffs) covered(want botclient.StackEffect, now time.Time) bool {
	for id, end := range f.w.Buffs {
		if !end.IsZero() && !end.After(now) {
			continue
		}
		st, ok := f.travel.StackOf(id, f.w.BuffLevels[id])
		if ok && st.Kind() == want.Kind() && st.Order() >= want.Order() {
			return true
		}
	}
	return false
}

// PotionRow is the comfort tier's buff potion purchase: a trip's worth of the
// build's buff potion (one per effect time of TripMinutes, margin included),
// from a spawned merchant, less what the bot carries, within the weight the
// supplies leave under BuyLoad. A Restock row of it buys it instead. The shop
// errand turns the row into its own. Off: none.
func (f *Buffs) PotionRow() (usemeter.Row, bool) {
	if f == nil || f.w == nil || f.p == nil || f.build == nil {
		return usemeter.Row{}, false
	}
	id, bp, ok := f.potion()
	if !ok || bp.Lasts() <= 0 || !f.travel.SpawnedSold()[id] {
		return usemeter.Row{}, false
	}
	if _, ok := view.RestockOf(f.w, f.p, id); ok {
		return usemeter.Row{}, false
	}
	n := view.TripCount(f.p, 1/bp.Lasts().Minutes()) - view.Carried(f.w, id)
	sup := f.meter.Supplies()
	if room, capped := f.meter.WeightCap(sup); capped {
		weights := f.travel.Weights()
		for _, s := range sup {
			room -= int64(s.Count) * int64(weights[s.Item])
		}
		if wt := weights[id]; wt > 0 {
			n = min(n, int32(max(room, 0)/int64(wt)))
		}
	}
	return usemeter.Row{Item: id, Count: n}, n > 0
}
