package trip

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// Trip search bounds (docs/navigation.md, "Cost bounds").
const (
	// searchExpand caps the nodes one trip search expands: running out of it is
	// no trip for now.
	searchExpand = 256
	// searchSpeed is the speed a trip's walks are timed at before UserInfo
	// reports the bot's.
	searchSpeed = 100
)

// Kind is what a node of the trip search is.
type Kind uint8

const (
	// KindHere is where the bot stands.
	KindHere Kind = iota
	// KindGatekeeper is a gatekeeper by its index in the travel map.
	KindGatekeeper
	// KindDestination is a destination by its point (many gatekeepers share
	// one).
	KindDestination
	// KindSpot is a spot by its index in the registry.
	KindSpot
	// KindTown is a town by its index in the towns searched for.
	KindTown
)

// Key names a node of the trip search.
type Key struct {
	Kind Kind
	I    int
	At   Point
}

// Label is the cheapest way the trip search found to a node so far.
type Label struct {
	Key Key
	// Place is where the node lies on the navigation.
	Place walk.NavPoint
	Cost  float64
	// Price is the path's fares and Hops counts its teleports.
	Price int32
	Hops  int
	// GK and Dest are the path's first teleport, GK -1 before one.
	GK   int
	Dest Destination
}

// Query is what a trip search looks for (PlanQuery, SearchPath).
type Query struct {
	// Towns and Within are the goal of PlanPath's town search; Tiers the spots
	// it looks for, in order, when Towns is nil.
	Towns  []Point
	Within float64
	Tiers  []func(int) bool
	// Landing, when set, is the goal instead: a destination the label passes,
	// the label carrying the landing's place, the path's fares and its
	// teleports. It is asked of a destination when the search pops it, the
	// cheapest first, and may be costly (the trainer errand's hop runs planner
	// searches in it).
	Landing func(Label) bool
	// GateWalk, when set, is asked besides the abstract graph of each walk to a
	// gatekeeper the search takes.
	GateWalk func(from, to walk.NavPoint) bool
	// MaxHops, when positive, bounds the path's teleports; NoGap lets the search
	// run within TravelPolicy.Gap of the last trip.
	MaxHops int
	NoGap   bool
	// Budget is the most the path's fares may sum to, set by PlanQuery.
	Budget int32
}

// PlanTrip plans a trip when the spot rule found no spot to claim in walking
// reach of here, where the bot stands: Dijkstra over here, the gatekeepers,
// their destinations and the spots that fit the bot's level and have room
// (docs/navigation.md, "Consumers"). A walk costs its abstract distance over
// the bot's speed, priced at TravelPolicy.SecondPrice a second, and only joins
// two points of one SCC whose straight line is within SpotPolicy.MaxTravel; a
// teleport costs its adena, the path's teleports together no more than the bot
// carries and the persona allows. The trip is the cheapest path's first
// teleport: once it lands the spot rule picks again, and plans the next
// teleport, if any, from there at once (the onward count), on a path of no more
// teleports than the rest of the last, so a chain of trips ends. Labels are
// kept per node while no other there is as cheap, as dear and as short in
// teleports, so the budget never prunes the only path within it.
//
// full lets a leader of bot members (the spot weight its party) with no spot
// of the band in reach to claim or farm beside fall back, when no path reaches
// a spot with room for its party under the cap (#860): to one its party fits
// within the spot's limit, as the claim takes it (SpotPolicy.Overflow), else to
// any, where it farms beside (SpotPolicy.Beside). Each is a search of its own
// after the last found nothing, so a spot with room under the cap comes first
// however dearer its path. It is Hooks.PlanTrip of the spots.
func (t *Trip) PlanTrip(here walk.NavPoint, now time.Time, full bool) {
	if !t.on() || t.d.Spots == nil || t.d.Cfg.Spots == nil {
		return
	}
	defer t.d.Spots.CloseFights(t.d.Spots.OpenFights(now))
	r, p, w := t.d.Cfg.Spots, &t.d.Persona.Spots, view.SpotWeight(t.d.World, view.Slot(t.d.Cfg))
	lo, hi, _ := t.d.Spots.FitBand()
	band := func(i int) bool { return t.d.Spots.FitsBand(t.d.Spots.Spot(i), lo, hi, now) }
	tiers := []func(int) bool{func(i int) bool { return band(i) && r.HasRoomFor(i, w) }}
	if full && p.Overflow {
		tiers = append(tiers, func(i int) bool { return band(i) && r.WithinLimit(i, w) })
	}
	if full && p.Beside {
		tiers = append(tiers, band)
	}
	t.PlanPath(here, now, nil, 0, tiers...)
}

