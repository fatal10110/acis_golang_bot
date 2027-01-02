package supplytrip

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

func at(d time.Duration) time.Time { return t0.Add(d) }

// gateEnv is the gatekeeper tests' farmer: on the split navigation at gateFrom (the
// town nearest it across the wall) with adena, the gates of townGates and a spot
// registry (a spot at the origin and one by farTown) that fits its level 5.
func gateEnv(t *testing.T, adena int32) *env {
	t.Helper()
	e := newEnv(t, adena, gateFrom, townGates(), splitNav(t),
		spotAt("s", 0, 0, 3, 6, 9), spotAt("f", 16000, 8000, 3, 6, 9))
	return e
}

// planned is the destination's index of the gatekeeper trip planned, -1 for none.
func (e *env) planned() int {
	if !e.tr.Active() {
		return -1
	}
	return e.tr.Dest().Index()
}

// TestOnFoot holds the walk-or-gatekeeper choice: a town in walking reach is one within
// Spots.MaxTravel in straight line and, on the navigation, in the bot's SCC; farther it is
// never on foot, and within, off the navigation the walker decides (#1720).
func TestOnFoot(t *testing.T) {
	home := Point{X: 2000}
	tests := []struct {
		name      string
		from, to  Point
		maxTravel int32
		nav       bool
		want      bool
	}{
		{"in reach", Point{X: 4500}, home, 5000, true, true},
		{"at MaxTravel", Point{X: 4500}, home, 2500, true, true},
		{"past MaxTravel", Point{X: 4500}, home, 2499, true, false},
		{"across the wall", gateFrom, eastTown, 20000, true, false},
		{"no navigation, in reach", Point{X: 4500}, home, 5000, false, true},
		{"no navigation, past MaxTravel", Point{X: 4500}, home, 100, false, false},
		{"the bot off the navigation, in reach", offNav, home, 300000, true, true},
		{"the bot off the navigation, past MaxTravel", offNav, home, 20000, true, false},
		{"the town off the navigation, in reach", Point{X: 4500}, offNav, 300000, true, true},
		{"the town off the navigation, past MaxTravel", Point{X: 4500}, offNav, 20000, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var e *env
			if tc.nav {
				e = newEnv(t, 0, tc.from, townGates(), splitNav(t), spotAt("s", 0, 0, 3, 6, 9))
				if _, ok := e.wk.Locate(offNav); ok {
					t.Fatalf("%v is on the navigation", offNav)
				}
			} else {
				e = newEnv(t, 0, tc.from, townGates(), nil, spotAt("s", 0, 0, 3, 6, 9))
			}
			e.p.Spots.MaxTravel = tc.maxTravel
			if got := e.s.onFoot(tc.from, tc.to); got != tc.want {
				t.Errorf("onFoot = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestPlanTown holds the gatekeeper trip the supply trip plans when its town is out of
// walking reach: one to the trip's town first, else the cheapest to any town, within
// the persona's price, the adena carried and the travel gap; none ends the trip at
// once.
func TestPlanTown(t *testing.T) {
	tests := []struct {
		name  string
		adena int32
		setup func(e *env)
		// want is the planned destination's index, -1 for no trip.
		want int
	}{
		{"the town's destination", 5000, nil, 2},
		{"the trip's town before a cheaper other town", 5000, func(e *env) {
			e.cfg.Travel = mapOf(append([]gate{{npc: 30006, at: Point{X: 2000}, dests: []dest{
				{index: 0, at: Point{X: 15000, Y: 8000}, price: 500}, {index: 2, at: Point{X: travelDest}, price: 1000},
			}}}, townGates()[1:]...)...)
		}, 2},
		{"no way to the trip's town: another town", 5000, func(e *env) {
			e.cfg.Travel = mapOf(append([]gate{{npc: 30006, at: Point{X: 2000}, dests: []dest{{index: 0, at: Point{X: 15000, Y: 8000}, price: 1000}}}}, townGates()[1:]...)...)
		}, 0},
		{"no destination in a town", 5000, func(e *env) {
			// The other towns' gatekeepers lead nowhere a town is.
			nowhere := []dest{{index: 0, at: Point{X: 30000, Y: 30000}, price: 100}}
			e.cfg.Travel = mapOf(
				gate{npc: 30006, at: Point{X: 2000}, dests: []dest{{index: 0, at: Point{X: 13000, Y: 2000}, price: 1000}}},
				gate{npc: 30059, at: eastTown, dests: nowhere}, gate{npc: 30060, at: farTown, dests: nowhere})
		}, -1},
		{"not enough adena", 999, nil, -1},
		{"price above the persona's", 5000, func(e *env) { e.p.Travel.MaxPrice = 999 }, -1},
		{"within the travel gap", 5000, func(e *env) { e.tr.End(at(30*time.Second), 0) }, -1},
		{"gatekeeper shunned", 5000, func(e *env) { e.tr.Shun(0, at(time.Hour)) }, -1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := gateEnv(t, tc.adena)
			if tc.setup != nil {
				tc.setup(e)
			}
			e.s.town = eastTown
			got := e.s.planTown(at(time.Minute))
			if got != (tc.want >= 0) || e.planned() != tc.want || e.s.gate != got {
				t.Errorf("planTown = %v, planned destination %d, gate %v: want destination %d", got, e.planned(), e.s.gate, tc.want)
			}
		})
	}
}

// TestPlanTownFarms holds the any-town fallback that keeps the way to a spot of the bot's
// level (#915): with Wander shrunk to 5000 and no gatekeeper path to the trip's town
// (eastTown), the bot goes to farTown, by a spot of its level (1000 adena), before
// outTown, 7000 from any spot (500), and plans no trip when no town in reach farms, or
// none farms at all.
func TestPlanTownFarms(t *testing.T) {
	outTown := Point{X: 16000, Y: 1000}
	tests := []struct {
		name  string
		dests []dest
		level int32
		want  int
	}{
		{
			"a farther town that farms before a cheaper one",
			[]dest{{index: 0, at: Point{X: 15000, Y: 8000}, price: 1000}, {index: 1, at: Point{X: 15500, Y: 1000}, price: 500}},
			5, 0,
		},
		{"only a town that does not farm: no trip", []dest{{index: 1, at: Point{X: 15500, Y: 1000}, price: 500}}, 5, -1},
		{
			"no town farms: no trip",
			[]dest{{index: 0, at: Point{X: 15000, Y: 8000}, price: 1000}, {index: 1, at: Point{X: 15500, Y: 1000}, price: 500}},
			40, -1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := gateEnv(t, 5000)
			e.w.Self.Level = tc.level
			e.p.Spots.MaxTravel, e.p.Spots.Wander = 5000, 5000
			gs := townGates()
			gs[0].dests = tc.dests
			e.cfg.Travel = mapOf(append(gs, gate{npc: 30061, at: outTown})...)
			e.s.town = eastTown
			got := e.s.planTown(at(time.Minute))
			if got != (tc.want >= 0) || e.planned() != tc.want {
				t.Errorf("planTown = %v to destination %d, want destination %d", got, e.planned(), tc.want)
			}
		})
	}
}

// TestShunTown holds the shun of the gatekeepers within townArrive of the supply trip's
// town, which the walker answered unreachable: a gatekeeper trip planned from it would
// fail at its first leg.
func TestShunTown(t *testing.T) {
	e := newEnv(t, 5000, Point{X: 4500}, townGates(), nil)
	e.s.town = Point{X: 2000 + townArrive}
	e.s.shunTown(at(time.Minute))
	if !e.tr.Shunned(0, at(time.Minute)) || !e.tr.Shunned(0, at(time.Minute+trip.ShunFor-time.Second)) || e.tr.Shunned(0, at(time.Minute+trip.ShunFor)) {
		t.Error("the town's gatekeeper is not shunned for ShunFor")
	}
	if e.tr.Shunned(1, at(time.Minute)) || e.tr.Shunned(2, at(time.Minute)) {
		t.Error("a gatekeeper of another town is shunned")
	}
	e.s.town = Point{X: 2000 + townArrive + 1}
	e = newEnv(t, 5000, Point{X: 4500}, townGates(), nil)
	e.s.town = Point{X: 2000 + townArrive + 1}
	e.s.shunTown(at(time.Minute))
	if e.tr.Shunned(0, at(time.Minute)) {
		t.Error("a gatekeeper past townArrive is shunned")
	}
}

// TestWalkHomeUnreachable holds the walk home the walker answers unreachable (here: no
// navigation), with no gatekeeper trip to take: the town's gatekeeper is shunned, the
// trip ends with no arrival and the give-up is recorded.
func TestWalkHomeUnreachable(t *testing.T) {
	e := newEnv(t, 5000, Point{X: 4500}, townGates(), nil)
	arrivals := 0
	e.p.Supply.InTown = func(*botclient.World) { arrivals++ }
	e.started(CauseRunOut)
	now := at(time.Minute)
	if a, ok := e.s.Rule(now); ok || a.Kind() != 0 {
		t.Fatalf("Rule = %v %v, want the trip over", a.Kind(), ok)
	}
	if e.s.Active() || !e.s.endedAt.Equal(now) || arrivals != 0 {
		t.Errorf("active %v ended %v arrivals %d, want the trip ended at %v with no arrival", e.s.Active(), e.s.endedAt, arrivals, now)
	}
	if !e.tr.Shunned(0, now) {
		t.Error("the town's gatekeeper is not shunned")
	}
	if !e.gaveUp(errand.StepWalk, errand.ReasonUnreachable) {
		t.Errorf("no give-up at the walk, unreachable: %s", e.logs)
	}
}

// TestGatekeeperTripFromTheWalk holds the first leg of the gatekeeper trip of a farmer
// whose nearest town is across the wall (Rule: walkHome, planTown, gateHome), and the
// walk of one whose town is in reach.
func TestGatekeeperTripFromTheWalk(t *testing.T) {
	e := gateEnv(t, 5000)
	e.started(CauseRunOut)
	a, ok := e.s.Rule(at(time.Minute))
	if !ok || a.Kind() != botclient.ActMove || !e.s.gate || e.planned() != 2 || e.s.town != eastTown {
		t.Fatalf("Rule = %v %v, gate %v, destination %d, town %v: want a move on a gatekeeper trip to destination 2 to eastTown",
			a.Kind(), ok, e.s.gate, e.planned(), e.s.town)
	}

	e = gateEnv(t, 5000)
	e.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 4500}}, t0)
	e.started(CauseRunOut)
	a, ok = e.s.Rule(at(time.Minute))
	if !ok || a.Kind() != botclient.ActMove || e.s.gate || e.tr.Active() || e.s.town != (Point{X: 2000}) {
		t.Fatalf("Rule = %v %v, gate %v, town %v: want a walk to (2000, 0)", a.Kind(), ok, e.s.gate, e.s.town)
	}
}

