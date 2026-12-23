package trip

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// planSpots are the spots of the plan tests: "low" in walking reach that does
// not fit the level 20 bot, and "far" across the wall that does, by the second
// destination of the first gatekeeper.
func planSpots() []datapack.Spot {
	return []datapack.Spot{farmSpotAt("low", 1000, 0, 1, 5, 9), farmSpotAt("far", travelFar, 0, 18, 21, 9)}
}

// twoHops leaves the first gatekeeper its first destination and adds a second
// gatekeeper in walking reach of that destination (at most 5000 for a walk, so
// out of the bot's reach), whose destination is across the wall.
func twoHops(gs []gate) []gate {
	gs[0].dests = gs[0].dests[:1]
	return append(gs, gate{npc: 30059, at: Point{X: 6500, Y: 7000}, dests: []dest{{index: 5, at: Point{X: travelDest}, price: 1000}}})
}

// TestTripPlan ports the present brain's TestTravelPlan: when the spot rule's
// failed pick plans a trip, and which. Each row that plans nothing differs
// from the row that plans (the first, or the one its comment names) by that one
// condition.
func TestTripPlan(t *testing.T) {
	tests := []struct {
		name  string
		adena int32
		gates func(gs []gate) []gate
		setup func(r *rig)
		// wantGK is the planned gatekeeper's NPC id and wantIndex its
		// destination, 0 and -1 for no trip.
		wantGK    int32
		wantIndex int
	}{
		{name: "plans the affordable destination near a fitting spot", adena: 5000, wantGK: 30006, wantIndex: 2},
		{name: "not enough adena", adena: 999, wantIndex: -1},
		{name: "no adena", adena: 0, wantIndex: -1},
		{name: "price above the persona's", adena: 5000, setup: func(r *rig) { r.p.Travel.MaxPrice = 999 }, wantIndex: -1},
		{name: "travel off", adena: 5000, setup: func(r *rig) { r.p.Travel.MaxPrice = 0 }, wantIndex: -1},
		{name: "no travel map", adena: 5000, setup: func(r *rig) { r.cfg.Travel = nil }, wantIndex: -1},
		{name: "a karma bot takes no gatekeeper", adena: 5000, setup: func(r *rig) { r.w.Self.Karma = 5 }, wantIndex: -1},
		{
			name: "gatekeeper out of walking reach", adena: 5000, wantIndex: -1,
			gates: func(gs []gate) []gate { gs[0].at = Point{X: 30000}; return gs },
		},
		{
			name: "gatekeeper across the wall", adena: 5000, wantIndex: -1,
			gates: func(gs []gate) []gate { gs[0].at = Point{X: travelDest + 500}; return gs },
		},
		{
			name: "destination off the navigation", adena: 5000, wantIndex: -1,
			gates: func(gs []gate) []gate { gs[0].dests[1].at = Point{X: 95000}; return gs },
		},
		{name: "gatekeeper shunned", adena: 5000, setup: func(r *rig) { r.take().Shun(0, at(time.Hour)) }, wantIndex: -1},
		{name: "within the gap after the last trip", adena: 5000, setup: func(r *rig) { r.take().End(at(-time.Minute), 0) }, wantIndex: -1},
		{name: "after the gap", adena: 5000, setup: func(r *rig) { r.take().End(at(-5*time.Minute), 0) }, wantGK: 30006, wantIndex: 2},
		{
			name: "fitting spot full", adena: 5000, wantIndex: -1,
			setup: func(r *rig) {
				for r.cfg.Spots.HasRoomFor(1, 1) {
					r.cfg.Spots.Claim([]int{1})
				}
			},
		},
		{name: "no fitting spot near any destination", adena: 5000, setup: func(r *rig) { r.w.Self.Level = 40 }, wantIndex: -1},
		{
			// A second gatekeeper nearer the bot, its destination right at the
			// spot: walks of 500 and 0 at 10 adena for 100 units (SecondPrice
			// 10, run speed 100) and 1100 adena, 1150, beat walks of 2000 and
			// 500 and 1000 adena, 1250.
			name: "cheapest path first", adena: 5000, wantGK: 30059, wantIndex: 5,
			gates: func(gs []gate) []gate {
				return append(gs, gate{npc: 30059, at: Point{X: 500}, dests: []dest{{index: 5, at: Point{X: travelFar}, price: 1100}}})
			},
		},
		{
			name: "a dear teleport loses to a longer walk", adena: 50000, wantGK: 30006, wantIndex: 2,
			gates: func(gs []gate) []gate {
				return append(gs, gate{npc: 30059, at: Point{X: 500}, dests: []dest{{index: 5, at: Point{X: travelFar}, price: 20000}}})
			},
		},
		{
			// Two teleports: the first destination has a gatekeeper in walking
			// reach whose destination is the spot's; the trip is the first
			// teleport.
			name: "two teleports: the first", adena: 50000, wantGK: 30006, wantIndex: 0,
			gates: twoHops, setup: func(r *rig) { r.p.Spots.MaxTravel = 5000 },
		},
		{
			// A nearer gatekeeper reaches the first destination cheaper in cost
			// (walk 0, 18050 adena) but dearer in adena: the only path within
			// 19000 adena is the costlier one by 30006.
			name: "two teleports: the path within the budget", adena: 19000, wantGK: 30006, wantIndex: 0,
			gates: func(gs []gate) []gate {
				return append(twoHops(gs), gate{npc: 30060, dests: []dest{{index: 1, at: Point{X: 6000, Y: 7000}, price: 18050}}})
			},
			setup: func(r *rig) { r.p.Spots.MaxTravel = 5000 },
		},
		{
			// Landing with one teleport onward: the plan is due within the gap,
			// but a path of two is not taken (the row "two teleports: the first"
			// without the onward count plans it).
			name: "onward: no more teleports than the rest", adena: 50000, wantIndex: -1,
			gates: twoHops,
			setup: func(r *rig) {
				r.p.Spots.MaxTravel = 5000
				tr := r.take()
				tr.End(at(-time.Minute), 0)
				tr.SetOnward(1)
			},
		},
		{
			name: "onward: due within the gap", adena: 5000, wantGK: 30006, wantIndex: 2,
			setup: func(r *rig) {
				tr := r.take()
				tr.End(at(-time.Minute), 0)
				tr.SetOnward(1)
			},
		},
		{
			name: "two teleports past the budget", adena: 18500, wantIndex: -1,
			gates: twoHops, setup: func(r *rig) { r.p.Spots.MaxTravel = 5000 },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gs := []gate{roxxy()}
			if tt.gates != nil {
				gs = tt.gates(gs)
			}
			r := newPlanRig(t, tt.adena, gs, planSpots()...)
			if tt.setup != nil {
				tt.setup(r)
			}
			r.take().PlanTrip(r.here(), at(time.Second), false)
			npc, index := r.planned()
			if index != tt.wantIndex || npc != tt.wantGK {
				t.Fatalf("trip to gatekeeper %d destination %d, want %d and %d", npc, index, tt.wantGK, tt.wantIndex)
			}
			if tt.wantIndex >= 0 && (r.tr.Price() <= 0 || r.tr.Goal() == (Point{})) {
				t.Errorf("planned trip has price %d and goal %v, want the path's fares and its end", r.tr.Price(), r.tr.Goal())
			}
		})
	}
}