// StarterTrip is PlanTrip for a pre-nuke mystic (starter mode, #915) that fits
// no spot by the model and has no starter spot in walking reach (the starter
// claim found none): its goal is a starter spot with room for it under the cap,
// else, with SpotPolicy.Overflow, within the spot's limit, so an orc mystic
// under 7 left in a town far from its village takes the gatekeeper back to one.
// It reports whether it planned a trip.
//
// onward is the trip's onward count before PlanTrip took it: a landing on the
// way plans the next teleport at once. It is Hooks.StarterTrip of the spots
// (D71 row 23).
func (t *Trip) StarterTrip(here walk.NavPoint, now time.Time, onward int) bool {
	if !t.on() || t.d.Spots == nil || t.d.Cfg.Spots == nil || !t.d.Spots.StarterMode() {
		return false
	}
	defer t.d.Spots.CloseFights(t.d.Spots.OpenFights(now))
	r := t.d.Cfg.Spots
	t.onward = onward
	starter := func(i int) bool { return t.d.Spots.StarterFits(t.d.Spots.Spot(i), now) }
	tiers := []func(int) bool{func(i int) bool { return starter(i) && r.HasRoomFor(i, 1) }}
	if t.d.Persona.Spots.Overflow {
		tiers = append(tiers, func(i int) bool { return starter(i) && r.WithinLimit(i, 1) })
	}
	return t.PlanPath(here, now, nil, 0, tiers...)
}

// How far under the bot's level a spot lies, level less its highest monster's,
// decides which a lower trip takes first. The numbers are the outcome log of the
// solo stays at levels 56 to 68 in the home runs 091417a and a0f1252 (#1425),
// which grouped them by levels under the bot (a stay's own level is the bot's at
// its start, not the spot's MaxLevel, so the buckets are near, not exact): 11 to
// 20 levels under gave the best exp an hour at about 3 deaths an hour (5.0M and
// 3.9M); 21 to 30 and beyond are safe (0.01 to 0.7 deaths an hour) and pay 1.2M
// to 2.6M; 4 to 10 pay 1.4M to 2.3M at 8 to 9 deaths an hour. So the first tier
// is lowerBest to lowerBestEnd levels under, then every spot further under, then
// the nearer ones the lower fit still passes.
const (
	lowerBest    = 11
	lowerBestEnd = 20
)

// LowerTrip is StarterTrip for a solo bot that fits no spot of its level by the
// model, holds none that fits and has no spot under its level window in walking
// reach (the spots' lower claim found none, #1425): the gatekeeper takes it to
// one, so a bot in Rune or Goddard whose spots of its level all fail the model
// does not stand idle till a party order. Its goal is a spot that passes the
// lower fit with room for it under the cap, else, with SpotPolicy.Overflow,
// within the spot's limit, as the lower claim takes it: the spots lowerBest to
// lowerBestEnd levels under the bot first, then those further under, then the
// nearer ones, each a search of its own, so the best tier comes first however
// dearer its path (PlanQuery: the fare within TravelPolicy.MaxPrice and the adena
// it carries, the gap since its last trip). It reports whether it planned a trip.
//
// onward is the trip's onward count before PlanTrip took it: a landing on the way
// plans the next teleport at once. The tier is the trip's goal only: the lower
// claim after the landing takes the highest spot of its window in reach, not
// necessarily the goal's tier (#1457). It is Hooks.LowerTrip of the spots (D71
// row 23).
func (t *Trip) LowerTrip(here walk.NavPoint, now time.Time, onward int) bool {
	if !t.on() || t.d.Spots == nil || t.d.Cfg.Spots == nil {
		return false
	}
	defer t.d.Spots.CloseFights(t.d.Spots.OpenFights(now))
	r := t.d.Cfg.Spots
	t.onward = onward
	level := int(t.d.World.Self.Level)
	// The cheap checks go first: the model runs on a spot only of its tier.
	tier := func(from, to int, room func(int) bool) func(int) bool {
		return func(i int) bool {
			sp := t.d.Spots.Spot(i)
			under := level - sp.MaxLevel
			return under >= from && under <= to && room(i) && t.d.Spots.LowerFits(sp, now)
		}
	}
	bands := [][2]int{{lowerBest, lowerBestEnd}, {lowerBestEnd + 1, math.MaxInt}, {0, lowerBest - 1}}
	var tiers []func(int) bool
	for _, band := range bands {
		tiers = append(tiers, tier(band[0], band[1], func(i int) bool { return r.HasRoomFor(i, 1) }))
	}
	if t.d.Persona.Spots.Overflow {
		for _, band := range bands {
			tiers = append(tiers, tier(band[0], band[1], func(i int) bool { return r.WithinLimit(i, 1) }))
		}
	}
	return t.PlanPath(here, now, nil, 0, tiers...)
}

