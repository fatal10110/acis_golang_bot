package party

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// A closed loop for rule "follow": a scripted leader, the walker over real
// navigation and a server that answers each move after simLag and reports the
// leader's position every 12 s while it is out of sight. It counts the route
// plans by what made the walker plan and how far the member stays behind.

const (
	simStep   = 100 * time.Millisecond
	simLag    = 100 * time.Millisecond
	simReport = 12 * time.Second
	// simSight is how far the leader is in the member's sight.
	simSight = 2500
	simSpeed = 170
)

// simWalls is the ground of the loop: walls across the way east, each open at
// one end, so a far route winds and no straight segment reaches it.
func simWalls() *geotest.Terrain {
	return (&geotest.Terrain{}).
		Raise(192, 0, 193, 400, geotest.Wall).
		Raise(320, 90, 321, 2047, geotest.Wall).
		Raise(448, 0, 449, 380, geotest.Wall)
}

// simHills is sloped ground of one layer: ridges along x, 1024 units apart and
// 512 high, so a leader changes height by up to 250 within 250 units.
func simHills() *geotest.Terrain {
	t := &geotest.Terrain{}
	for x := range 192 {
		t.Raise(x, 0, x, 319, int16(16*min(x%64, 64-x%64)))
	}
	return t
}

// simScript is one leader: it wanders between points within radius of centre,
// standing for rest (plus up to rest again) at each.
type simScript struct {
	name   string
	walls  bool
	hills  bool
	start  Point // where the member starts
	centre Point
	radius int32
	rest   time.Duration
	run    time.Duration
}

var simScripts = []simScript{
	// A hunter and its member side by side.
	{name: "near", start: Point{X: 1000, Y: 2000}, centre: Point{X: 1500, Y: 3000}, radius: 800, rest: 4 * time.Second, run: 5 * time.Minute},
	// A member catching up over open ground with a leader that hunts, mostly standing.
	{name: "catchUp", start: Point{X: 1000, Y: 2000}, centre: Point{X: 7000, Y: 2000}, radius: 500, rest: 6 * time.Second, run: time.Minute},
	// A member walking across the map to a leader that hunts far away.
	{name: "far", walls: true, start: Point{X: 1000, Y: 2000}, centre: Point{X: 9500, Y: 2500}, radius: 600, rest: 2 * time.Second, run: 3 * time.Minute},
	// A leader that walks on and on over a wide ground far away.
	{name: "farRoaming", walls: true, start: Point{X: 1000, Y: 2000}, centre: Point{X: 10500, Y: 3000}, radius: 2000, rest: 0, run: 3 * time.Minute},
	// The hunter and its member of "near" over sloped ground.
	{name: "hills", hills: true, start: Point{X: 1000, Y: 2000}, centre: Point{X: 1500, Y: 3000}, radius: 800, rest: 4 * time.Second, run: 5 * time.Minute},
}

// simResult is what one run of a script came to.
type simResult struct {
	// plans are the route plans by cause: a new slot, the same slot with the
	// walk's purpose changed, or the same walk again (its route dropped).
	slot, purpose, again int
	// meanGap and maxGap are the member's distance to the leader over the run;
	// lastGap is it at the end.
	meanGap, maxGap, lastGap float64
	// near is when the member first came within MaxDist plus Repath of the
	// leader, zero for never.
	near     time.Duration
	searches int
	moves    int
}

func (r simResult) plans() int { return r.slot + r.purpose + r.again }

// leaderSim is the leader's true motion.
type leaderSim struct {
	from, to Point
	start    time.Time
	end      time.Time
	leave    time.Time // when it walks on
}

func (l *leaderSim) at(now time.Time) Point {
	if !now.Before(l.end) {
		return l.to
	}
	f := float64(now.Sub(l.start)) / float64(l.end.Sub(l.start))
	return Point{X: l.from.X + int32(f*float64(l.to.X-l.from.X)), Y: l.from.Y + int32(f*float64(l.to.Y-l.from.Y))}
}