// TestTowardGoal holds the gatekeeper trip planned from where the bot stands to the
// goal's town: its first teleport lands there; a failed plan gives back the onward
// count it took; none from the goal's own town or with no goal.
func TestTowardGoal(t *testing.T) {
	tests := []struct {
		name  string
		adena int32
		at    Point
		goal  Point
		want  bool
	}{
		{"a goal in another town", 5000, Point{X: 4500}, eastTown, true},
		{"no goal", 5000, Point{X: 4500}, Point{}, false},
		{"standing in the goal's town", 5000, Point{X: 4500}, Point{X: 4500 + botclient.StoreTownRadius}, false},
		{"no adena for the fare", 0, Point{X: 4500}, eastTown, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, tc.adena, tc.at, townGates(), splitNav(t), spotAt("s", 0, 0, 3, 6, 9))
			e.s.goal = tc.goal
			e.tr.SetOnward(2)
			got := e.s.towardGoal(at(time.Minute))
			if got != tc.want {
				t.Fatalf("towardGoal = %v, want %v", got, tc.want)
			}
			switch {
			case got && (!e.s.gate || e.s.town != tc.goal || e.planned() != 2):
				t.Errorf("gate %v town %v destination %d, want a gatekeeper trip to %v by destination 2", e.s.gate, e.s.town, e.planned(), tc.goal)
			case !got && (e.s.gate || e.tr.Active() || e.tr.Onward() != 2):
				t.Errorf("gate %v active %v onward %d after a failed plan, want none and the onward count of 2 back", e.s.gate, e.tr.Active(), e.tr.Onward())
			}
		})
	}
}

