package botparty

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Why a demand party ended (Party.Why, DH5; the organizer logs "party demand: <why>").
const (
	WhyDemandFilled = "demand units filled"
	WhyDemandFound  = "demand item found"
	WhyDemandMargin = "demand worth under the margin"
	WhyDemandHold   = "demand hold over"
	WhyDemandOff    = "demand parties off"
)

// HitGap is how many levels above a monster a hitter may stand: the server cuts the drops of a
// monster more than 5 levels under its highest attacker (item/drop.go LevelPenaltyMultiplier),
// and a healer, a buffer or a member marked a non-hitter above that casts nothing offensive at it
// (D59, botclient restraint).
const HitGap = 5

// The bounds of Demand's settings (-demand-parties, -demand-margin).
const (
	DemandPartiesLimit = 100
	DemandMarginLimit  = 1000
)

// Demand is the organizer's demand party policy (DH5, docs/demand-hunts.md): at most Parties
// demand parties at once (0 forms none and ends the live ones); an order's worth an hour at the
// party fielded for it beats its members' EarnHour sum by Margin percent; a demand party ends
// after Hold, and its order and members then join no demand party for Cooldown (DH1's
// demand_hold and demand_cooldown, which bound the exp a demand hunt costs, D59).
type Demand struct {
	Parties        int
	Margin         int64
	Hold, Cooldown time.Duration
}

// DefaultDemand is two demand parties at once, a 20 % margin and DH1's hour hold and cooldown.
func DefaultDemand() Demand {
	return Demand{Parties: 2, Margin: 20, Hold: time.Hour, Cooldown: time.Hour}
}

// HuntOrder is a demand ledger order (DH4, botclient.HuntOrder) as the organizer reads it: the
// monster template NPC of level Level, a kill's worth at a full drop share without and with its
// SPOIL categories, the hunt items it yields with units outstanding (Items, Units: the ledger
// counts the found want claims against them), and the spots holding it. Orders come highest worth
// first.
type HuntOrder struct {
	NPC           int32
	Level         int32
	Drop, Spoiled float64
	Items         []int32
	Units         int64
	Spots         []OrderSpot
}

// OrderSpot is a spot holding an order's template: its maker, the template's share of its spawns,
// its Seven Signs event ("" for none) and the point its leader claims it by (datapack.Spot.Center).
type OrderSpot struct {
	Spot   string
	Share  float64
	Event  string
	Center Point
}

// HuntReach is the farthest a demand party's spot stands from its leader, in straight line on the
// ground: the default persona's spot reach (botclient Spots, max of MaxTravel and Wander), the
// spots a leader claims its hunt spot among. The leader plans no trip to a farther one.
const HuntReach = 40000

// reaches reports s within HuntReach of the bot at p.
func reaches(p Point, s OrderSpot) bool {
	dx, dy := int64(p.X)-int64(s.Center.X), int64(p.Y)-int64(s.Center.Y)
	return dx*dx+dy*dy <= HuntReach*HuntReach
}

// found reports c holding a found want claim on an item of items: the finder takes its sale trip
// (DH1), so it joins no demand party for them.
func found(c *Candidate, items []int32) bool {
	return slices.ContainsFunc(c.Found, func(id int32) bool { return slices.Contains(items, id) })
}

// Hunt is the hunt a demand party is formed for, as its lead carries it to the leader: the
// order's template and level, the spot the leader claims, the order's items, the members above
// Level + HitGap (each one's join or lead marks it a non-hitter, and the leader's drop share
// leaves it out) and the member holding the items' sale route.
type Hunt struct {
	NPC        int32
	Level      int32
	Spot       string
	Items      []int32
	NonHitters []string
	Receiver   string
}

// OrderKill is a bot's solo kill time, in seconds, against a hunt order's template.
type OrderKill struct {
	NPC     int32
	Seconds float64
	// Spots are the makers holding the template that the bot can walk to.
	Spots []string
}

// orderKill is c's kill time against npc, 0 for none known.
func (c *Candidate) orderKill(npc int32) float64 {
	for _, k := range c.OrderKills {
		if k.NPC == npc {
			return k.Seconds
		}
	}
	return 0
}

// walks reports c able to walk to spot, one holding npc (OrderKill.Spots).
func (c *Candidate) walks(npc int32, spot string) bool {
	return slices.ContainsFunc(c.OrderKills, func(k OrderKill) bool { return k.NPC == npc && slices.Contains(k.Spots, spot) })
}

