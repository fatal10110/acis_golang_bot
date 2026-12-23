package supplytrip

import (
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// due is the cause of a supply trip due at now, CauseNone for none, never within
// supplyTripGap of the last trip: the bot leader of a join member with no spot
// teleported away (leaderTeleported); else the triggers (cause), read every
// supplyCheck at the bot's spot, or for a join member of its bot party within
// GatherRange of its leader (nearSlotLeader), and last a town bot's farming spell
// over (CauseRotation) or a workshop's hunting spell (CauseWorkshop).
func (s *SupplyTrip) due(now time.Time) Cause {
	if s.d.Cfg == nil || s.d.Cfg.Travel == nil || !s.endedAt.IsZero() && now.Sub(s.endedAt) < supplyTripGap {
		return CauseNone
	}
	if s.leaderTeleported(now) {
		return CauseLeader
	}
	farm := s.d.Spots.Farm()
	if !((farm.Held || farm.Beside) && farm.Arrived) && !s.nearSlotLeader(now) || now.Before(s.checkAt) {
		return CauseNone
	}
	s.checkAt = now.Add(supplyCheck)
	c := s.triggers(now)
	h := &s.d.Hooks
	if c == CauseStash && (h.StashOpen == nil || !h.StashOpen(now)) {
		c = CauseNone
	}
	switch {
	case c != CauseNone:
	case h.FarmOver != nil && h.FarmOver(now):
		c = CauseRotation
	case h.HuntOver != nil && h.HuntOver(now):
		c = CauseWorkshop
	}
	return c
}

// triggers is the first trigger of a supply trip that holds (docs/items.md section
// 7), CauseNone for none: a death penalty it has no Scroll: Recovery for and can buy
// one, a consumable it uses fighting runs out within ReturnMinutes, its HP potions
// are gone, its load is past ReturnLoad with ShedMin to shed, or in the half-speed
// band with anything to shed, or it carries the price of the gear goal, or it found
// a scroll a workshop wants, or a customer sale it buys names it, or, last, in the
// half-speed band with nothing to shed, it carries kept items it does not use to
// stash (CauseStash; due holds it while the stash is not open). The Extra supplies
// and the Scrolls of Escape count toward none. Without the shop none of the triggers
// that buy or sell at a merchant holds.
func (s *SupplyTrip) triggers(now time.Time) Cause {
	w, p := s.d.World, s.d.Persona
	potion := view.SupplyPotion(w, p, s.d.Cfg.Travel) != 0
	var potions int32
	for _, id := range p.Potions {
		potions += view.Carried(w, id)
	}
	if potion && potions > 0 {
		s.potions = true
	}
	// A trip to buy or sell at a merchant is of no use without the shop.
	shop := s.d.Shop != nil
	h := &s.d.Hooks
	switch {
	case s.d.Deathpenalty.Trip():
		return CausePenalty
	case shop && s.runsOut():
		return CauseRunOut
	case shop && potion && s.potions && potions == 0:
		return CausePotions
	case shop && s.LoadSendsHome():
		return CauseLoad
	case shop && h.GearPaid != nil && h.GearPaid():
		return CauseGear
	case h.DemandFound != nil && h.DemandFound():
		return CauseSale
	case h.BuyCalled != nil && h.BuyCalled(now):
		return CauseBuy
	case s.overloaded() && view.Slowed(w) && h.Stash != nil && h.Stash():
		return CauseStash
	}
	return CauseNone
}

// runsOut reports whether a consumable the bot carries runs out within
// Supply.ReturnMinutes of fighting at the use meter's rate: the shots of a weapon it
// uses or will, or its HP potions when a merchant sells one, or a reagent of its kit
// falls under its ReagentCastsMin sum. One it carries none of does not count: a bot
// that could not buy it farms without it.
func (s *SupplyTrip) runsOut() bool {
	w, p := s.d.World, s.d.Persona
	mins := float64(p.Supply.ReturnMinutes)
	if mins <= 0 {
		return false
	}
	low := func(ids []int32, rate float64) bool {
		var n int32
		for _, id := range ids {
			n += view.Carried(w, id)
		}
		return n > 0 && float64(n) < rate*mins
	}
	for _, mw := range s.d.Shots.Meter() {
		if len(mw.Shots) > 0 && low(mw.Shots, s.d.Meter.Rate(mw.Shots, s.d.Meter.FirstShotRate(mw))) {
			return true
		}
	}
	return view.SupplyPotion(w, p, s.d.Cfg.Travel) != 0 && low(p.Potions, s.d.Meter.Rate(p.Potions, p.Supply.PotionsPerHour/60)) || s.d.Shop.ReagentShort()
}

// LoadSendsHome reports whether the load sends the bot to town to shed it
// (CauseLoad): past Supply.ReturnLoad (overloaded) with Supply.ShedMin percent of the
// limit to shed, or in the half-speed band (view.Slowed) with anything to shed. The
// shop visit sells junk under Shop.SellAt stacks then, so the trip sheds it. It is
// the shop's Hooks.LoadSendsHome (D71 row 19). Off: false.
func (s *SupplyTrip) LoadSendsHome() bool {
	if !s.on() || !s.overloaded() {
		return false
	}
	shed := s.shed()
	return shed*100 >= int64(s.d.World.Self.MaxLoad)*int64(s.d.Persona.Supply.ShedMin) || view.Slowed(s.d.World) && shed > 0
}

// overloaded reports whether the load is past Supply.ReturnLoad percent of the
// weight limit.
func (s *SupplyTrip) overloaded() bool {
	self, pct := &s.d.World.Self, s.d.Persona.Supply.ReturnLoad
	return pct > 0 && self.MaxLoad > 0 && int64(self.Load)*100 > int64(self.MaxLoad)*int64(pct)
}

// shed is the weight a town visit takes off the bot: the junk it sells
// (ShopPolicy.SellAt) and what the trip in town hook hands off
// (SupplyPolicy.HandOff). Items it keeps with nowhere to go shed nothing.
func (s *SupplyTrip) shed() int64 {
	var w int64
	if f := s.d.Persona.Supply.HandOff; f != nil {
		w = max(f(s.d.World), 0)
	}
	if s.d.Persona.Shop.SellAt <= 0 || s.d.Cfg == nil || s.d.Cfg.Travel == nil {
		return w
	}
	weights := s.d.Cfg.Travel.Weights()
	for _, it := range s.d.Shop.Junk() {
		w += int64(it.Count) * int64(weights[it.TemplateID])
	}
	return w
}

// slotMember reports whether the bot is a join member of its bot party with no spot
// farmed, out of town at now: the party a member's supply trip answers for
// (docs/parties/members.md, "Events"). In town a recall would land it in a town
// again, so it takes no trip there.
func (s *SupplyTrip) slotMember(now time.Time) bool {
	slot := view.Slot(s.d.Cfg)
	farm := s.d.Spots.Farm()
	return slot.Kind == botclient.CommandJoin && view.InBotParty(s.d.World, slot) && !view.Leading(s.d.World) &&
		!(farm.Held || farm.Beside) && !s.inTown(now)
}

// leaderTeleported reports whether a join member's bot leader teleported away (the
// leader watch's teleported, not seen since, the bot not yet landed and not on the
// leader's gatekeeper trip) and the member can recall at now: it carries a Scroll of
// Escape and nothing attacks it. Without either it follows the leader's last
// reported position instead (rule "follow").
func (s *SupplyTrip) leaderTeleported(now time.Time) bool {
	v := s.d.Death.Watch()
	if !s.slotMember(now) || s.partyTrip() || v.Lost.IsZero() || !v.Teleported || v.Seen || v.Home || v.Name != slotLeader(view.Slot(s.d.Cfg)) {
		return false
	}
	if _, ok := s.d.World.Inventory.ByTemplate(scrollOfEscape); !ok {
		return false
	}
	return view.SafeToEscape(s.d.World, now)
}

// partyTrip reports whether the bot is on its leader's gatekeeper trip as a member.
func (s *SupplyTrip) partyTrip() bool { return s.d.Trip.Follow() && s.d.Trip.Active() }

// nearSlotLeader reports whether a join member of its bot party is within
// LeadPolicy.GatherRange of its leader, in sight or where last reported
// (PartyMemberPosition): where its triggers are read in place of a spot.
func (s *SupplyTrip) nearSlotLeader(now time.Time) bool {
	if !s.slotMember(now) {
		return false
	}
	w := s.d.World
	var pos Point
	if o := w.Objects[w.Party.LeaderID]; o != nil {
		pos = o.Position(now)
	} else if m := w.Party.Members[w.Party.LeaderID]; m != nil && !m.PosAt.IsZero() {
		pos = m.Pos
	} else {
		return false
	}
	r := int64(s.d.Persona.Lead.WithDefaults().GatherRange)
	return horizontal2(w.Self.Position(now), pos) <= r*r
}

// slotLeader is the name of the leader a join slot names.
func slotLeader(c botclient.Command) string {
	name, _, _ := strings.Cut(c.Arg, " ")
	return name
}

// inTown reports whether the bot stands in a town at now: the town zone of the travel
// map (a gatekeeper's place) holding its ground plan, else the town nearest within
// StoreTownRadius. The zone carries a town past the circle where it reaches farther
// (Gludio's west part, #974).
func (s *SupplyTrip) inTown(now time.Time) bool {
	at := s.d.World.Self.Position(now)
	if s.d.Cfg != nil && s.d.Cfg.Travel != nil {
		for _, z := range s.d.Cfg.Travel.Zones().Towns {
			if !z.HoldsXY(at.X, at.Y) {
				continue
			}
			for _, t := range s.travelTowns() {
				if z.HoldsXY(t.X, t.Y) {
					return true
				}
			}
		}
	}
	t := s.nearestTown(at)
	return t != nil && botclient.Dist2D(at, *t) <= botclient.StoreTownRadius
}