// TestTripPlanOnwardCount holds the count of teleports left on the planned
// path: PlanTrip takes the first teleport and leaves the rest as onward, which
// the landing's plan may not exceed; a plan that finds nothing leaves none.
func TestTripPlanOnwardCount(t *testing.T) {
	r := newPlanRig(t, 50000, twoHops([]gate{roxxy()}), planSpots()...)
	r.p.Spots.MaxTravel = 5000
	tr := r.take()
	tr.PlanTrip(r.here(), at(time.Second), false)
	if tr.Dest().Index() != 0 || tr.Onward() != 1 {
		t.Fatalf("trip to destination %d with %d onward, want the first of two teleports", tr.Dest().Index(), tr.Onward())
	}
	if tr.Price() != 18000+1000 {
		t.Errorf("price = %d, want both teleports' fares", tr.Price())
	}
}

// TestTripPlanTiers holds the fallbacks of a leader of bot members with no
// spot of its band in reach (#860): the spot with room under the cap first,
// however dearer its path, else one its party fits within the limit
// (Overflow), else any, farmed beside (Beside).
func TestTripPlanTiers(t *testing.T) {
	fill := func(r *rig, spot int, limit bool) {
		for r.cfg.Spots.HasRoomFor(spot, 1) {
			r.cfg.Spots.Claim([]int{spot})
		}
		for limit && r.cfg.Spots.WithinLimit(spot, 1) {
			r.cfg.Spots.ClaimOverN([]int{spot}, 1)
		}
	}
	tests := []struct {
		name      string
		overflow  bool
		beside    bool
		full      bool
		limit     bool
		wantIndex int
	}{
		{name: "room under the cap", full: true, wantIndex: 2},
		{name: "full: no fallback asked", overflow: true, beside: true, limit: false, wantIndex: -1},
		{name: "full past the cap: the persona's fallbacks off", full: true, wantIndex: -1},
		{name: "full past the cap: within the limit", full: true, overflow: true, wantIndex: 2},
		{name: "full past the limit: no overflow", full: true, overflow: true, limit: true, wantIndex: -1},
		{name: "full past the limit: farmed beside", full: true, overflow: true, beside: true, limit: true, wantIndex: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newPlanRig(t, 5000, []gate{roxxy()}, planSpots()...)
			r.p.Spots.Overflow, r.p.Spots.Beside = tt.overflow, tt.beside
			if tt.name != "room under the cap" {
				fill(r, 1, tt.limit)
			}
			r.take().PlanTrip(r.here(), at(time.Second), tt.full)
			if _, index := r.planned(); index != tt.wantIndex {
				t.Errorf("trip to destination %d, want %d", index, tt.wantIndex)
			}
		})
	}
	// A spot with room under the cap comes first, however dearer its path: the
	// spot by the dear destination wins over the full one by the cheap.
	t.Run("room first however dear", func(t *testing.T) {
		west := farmSpotAt("west", 6000, 7000, 18, 21, 9)
		r := newPlanRig(t, 50000, []gate{roxxy()}, planSpots()[0], planSpots()[1], west)
		r.p.Spots.Overflow, r.p.Spots.Beside = true, true
		fill(r, 1, false)
		r.take().PlanTrip(r.here(), at(time.Second), true)
		if _, index := r.planned(); index != 0 {
			t.Errorf("trip to destination %d, want 0 (the dear one, by the spot with room)", index)
		}
	})
}