// hitter reports c a hitter of o: it attacks and stands within HitGap of o's level, so the
// party's drop share stays whole.
func hitter(c *Candidate, o *HuntOrder) bool { return c.Attacks && c.Level <= o.Level+HitGap }

// receives reports c holding a sale route for an item of o: a bot that receives by its hunt
// targets (ReceivesByTargets: a workshop hunting it for its crafts, which collects the party's
// crafting loot, #1008), else a bot that sells it (Sells:
// before DH6 a recipe scroll a workshop wants, its scroll sale on).
func receives(c *Candidate, o *HuntOrder) bool {
	ids := c.Sells
	if c.ReceivesByTargets {
		ids = c.HuntTargets
	}
	return slices.ContainsFunc(ids, func(id int32) bool { return slices.Contains(o.Items, id) })
}

// huntSeats reports c a member o's party may seat: a hitter, a bot that hits nothing (a healer or
// buffer under restraint), or a workshop receiving o's items, which above Level + HitGap is
// marked a non-hitter.
func huntSeats(c *Candidate, o *HuntOrder) bool {
	return !c.Attacks || c.Level <= o.Level+HitGap || c.ReceivesByTargets && receives(c, o)
}

// demandCooling reports a bot that joins no demand party yet: one ended on Hold under it.
func (pl *planner) demandCooling(account string) bool {
	t, ok := pl.st.DemandCool[account]
	return ok && pl.now.Before(t)
}

// hunt is the order on npc this pass, nil for none: its units filled, or no ledger.
func (pl *planner) hunt(npc int32) *HuntOrder {
	for i := range pl.hunts {
		if pl.hunts[i].NPC == npc {
			return &pl.hunts[i]
		}
	}
	return nil
}

// huntRate is the worth an hour of o to a party of cs at spot s: its hitters' kills an hour (3600
// over each one's OrderKills), s's share of o's template, times o's worth a kill, spoiled when a
// hitter spoils.
func huntRate(o *HuntOrder, cs []*Candidate, s OrderSpot) float64 {
	var kills float64
	spoils := false
	for _, c := range cs {
		if t := c.orderKill(o.NPC); hitter(c, o) && t > 0 {
			kills += 3600 / t
			spoils = spoils || c.Spoils
		}
	}
	w := o.Drop
	if spoils {
		w = o.Spoiled
	}
	return kills * s.Share * w
}

// beats reports a worth an hour over earn by the Demand margin.
func (pl *planner) beats(rate, earn float64) bool {
	return rate > 0 && rate*100 > earn*float64(100+max(pl.p.Demand.Margin, 0))
}

// huntSpot is the spot of o a party of cs (its leader first) hunts: of those within HuntReach of
// the leader that it can walk to (walks: the leader plans no trip to its hunt spot) whose Seven
// Signs event every member farms (SignsEvents; a spot of no event admits all), the highest share;
// false for none.
func huntSpot(o *HuntOrder, cs []*Candidate) (OrderSpot, bool) {
	var best OrderSpot
	ok := false
	for _, s := range o.Spots {
		if !reaches(cs[0].Position, s) || !cs[0].walks(o.NPC, s.Spot) {
			continue
		}
		if s.Event != "" && slices.ContainsFunc(cs, func(c *Candidate) bool { return !slices.Contains(c.SignsEvents, s.Event) }) {
			continue
		}
		if !ok || s.Share > best.Share {
			best, ok = s, true
		}
	}
	return best, ok
}

// receiver is the member of cs holding o's sale route: a workshop receiving its items, else the
// first hitter that sells one (the leader first), else any member that does; "" for none.
func receiver(o *HuntOrder, cs []*Candidate) string {
	for _, want := range []func(*Candidate) bool{
		func(c *Candidate) bool { return c.ReceivesByTargets },
		func(c *Candidate) bool { return hitter(c, o) },
		func(*Candidate) bool { return true },
	} {
		for _, c := range cs {
			if want(c) && receives(c, o) {
				return c.Character
			}
		}
	}
	return ""
}