// runSim plays sc over n for its time.
func runSim(t testing.TB, n *botclient.Nav, sc simScript) simResult {
	t.Helper()
	f := newFrig(t, frigOpts{nav: true})
	f.useNav(n)
	f.w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "Bot", RunSpeed: simSpeed, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20}, t0)
	// On sloped ground the script's places are put on it.
	floor := func(p Point) Point {
		if sc.hills {
			p.Z = int32(n.Engine.Height(int(p.X), int(p.Y), int(p.Z)))
		}
		return p
	}
	sc.start, sc.centre = floor(sc.start), floor(sc.centre)
	f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: sc.start, Fast: true}, t0)
	r := rand.New(rand.NewPCG(1, 2))
	point := func() Point {
		a, d := r.Float64()*2*math.Pi, math.Sqrt(r.Float64())*float64(sc.radius)
		return floor(Point{X: sc.centre.X + int32(d*math.Cos(a)), Y: sc.centre.Y + int32(d*math.Sin(a))})
	}
	l := &leaderSim{from: sc.centre, to: sc.centre, start: t0, end: t0, leave: t0}
	char := func(p Point) botclient.CharInfo {
		return botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: p, Running: true, RunSpeed: simSpeed, WalkSpeed: 50}
	}
	report := func(p Point, now time.Time) {
		f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: p}}}, now)
	}
	f.join(sc.centre)
	seen := dist(sc.start, sc.centre) <= simSight
	if !seen {
		f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0)
	}
	report(sc.centre, t0)
	var (
		res      simResult
		answer   *botclient.MoveToLocation
		answerAt time.Time
		lastDest Point
		lastFor  = f.wk.Purpose()
		reported = t0
		steps    int
		pol      = f.cfg.Persona.Follow
	)
	planned := func(now time.Time) (n uint64) {
		for _, v := range f.reg.Collect(now).NavPlans {
			n += v
		}
		return n
	}
	var before uint64
	for now := t0; now.Sub(t0) < sc.run; now = now.Add(simStep) {
		if answer != nil && !now.Before(answerAt) {
			f.wk.Observe(*answer, now)
			f.w.Apply(*answer, now)
			answer = nil
		}
		if !now.Before(l.leave) {
			from, to := l.to, point()
			d := time.Duration(dist(from, to) / simSpeed * float64(time.Second))
			rest := sc.rest
			if rest > 0 {
				rest += time.Duration(r.Int64N(int64(rest)))
			}
			*l = leaderSim{from: from, to: to, start: now, end: now.Add(d), leave: now.Add(d + rest)}
			if seen {
				f.w.Apply(botclient.MoveToLocation{ObjectID: leaderID, Origin: from, Dest: to}, now)
			}
		}
		me, at := f.w.Self.Position(now), floor(l.at(now))
		switch in := dist(me, at) <= simSight; {
		case in && !seen:
			f.w.Apply(char(at), now)
			if now.Before(l.end) {
				f.w.Apply(botclient.MoveToLocation{ObjectID: leaderID, Origin: at, Dest: l.to}, now)
			}
		case !in && seen:
			f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, now)
		}
		seen = dist(me, at) <= simSight
		if now.Sub(reported) >= simReport {
			report(at, now)
			reported = now
		}
		gap := dist(me, at)
		res.meanGap += gap
		res.maxGap = max(res.maxGap, gap)
		res.lastGap = gap
		steps++
		if res.near == 0 && gap <= float64(pol.MaxDist+pol.Repath) {
			res.near = now.Sub(t0)
		}

		f.p.FollowSpend(now)
		f.wk.SpendWake(now)
		a, _ := f.p.Follow(now)
		if total := planned(now); total > before {
			switch dest := f.wk.Dest(); {
			case dest != lastDest:
				res.slot += int(total - before)
			case f.wk.Purpose() != lastFor:
				res.purpose += int(total - before)
			default:
				res.again += int(total - before)
			}
			before, lastDest, lastFor = total, f.wk.Dest(), f.wk.Purpose()
		}
		if to, ok := moveTo(t, a); ok {
			f.wk.Sent(a, now)
			res.moves++
			to.Z += 23
			answer, answerAt = &botclient.MoveToLocation{ObjectID: selfID, Origin: f.w.Self.Position(now.Add(simLag)), Dest: to}, now.Add(simLag)
		}
	}
	res.meanGap /= float64(steps)
	res.searches = f.wk.Searches()
	return res
}

// simNav is the navigation sc walks on.
func simNav(tb testing.TB, sc simScript) *botclient.Nav {
	tb.Helper()
	if !sc.walls && !sc.hills {
		return openNav(tb)
	}
	terrain := simWalls()
	if sc.hills {
		terrain = simHills()
	}
	n, err := buildTestNav(terrain, navWindow(0, 0, 3, 1))
	if err != nil {
		tb.Fatal(err)
	}
	return n
}

// BenchmarkFollow plays each script once an iteration: ns/op is the whole loop,
// and the metrics are the plans a bot-minute and how far the member stayed
// behind.
func BenchmarkFollow(b *testing.B) {
	for _, sc := range simScripts {
		b.Run(sc.name, func(b *testing.B) {
			n := simNav(b, sc)
			var res simResult
			for b.Loop() {
				res = runSim(b, n, sc)
			}
			per := float64(time.Minute) / float64(sc.run)
			b.ReportMetric(float64(res.plans())*per, "plans/min")
			b.ReportMetric(float64(res.slot)*per, "slot/min")
			b.ReportMetric(float64(res.purpose)*per, "purpose/min")
			b.ReportMetric(float64(res.again)*per, "again/min")
			b.ReportMetric(res.meanGap, "meanGap")
			b.ReportMetric(res.maxGap, "maxGap")
			b.ReportMetric(res.lastGap, "lastGap")
			b.ReportMetric(res.near.Seconds(), "near-s")
			b.ReportMetric(float64(res.searches), "searches")
		})
	}
}

// TestFollowKeepsUpWithFewerPlans: keeping a far slot and the capped route
// plans less and leaves the member no farther behind over each script. The
// bounds are what the same loop measured before #1613, when a member planned at
// every shift and every stop: its mean distance to the leader (with 1 % of
// room: a kept route differs a little from one planned again) and the time it
// took to come near; and, for the plans, what it measures with #1613.
func TestFollowKeepsUpWithFewerPlans(t *testing.T) {
	for _, tc := range []struct {
		script string
		gap    float64
		near   time.Duration
		// plans is the most the loop plans now; it planned 40, 10, 21 and
		// 26 times before.
		plans int
	}{
		{"near", 152, 1800 * time.Millisecond, 28},
		{"catchUp", 1972, 36800 * time.Millisecond, 8},
		{"far", 3990, 143900 * time.Millisecond, 18},
		{"farRoaming", 4854, 156200 * time.Millisecond, 24},
	} {
		t.Run(tc.script, func(t *testing.T) {
			i := slices.IndexFunc(simScripts, func(s simScript) bool { return s.name == tc.script })
			sc := simScripts[i]
			res := runSim(t, simNav(t, sc), sc)
			t.Logf("%+v", res)
			if res.meanGap > 1.01*tc.gap || res.near == 0 || res.near > tc.near {
				t.Errorf("mean gap %.0f, near after %s; want no more than %.0f and %s", res.meanGap, res.near, 1.01*tc.gap, tc.near)
			}
			if res.plans() > tc.plans {
				t.Errorf("%d plans, want at most %d", res.plans(), tc.plans)
			}
		})
	}
}