// TestTripSearchQuery holds the goals and bounds of a Query that the trainer's
// hop and the arena set: a landing the search asks of each destination, the
// walk to a gatekeeper it asks of its caller, the hops and the gap.
func TestTripSearchQuery(t *testing.T) {
	accept := func(x int32) func(Label) bool { return func(l Label) bool { return l.Key.At.X == x } }
	tests := []struct {
		name    string
		gates   func([]gate) []gate
		q       Query
		wantHop int
		wantOK  bool
	}{
		{name: "a landing the search finds", q: Query{Landing: accept(travelDest)}, wantHop: 1, wantOK: true},
		{name: "a landing the caller never accepts", q: Query{Landing: func(Label) bool { return false }}},
		{name: "the cheaper landing first", q: Query{Landing: func(Label) bool { return true }}, wantHop: 1, wantOK: true},
		{name: "a landing two teleports away", gates: twoHops, q: Query{Landing: accept(travelDest)}, wantHop: 2, wantOK: true},
		{name: "too far for the hops", gates: twoHops, q: Query{Landing: accept(travelDest), MaxHops: 1}},
		{name: "within the hops", gates: twoHops, q: Query{Landing: accept(travelDest), MaxHops: 2}, wantHop: 2, wantOK: true},
		{name: "no walk to a gatekeeper the caller refuses", q: Query{Landing: accept(travelDest), GateWalk: func(_, _ walk.NavPoint) bool { return false }}},
		{name: "a walk the caller allows", q: Query{Landing: accept(travelDest), GateWalk: func(_, _ walk.NavPoint) bool { return true }}, wantHop: 1, wantOK: true},
		{name: "a town the destination lies within", q: Query{Towns: []Point{{X: travelDest + 100}}, Within: 500}, wantHop: 1, wantOK: true},
		{name: "a town too far", q: Query{Towns: []Point{{X: 50000}}, Within: 500}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gs := []gate{roxxy()}
			if tt.gates != nil {
				gs = tt.gates(gs)
			}
			r := newPlanRig(t, 50000, gs, planSpots()...)
			r.p.Spots.MaxTravel = 5000
			tr := r.take()
			tt.q.Budget = 50000
			l, ok := tr.SearchPath(r.here(), at(time.Second), tt.q)
			if ok != tt.wantOK || l.Hops != tt.wantHop {
				t.Fatalf("SearchPath = %d hops %v, want %d hops %v", l.Hops, ok, tt.wantHop, tt.wantOK)
			}
			if tr.Active() {
				t.Error("a search planned a trip")
			}
		})
	}
	t.Run("the walk to the first gatekeeper is asked from here", func(t *testing.T) {
		r := newPlanRig(t, 50000, []gate{roxxy()}, planSpots()...)
		tr := r.take()
		here := r.here()
		var from []walk.NavPoint
		q := Query{Landing: accept(travelDest), Budget: 50000, GateWalk: func(f, _ walk.NavPoint) bool { from = append(from, f); return true }}
		if _, ok := tr.SearchPath(here, at(time.Second), q); !ok || len(from) == 0 || from[0].At != here.At {
			t.Errorf("GateWalk asked from %v (found %v), want the bot's place %v first", from, ok, here.At)
		}
	})
}