// TestGateHomeGivesUp holds the end of a gatekeeper trip that has none to run: no trip
// to plan is a give-up at the start, and a trip whose destination link went out and
// no teleport followed is one at the request, unanswered; the supply trip ends at once
// both times.
func TestGateHomeGivesUp(t *testing.T) {
	e := gateEnv(t, 0)
	e.started(CauseRunOut)
	e.s.gate, e.s.town = true, eastTown
	now := at(time.Minute)
	if a, ok := e.s.Rule(now); ok || a.Kind() != 0 || e.s.Active() || !e.s.endedAt.Equal(now) {
		t.Fatalf("Rule = %v %v, active %v: want the trip ended at %v", a.Kind(), ok, e.s.Active(), now)
	}
	if !e.gaveUp(errand.StepStart, errand.ReasonNoPath) {
		t.Errorf("no give-up at the start, no path: %s", e.logs)
	}

	e = gateEnv(t, 5000)
	e.started(CauseRunOut)
	e.s.town = eastTown
	if !e.s.planTown(at(time.Second)) {
		t.Fatal("no gatekeeper trip planned")
	}
	// The bot stands by the gatekeeper, which is in sight: the select click, the
	// talk, the list link and the destination's link, as the kernel's send and sent
	// hooks give them.
	const keeper = int32(0x20000020)
	e.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 2100}}, t0)
	e.w.Apply(botclient.NPCInfo{ObjectID: keeper, NPCID: 30006, Pos: Point{X: 2000}}, t0)
	page := func(now time.Time, cmd string) {
		ev := botclient.NpcHtmlMessage{ObjectID: keeper, HTML: `<html><body><a action="bypass -h npc_` + strconv.Itoa(int(keeper)) + `_` + cmd + `">x</a></body></html>`}
		e.w.Apply(ev, now)
		e.tr.Page(ev, now)
	}
	step := func(now time.Time, want botclient.ActionKind) {
		t.Helper()
		a, ok := e.s.Rule(now)
		if !ok || a.Kind() != want {
			t.Fatalf("at %v: Rule = %v %v, want kind %v", now.Sub(t0), a.Kind(), ok, want)
		}
		e.tr.Sent(a, now)
	}
	step(at(2*time.Second), botclient.ActSelect)
	e.w.Apply(botclient.MyTargetSelected{ObjectID: keeper}, at(3*time.Second))
	step(at(3*time.Second), botclient.ActTalk)
	page(at(4*time.Second), "teleport_request")
	step(at(5*time.Second), botclient.ActBypass)
	page(at(6*time.Second), "teleport 2")
	link := at(7 * time.Second)
	step(link, botclient.ActBypass)
	if !e.tr.Gone() {
		t.Fatal("the destination's link did not start the wait for the teleport")
	}
	if _, ok := e.s.Rule(link.Add(time.Second)); !ok || !e.s.Active() {
		t.Fatal("the trip ended while the teleport is awaited")
	}
	out := link.Add(trip.DepartTimeout)
	if a, ok := e.s.Rule(out); ok || a.Kind() != 0 || e.s.Active() || !e.s.endedAt.Equal(out) || e.tr.Active() {
		t.Fatalf("at the timeout: Rule = %v %v, active %v, travel trip %v: want both over at %v", a.Kind(), ok, e.s.Active(), e.tr.Active(), out)
	}
	if !e.gaveUp(errand.StepRequest, errand.ReasonUnanswered) {
		t.Errorf("no give-up at the request, unanswered: %s", e.logs)
	}
}