// huntFound reports a demand party one of whose members' want claims found an item of its order
// (the finder takes its sale trip, DH1). tend ends such a party (WhyDemandFound) ahead of every
// other reason after its leader's, so a find wins over demand parties turned off, the order's
// units filled, the members' leaving, and the no-spot break (which then sets no PairBans or
// OrderCool for a found party).
func (pl *planner) huntFound(pt *Party) bool {
	return pt.Hunt != nil && slices.ContainsFunc(pl.present(pt), func(c *Candidate) bool { return found(c, pt.Hunt.Items) })
}

// tendHunt ends a live demand party (Demand): demand parties turned off, its order's units filled
// (no order on its template this pass, or none outstanding), past Hold (its order and members then
// cool down for Cooldown), or its worth an hour under the margin over its members' earnings at forming (its
// order then cools down, so it is not formed again at once). A member's kill time it no longer
// reports keeps the last one (rated).
func (pl *planner) tendHunt(pt *Party) {
	o := pl.hunt(pt.Hunt.NPC)
	cs := pl.present(pt)
	switch {
	case pl.p.Demand.Parties <= 0:
		// Before the order: demand parties off read no order (botregistry).
		pl.breakParty(pt, WhyDemandOff)
		return
	case o == nil || o.Units <= 0:
		pt.Units = 0
		pl.breakParty(pt, WhyDemandFilled)
		return
	case pl.since(pt.FormedAt, pl.p.Demand.Hold):
		until := pl.now.Add(pl.p.Demand.Cooldown)
		pl.st.OrderCool[o.NPC] = until
		for _, a := range pt.accounts() {
			pl.st.DemandCool[a] = until
		}
		pl.breakParty(pt, WhyDemandHold)
		return
	}
	pt.Units = o.Units
	cs = pt.rated(cs)
	var share float64
	i := slices.IndexFunc(o.Spots, func(s OrderSpot) bool { return s.Spot == pt.Hunt.Spot })
	if i < 0 {
		pt.Worth = 0
	} else {
		share = o.Spots[i].Share
		pt.Worth = huntRate(o, cs, o.Spots[i])
	}
	if !pl.beats(pt.Worth, pt.Earn) {
		pt.Detail = marginDetail(o, cs, share)
		pl.st.OrderCool[o.NPC] = pl.now.Add(pl.p.Demand.Cooldown)
		pl.breakParty(pt, WhyDemandMargin)
	}
}

// rated is cs with the kill times against pt's hunt it reports, kept in pt.Kills, and for one that
// reports none the last it did: a bot reports only its top orders (botclient orderKills), and an
// order that dropped out of them takes no kill from the party.
func (pt *Party) rated(cs []*Candidate) []*Candidate {
	if pt.Kills == nil {
		pt.Kills = make(map[string]float64)
	}
	npc := pt.Hunt.NPC
	out := slices.Clone(cs)
	for i, c := range cs {
		if t := c.orderKill(npc); t > 0 {
			pt.Kills[c.Account] = t
		} else if t := pt.Kills[c.Account]; t > 0 {
			kept := *c
			kept.OrderKills = []OrderKill{{NPC: npc, Seconds: t}}
			out[i] = &kept
		}
	}
	return out
}

// marginDetail is what huntRate read for a party broken on the margin: the spot's share (0 when
// the order no longer holds it), the order's worth a kill and each member's kill time, "-" for one
// that is no hitter or has none.
func marginDetail(o *HuntOrder, cs []*Candidate, share float64) string {
	var b strings.Builder
	fmt.Fprintf(&b, "share=%.2f drop=%.0f spoiled=%.0f", share, o.Drop, o.Spoiled)
	for _, c := range cs {
		if t := c.orderKill(o.NPC); hitter(c, o) && t > 0 {
			fmt.Fprintf(&b, " %s:%.1fs", c.Character, t)
		} else {
			fmt.Fprintf(&b, " %s:-", c.Character)
		}
	}
	return b.String()
}

// present are the candidates of pt's bots this pass, the leader first.
func (pl *planner) present(pt *Party) []*Candidate {
	var out []*Candidate
	for _, a := range pt.accounts() {
		if c := pl.by[a]; c != nil {
			out = append(out, c)
		}
	}
	return out
}