// TestTripPlanQuery holds PlanQuery's own gates and what it takes of the path
// it found: the gap NoGap lifts, a Landing's trip, the path's end.
func TestTripPlanQuery(t *testing.T) {
	landing := Query{Landing: func(l Label) bool { return l.Key.At.X == travelDest }}
	t.Run("within the gap", func(t *testing.T) {
		r := newPlanRig(t, 5000, []gate{roxxy()}, planSpots()...)
		tr := r.take()
		tr.End(at(time.Second), 0)
		if tr.PlanQuery(r.here(), at(time.Minute), landing) || tr.Active() {
			t.Fatal("planned within the gap")
		}
		q := landing
		q.NoGap = true
		if !tr.PlanQuery(r.here(), at(time.Minute), q) || tr.Dest().Index() != 2 || tr.Goal().X != travelDest {
			t.Errorf("NoGap: active %v destination %d goal %v, want the trip to destination 2", tr.Active(), tr.Dest().Index(), tr.Goal())
		}
	})
	t.Run("a trip under way plans none", func(t *testing.T) {
		r := newPlanRig(t, 5000, []gate{roxxy()}, planSpots()...)
		tr := r.take()
		tr.Begin(0, tr.d.Cfg.Travel.Gate(0).Dests()[0])
		if tr.PlanQuery(r.here(), at(time.Hour), landing) || tr.Dest().Index() != 0 {
			t.Errorf("a second trip was planned over the first: destination %d", tr.Dest().Index())
		}
	})
	t.Run("a path of two teleports leaves one onward", func(t *testing.T) {
		r := newPlanRig(t, 50000, twoHops([]gate{roxxy()}), planSpots()...)
		r.p.Spots.MaxTravel = 5000
		tr := r.take()
		if !tr.PlanQuery(r.here(), at(time.Hour), landing) || tr.Onward() != 1 {
			t.Errorf("onward = %d, want 1", tr.Onward())
		}
	})
	t.Run("the onward count bounds the hops", func(t *testing.T) {
		r := newPlanRig(t, 50000, twoHops([]gate{roxxy()}), planSpots()...)
		r.p.Spots.MaxTravel = 5000
		tr := r.take()
		tr.SetOnward(1)
		if tr.PlanQuery(r.here(), at(time.Second), landing) {
			t.Error("a path of two teleports planned with one onward")
		}
		if tr.Onward() != 0 {
			t.Errorf("onward = %d after a plan that found nothing, want it taken", tr.Onward())
		}
	})
}