// PlanPath is PlanTrip's search, its goal a fitting spot that one of tiers
// passes when towns is nil, each tier a search of its own in order, else a
// landing in one of towns: a destination within within of it (StoreTownRadius
// for a town, the arena's landing radius for the arena). It reports whether it
// planned a trip.
func (t *Trip) PlanPath(here walk.NavPoint, now time.Time, towns []Point, within float64, tiers ...func(int) bool) bool {
	return t.PlanQuery(here, now, Query{Towns: towns, Within: within, Tiers: tiers})
}

// PlanQuery is PlanPath for any Query: it plans the cheapest path that reaches
// the query's goal and takes its first teleport as the bot's trip.
func (t *Trip) PlanQuery(here walk.NavPoint, now time.Time, q Query) bool {
	if !t.on() {
		return false
	}
	m, p, s := t.d.Cfg.Travel, &t.d.Persona.Travel, &t.d.World.Self
	onward := t.onward
	// A karma bot takes no gatekeeper (players.properties KarmaPlayerCanUseGK,
	// folk_bypass.go): it walks its karma route (docs/pvp/karma.md).
	if m == nil || t.v.Active() || p.MaxPrice <= 0 || s.Karma > 0 || (onward == 0 && !q.NoGap && !t.endedAt.IsZero() && now.Sub(t.endedAt) < p.Gap) {
		return false
	}
	t.onward = 0
	if onward > 0 && (q.MaxHops == 0 || onward < q.MaxHops) {
		q.MaxHops = onward
	}
	q.Budget = t.budget()
	l, ok := t.SearchPath(here, now, q)
	if !ok {
		return false
	}
	g := m.Gate(l.GK)
	t.v = errand.NewVisit(g.NPCID(), g.At())
	t.step, t.gk, t.dest, t.onward, t.price, t.goal = stepTalk, l.GK, l.Dest, l.Hops-1, int64(l.Price), l.Place.At
	return true
}

// budget is the most one trip may cost the bot: Travel.MaxPrice, and no more
// than the adena it carries.
func (t *Trip) budget() int32 {
	return int32(min(int64(t.d.Persona.Travel.MaxPrice), view.Adena(t.d.World)))
}

// gateOpen reports whether the bot's trip search takes gatekeeper gi at now:
// every standard one; a dungeon gatekeeper only in Seven Signs member mode, its
// way out always, its way in while the membership opens its seal.
func (t *Trip) gateOpen(gi int, now time.Time) bool {
	m := t.d.Cfg.Travel
	if gi < m.Gatekeepers() {
		return true
	}
	g := m.Gate(gi)
	if !t.d.Persona.SevenSigns.Member(t.d.World.Self.Name) {
		return false
	}
	return g.Seal() == 0 || t.hooks.SignsEnters != nil && t.hooks.SignsEnters(g.Seal(), now)
}