// demand forms one demand party a pass (docs/demand-hunts.md, "Demand parties"), while fewer than
// Demand.Parties stand: for the first order, highest worth first, that no live party hunts, that
// is not cooling down and that a party of free candidates beats its members' earnings on. Its
// members are the free bots not cooling down from a demand party, composed as group composes them
// (D26, D27: a Damage leader and the nearest healer, within Band, banned with none and counted
// by the XPCutoff), filled to Size: a spoiler first when the order's spoil is worth more, then
// the nearest hitters (within HitGap of the template's level, with a kill time against it) and
// workshops receiving its items. The only rule the order relaxes is the spot: its spot may be
// below the members' band (the leader claims it, botclient). A party needs a spot every member
// may farm (SignsEvents) and a member holding the items' sale route (receiver). It is formed
// finders keepers (Keepers), so the finder keeps what it finds for its sale.
func (pl *planner) demand(free []*Candidate) {
	d := pl.p.Demand
	if d.Parties <= 0 || len(pl.hunts) == 0 || pl.st.AutoOff {
		return
	}
	held := make(map[int32]bool)
	for i := range pl.st.Parties {
		if pt := &pl.st.Parties[i]; pt.State != Broken && pt.Hunt != nil && !pt.Drive {
			held[pt.Hunt.NPC] = true
		}
	}
	if len(held) >= d.Parties {
		return
	}
	free = slices.DeleteFunc(slices.Clone(free), func(c *Candidate) bool { return pl.demandCooling(c.Account) })
	for i := range pl.hunts {
		o := &pl.hunts[i]
		if held[o.NPC] || o.Units <= 0 || pl.now.Before(pl.st.OrderCool[o.NPC]) {
			continue
		}
		if pl.formHunt(o, free) {
			return
		}
	}
}

// formHunt forms the best party of free for o, the leaders tried from the heaviest down as group
// tries them; false for none that beats the margin.
func (pl *planner) formHunt(o *HuntOrder, free []*Candidate) bool {
	size := pl.size()
	for _, d := range free {
		if d.Role() != RoleDamage || d.Stranded || !hitter(d, o) || d.orderKill(o.NPC) <= 0 || found(d, o.Items) {
			continue
		}
		g := solo(d)
		used := map[string]bool{d.Account: true}
		take := func(want func(*Candidate) bool) bool {
			c := pl.nearest(g, free, used, func(c *Candidate) bool { return !c.Stranded && huntSeats(c, o) && !found(c, o.Items) && want(c) })
			if c != nil {
				used[c.Account] = true
				g.add(c)
			}
			return c != nil
		}
		if !take((*Candidate).healer) {
			continue
		}
		if o.Spoiled > o.Drop && !d.Spoils {
			take(func(c *Candidate) bool { return c.Spoils && hitter(c, o) && c.orderKill(o.NPC) > 0 })
		}
		for len(g.accounts) < size && take(func(c *Candidate) bool {
			return hitter(c, o) && c.orderKill(o.NPC) > 0 || c.ReceivesByTargets && receives(c, o)
		}) {
		}
		cs := append([]*Candidate{d}, g.added...)
		s, ok := huntSpot(o, cs)
		recv := receiver(o, cs)
		var earn float64
		for _, c := range cs {
			earn += c.EarnHour
		}
		rate := huntRate(o, cs, s)
		if !ok || recv == "" || !pl.beats(rate, earn) {
			continue
		}
		h := &Hunt{NPC: o.NPC, Level: o.Level, Spot: s.Spot, Items: slices.Clone(o.Items), Receiver: recv}
		for _, c := range cs {
			if c.Level > o.Level+HitGap {
				h.NonHitters = append(h.NonHitters, c.Character)
			}
		}
		kills := make(map[string]float64)
		for _, c := range cs {
			if t := c.orderKill(o.NPC); t > 0 {
				kills[c.Account] = t
			}
		}
		pl.st.Parties = append(pl.st.Parties, Party{
			ID:          pl.st.NextID,
			Kills:       kills,
			Leader:      Member{Account: d.Account, Character: d.Character},
			Members:     members(g.added),
			Keepers:     true,
			Hunt:        h,
			Earn:        earn,
			Units:       o.Units,
			Worth:       rate,
			FormedAt:    pl.now,
			Since:       pl.now,
			GoneSince:   map[string]time.Time{},
			BehindSince: map[string]time.Time{},
			Ordered:     map[string]bool{},
		})
		pl.st.NextID++
		return true
	}
	return false
}

// nonHitter reports the bot named name a non-hitter of pt's hunt.
func (pt *Party) nonHitter(name string) bool {
	return pt.Hunt != nil && slices.Contains(pt.Hunt.NonHitters, name)
}