// starterRig is a level 1 orc mystic (pre-nuke) at the origin who holds no spot,
// the server's word that it has no death penalty known, with a starter spot at
// spotX that a trip across the destination at x 7000 reaches.
func starterRig(t *testing.T, adena int32, spotX int32) *rig {
	t.Helper()
	gs := []gate{{npc: 30006, at: Point{X: 500}, dests: []dest{{index: 0, at: Point{X: 7000}, price: 100}}}}
	r := newPlanRig(t, adena, gs, farmSpotAt("wolves", spotX, 0, 1, 3, 9))
	r.w.Self.ClassID, r.w.Self.Level = 49, 1
	r.p.Role = botclient.RoleDamage
	r.p.Spots.MaxTravel, r.p.Spots.Wander, r.p.Spots.FarWalk = 2000, 3000, 0
	r.w.Apply(botclient.EtcStatusUpdate{}, t0)
	return r
}

// TestTripStarterTrip ports the present brain's TestStarterTrip (#915): a level
// 1 orc mystic that fits no spot by its melee, its starter spot past Wander,
// takes the gatekeeper toward it when its adena pays the fee.
func TestTripStarterTrip(t *testing.T) {
	tests := []struct {
		name  string
		spotX int32
		adena int32
		setup func(r *rig)
		trip  bool
	}{
		{name: "fee paid", spotX: 7500, adena: 1000, trip: true},
		{name: "fee short", spotX: 7500, adena: 50},
		{name: "not a pre-nuke mystic", spotX: 7500, adena: 1000, setup: func(r *rig) { r.w.Self.ClassID = 0 }},
		{name: "a death penalty: no starter mode", spotX: 7500, adena: 1000, setup: func(r *rig) { r.w.Self.DeathPenalty = 3 }},
		{name: "no starter spot of its level", spotX: 7500, adena: 1000, setup: func(r *rig) {
			r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{farmSpotAt("high", 7500, 0, 20, 22, 9)}, 1)
		}},
		{
			name: "the spot full, no overflow", spotX: 7500, adena: 1000,
			setup: func(r *rig) {
				r.p.Spots.Overflow = false
				for r.cfg.Spots.HasRoomFor(0, 1) {
					r.cfg.Spots.Claim([]int{0})
				}
			},
		},
		{
			name: "the spot full, within its limit with overflow", spotX: 7500, adena: 1000, trip: true,
			setup: func(r *rig) {
				r.p.Spots.Overflow = true
				for r.cfg.Spots.HasRoomFor(0, 1) {
					r.cfg.Spots.Claim([]int{0})
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := starterRig(t, tt.adena, tt.spotX)
			if tt.setup != nil {
				tt.setup(r)
			}
			tr := r.take()
			got := tr.StarterTrip(r.here(), at(time.Second), 0)
			if got != tt.trip || tr.Active() != tt.trip || tt.trip && tr.Dest().At().X != 7000 {
				t.Fatalf("StarterTrip = %v, active %v to %v, want %v to X 7000", got, tr.Active(), tr.Dest().At(), tt.trip)
			}
		})
	}
	t.Run("the onward count is the trip's, kept", func(t *testing.T) {
		r := starterRig(t, 1000, 7500)
		tr := r.take()
		tr.End(at(-time.Second), 0)
		if !tr.StarterTrip(r.here(), at(time.Second), 1) {
			t.Error("a landing with a teleport onward waited out the gap")
		}
	})
}