// SearchPath is PlanPath's Dijkstra from here, which plans nothing: the label
// of the cheapest path to the query's goal, within its budget and its hops. It
// reads the bot's shuns and the gatekeepers' seals but changes nothing of the
// trip. False for a trip off, with no map, or no way.
func (t *Trip) SearchPath(here walk.NavPoint, now time.Time, q Query) (Label, bool) {
	if !t.on() || t.d.Cfg.Travel == nil || t.d.Walker == nil || t.d.Spots == nil {
		return Label{}, false
	}
	m, p, s := t.d.Cfg.Travel, &t.d.Persona.Travel, &t.d.World.Self
	maxHops := math.MaxInt
	if q.MaxHops > 0 {
		maxHops = q.MaxHops
	}
	budget := q.Budget
	speed := float64(max(s.RunSpeed, s.WalkSpeed))
	if speed <= 0 {
		speed = searchSpeed
	}
	walkCost := func(d float64) float64 { return d / speed * float64(p.SecondPrice) }
	reach := int64(t.d.Persona.Spots.MaxTravel) * int64(t.d.Persona.Spots.MaxTravel)
	type located struct {
		p  walk.NavPoint
		ok bool
	}
	gks := make(map[int]located)
	tiers := q.Tiers
	if q.Towns != nil || q.Landing != nil {
		tiers = []func(int) bool{nil}
	}
	for _, fits := range tiers {
		labels := make(map[Key][]Label)
		open := []Label{{Key: Key{Kind: KindHere}, Place: here, GK: -1}}
		push := func(l Label) {
			for _, o := range labels[l.Key] {
				if o.Cost <= l.Cost && o.Price <= l.Price && o.Hops <= l.Hops {
					return
				}
			}
			labels[l.Key] = append(labels[l.Key], l)
			open = append(open, l)
		}
		for expanded := 0; len(open) > 0 && expanded < searchExpand; {
			k := 0
			for j := range open {
				if open[j].Cost < open[k].Cost {
					k = j
				}
			}
			l := open[k]
			open[k] = open[len(open)-1]
			open = open[:len(open)-1]
			expanded++
			switch l.Key.Kind {
			case KindSpot, KindTown:
				return l, true
			case KindDestination:
				if q.Landing != nil {
					if q.Landing(l) {
						return l, true
					}
					if l.Hops >= maxHops {
						continue
					}
				}
			case KindGatekeeper:
				if l.Hops >= maxHops {
					continue
				}
				for _, d := range m.Gate(l.Key.I).Dests() {
					price := l.Price + d.Price()
					if price > budget {
						continue
					}
					dp, ok := t.d.Walker.Locate(d.At())
					if !ok {
						continue
					}
					gk, first := l.GK, l.Dest
					if gk < 0 {
						gk, first = l.Key.I, d
					}
					dl := Label{Key: Key{Kind: KindDestination, At: d.At()}, Place: dp, Cost: l.Cost + float64(d.Price()), Price: price, Hops: l.Hops + 1, GK: gk, Dest: first}
					push(dl)
					for ti, town := range q.Towns {
						if botclient.Dist2D(d.At(), town) <= q.Within {
							dl.Key = Key{Kind: KindTown, I: ti}
							push(dl)
						}
					}
				}
				continue
			}
			// Where the bot stands or a destination: walks to the gatekeepers in
			// reach, and from a destination to the spots.
			for gi := range m.Gates() {
				g := m.Gate(gi)
				if t.shunned.Held(gi, now) || horizontal2(l.Place.At, g.At()) > reach || !t.gateOpen(gi, now) {
					continue
				}
				at, seen := gks[gi]
				if !seen {
					at.p, at.ok = t.d.Walker.Locate(g.At())
					gks[gi] = at
				}
				if !at.ok {
					continue
				}
				if d, ok := t.d.Spots.NavDistance(l.Place, at.p); ok && (q.GateWalk == nil || q.GateWalk(l.Place, at.p)) {
					push(Label{Key: Key{Kind: KindGatekeeper, I: gi}, Place: at.p, Cost: l.Cost + walkCost(d), Price: l.Price, Hops: l.Hops, GK: l.GK, Dest: l.Dest})
				}
			}
			if l.Key.Kind == KindDestination && q.Towns == nil && q.Landing == nil {
				t.spotWalks(l, reach, walkCost, now, fits, push)
			}
		}
	}
	return Label{}, false
}

// spotWalks pushes the walks from destination l to the spots within reach
// (squared, straight line) of it that are not avoided, pass fits (PlanTrip's
// tier: the bot's level, a leader its bot members' band, with room for its
// weight under the cap first; StarterTrip's: a starter spot) and lie in its
// SCC. fits is the pack-fight model, so it is asked only of the spots within
// reach, after the cheap checks.
func (t *Trip) spotWalks(l Label, reach int64, walkCost func(float64) float64, now time.Time, fits func(int) bool, push func(Label)) {
	r := t.d.Cfg.Spots
	for i := range r.Len() {
		sp := &r.Spots()[i]
		if t.d.Spots.Avoided(i, now) || horizontal2(l.Place.At, Point{X: sp.Center.X, Y: sp.Center.Y}) > reach || !fits(i) {
			continue
		}
		at, ok := t.d.Spots.SpotPoint(i, l.Place)
		if !ok {
			continue
		}
		if d, ok := t.d.Spots.NavDistance(l.Place, at); ok {
			push(Label{Key: Key{Kind: KindSpot, I: i}, Place: at, Cost: l.Cost + walkCost(d), Price: l.Price, Hops: l.Hops, GK: l.GK, Dest: l.Dest})
		}
	}
}

// horizontal2 is the squared distance on the X/Y plane between a and b.
func horizontal2(a, b Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}