// TestTripSearchNeedsItsParts holds the answers of a trip with no spots, no
// walker or no map: no trip, no label.
func TestTripSearchNeedsItsParts(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	if _, ok := tr.SearchPath(walk.NavPoint{}, t0, Query{Budget: 5000}); ok {
		t.Error("a search with no spots found a path")
	}
	if tr.PlanTrip(walk.NavPoint{}, t0, true); tr.Active() {
		t.Error("a trip with no spots planned one")
	}
	if tr.StarterTrip(walk.NavPoint{}, t0, 0) {
		t.Error("a starter trip with no spots planned one")
	}
}

// lowerRig is a level 40 bot at the origin carrying adena, holding no spot,
// with spots past the wall under its level window, by the destination at x
// 9000: "nearer" 7 levels under it, "best" 15 and "deep" 30 (#1425).
func lowerRig(t *testing.T, adena int32) *rig {
	t.Helper()
	r := newPlanRig(t, adena, []gate{roxxy()},
		farmSpotAt("nearer", 8800, 0, 30, 33, 9), farmSpotAt("best", 8600, 0, 22, 25, 9), farmSpotAt("deep", 9200, 0, 8, 10, 9))
	r.w.Self.Level = 40
	return r
}

// TestTripLowerTrip ports the present brain's TestLowerTrip (#1425): a bot with
// no spot of its level takes the gatekeeper to a spot under its level window,
// the spots 11 to 20 levels under it first, then those further under, then the
// nearer ones, each with room under its cap before one at its limit, within
// the fare and the gap.
func TestTripLowerTrip(t *testing.T) {
	fill := func(r *rig, name string) {
		for i := range r.cfg.Spots.Spots() {
			if r.cfg.Spots.Spots()[i].Maker == name {
				for r.cfg.Spots.HasRoomFor(i, 1) {
					r.cfg.Spots.Claim([]int{i})
				}
			}
		}
	}
	tests := []struct {
		name  string
		adena int32
		setup func(r *rig)
		// goal is the X of the spot the trip goes to, 0 for no trip.
		goal int32
	}{
		{name: "the best tier first", adena: 5000, goal: 8600},
		{name: "the best tier full: the deeper ones", adena: 5000, goal: 9200, setup: func(r *rig) { fill(r, "best") }},
		{name: "the best tiers full: the nearer", adena: 5000, goal: 8800, setup: func(r *rig) { fill(r, "best"); fill(r, "deep") }},
		{name: "every one full, within its limit with overflow", adena: 5000, goal: 8600, setup: func(r *rig) {
			r.p.Spots.Overflow = true
			fill(r, "best")
			fill(r, "deep")
			fill(r, "nearer")
		}},
		{name: "every one full, no overflow", adena: 5000, setup: func(r *rig) {
			r.p.Spots.Overflow = false
			fill(r, "best")
			fill(r, "deep")
			fill(r, "nearer")
		}},
		{name: "the fare short", adena: 999},
		{name: "the fare over the persona's cap", adena: 5000, setup: func(r *rig) { r.p.Travel.MaxPrice = 999 }},
		{name: "within the gap of the last trip", adena: 5000, setup: func(r *rig) { r.take().End(at(time.Second-time.Minute), 0) }},
		{name: "a spot of its level that fits is no lower one", adena: 5000, setup: func(r *rig) {
			r.cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{farmSpotAt("own", 8600, 0, 38, 42, 9)}, 1)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := lowerRig(t, tt.adena)
			if tt.setup != nil {
				tt.setup(r)
			}
			tr := r.take()
			got := tr.LowerTrip(r.here(), at(time.Second), 0)
			if got != (tt.goal != 0) || tr.Active() != got || got && (tr.Goal().X < tt.goal-100 || tr.Goal().X > tt.goal+100) {
				t.Fatalf("LowerTrip = %v, active %v to %v, want a trip to X %d (0: none)", got, tr.Active(), tr.Goal(), tt.goal)
			}
		})
	}
	t.Run("the onward count is the trip's, kept", func(t *testing.T) {
		r := lowerRig(t, 5000)
		tr := r.take()
		tr.End(at(-time.Second), 0)
		if !tr.LowerTrip(r.here(), at(time.Second), 1) {
			t.Error("a landing with a teleport onward waited out the gap")
		}
	})
}
