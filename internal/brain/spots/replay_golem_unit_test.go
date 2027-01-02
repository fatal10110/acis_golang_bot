package spots

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

var golemT = time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC)

func near(a, b float64) bool { return a == b || math.Abs(a-b) < 1e-6 }

func TestGolemSpotsAndSums(t *testing.T) {
	for spot, want := range map[string]bool{"schuttgart14_2214_03m1": true, "schuttgart16_2214_03m1": false, "plain": false} {
		if got := golemSpot(spot); got != want {
			t.Errorf("golemSpot(%q) = %t", spot, got)
		}
	}
	g := sumStays([]stay{{Minutes: 30, Deaths: 1, Kills: 4, Adena: 10, Exp: 20}, {Minutes: 90, Deaths: 1}})
	if want := (golemSum{n: 2, h: 2, deaths: 2, kills: 4, adena: 10, earned: 20}); g != want {
		t.Errorf("sumStays = %+v", g)
	}
	// Byar's interval of 0 and 10 events.
	for _, tt := range []struct{ n, lo, hi float64 }{{0, 0, 3.668526}, {10, 4.787380, 18.391627}} {
		if lo, hi := poisson95(tt.n); math.Abs(lo-tt.lo) > 1e-3 || math.Abs(hi-tt.hi) > 1e-3 {
			t.Errorf("poisson95(%v) = %f, %f", tt.n, lo, hi)
		}
	}
}

func TestGolemMatched(t *testing.T) {
	ref := []stay{
		{Class: 1, Level: 65, Minutes: 120, Deaths: 2, Exp: 200, Adena: 20},
		{Class: 1, Level: 69, Minutes: 120, Deaths: 2, Exp: 200, Adena: 20},
		{Class: 1, Level: 70, Minutes: 60, Deaths: 100},  // another band of levels
		{Class: 2, Level: 65, Minutes: 60, Deaths: 3},    // another class
		{Class: 3, Level: 65, Minutes: 30, Deaths: 1000}, // under golemCellHours
	}
	of := []stay{{Class: 1, Level: 66, Minutes: 180}, {Class: 2, Level: 65, Minutes: 60}, {Class: 3, Level: 65, Minutes: 60}}
	d, e, a, covered := matched(of, ref)
	// 3 h at 1 death, 100 exp and 10 adena an hour, 1 h at 3 deaths; the third cell has no match.
	if !near(d, 1.5) || !near(e, 75) || !near(a, 7.5) || !near(covered, 0.8) {
		t.Errorf("matched = %f %f %f %f", d, e, a, covered)
	}
	if d, e, a, covered = matched(of[2:], ref); d != 0 || e != 0 || a != 0 || covered != 0 {
		t.Errorf("no cell: %f %f %f %f", d, e, a, covered)
	}
}

func TestGolemBreakEven(t *testing.T) {
	for _, tt := range []struct{ a, da, b, db, want float64 }{
		{1, 2, 2, 0, 0},           // a pays no more even with no death's time
		{2, 1, 1, 1, math.Inf(1)}, // a pays more at any price
		{2, 3, 1, 1, 3600},        // 2/(1+3t) = 1/(1+t) at t = 1 h
	} {
		if got := breakEven(tt.a, tt.da, tt.b, tt.db); !near(got, tt.want) {
			t.Errorf("breakEven(%v, %v, %v, %v) = %v, want %v", tt.a, tt.da, tt.b, tt.db, got, tt.want)
		}
	}
}

func TestGolemLog(t *testing.T) {
	const log = `time=2026-12-30T21:00:00Z level=INFO msg="bot starts" account=old brain=present
time=2026-12-30T21:01:00Z level=INFO msg="spots: route" account=a maker=schuttgart14_2214_01m1 kind=demand char_level=66 answer=kept
time=2026-12-30T21:02:00Z level=INFO msg="spots: route" account=a maker=schuttgart14_2214_01m1 kind=hunt char_level=66 answer=refused
time=2026-12-30T21:03:00Z level=INFO msg="spots: route" account=a maker=schuttgart14_2214_01m1 kind=far char_level=66 answer="refused: passes more"
time=2026-12-30T21:04:00Z level=INFO msg="spots: route" account=a maker=schuttgart14_2214_01m1 kind=lower char_level=66 answer="kept: out of refusals"
time=2026-12-30T21:05:00Z level=INFO msg="bot: died" account=a entered_dead=false char_level=66 class=52 spot=schuttgart14_2214_01m1 npc=22057
time=2026-12-30T21:06:00Z level=INFO msg="bot: died" account=a entered_dead=true char_level=66 class=52 spot=schuttgart14_2214_01m1 npc=22057
time=2026-12-30T21:07:00Z level=INFO msg="bot: died" account=a entered_dead=false char_level=66 class=52 spot="" npc=22057
time=2026-12-30T21:08:00Z level=INFO msg="bot: died" account=old entered_dead=false char_level=66 class=52 spot=x npc=1
time=2026-12-30T21:09:00Z level=INFO msg="hunt: demand spot" account=a spot=schuttgart14_2214_01m1 item=1894 price=5700
time=2026-12-30T21:09:00Z level=INFO msg="hunt: demand spot" account=a spot=other item=1894 price=5700
time=2026-12-30T21:10:00Z level=INFO msg="spots: fleet bar" account=a spot=aden08_2319_29m1
`
	l, err := readGolemLog(strings.NewReader(log), map[string]int32{"a": 52})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.deaths) != 1 || l.deaths[0].account != "a" || l.deaths[0].class != 52 || l.deaths[0].npc != 22057 {
		t.Errorf("deaths = %+v", l.deaths)
	}
	claims := l.claims[golemClaimKey{"schuttgart14_2214_01m1", 52, 66}]
	if len(claims) != 2 || claims[0].kind != "demand" || claims[1].kind != "lower" {
		t.Errorf("claims = %+v", claims)
	}
	if w := l.wants["1894"]; w != (golemWant{1, "5700"}) {
		t.Errorf("wants = %+v", l.wants)
	}
	if !slices.Equal(l.bars, []string{"aden08_2319_29m1"}) {
		t.Errorf("bars = %v", l.bars)
	}
}

func TestGolemPath(t *testing.T) {
	at := func(m int) time.Time { return golemT.Add(time.Duration(m) * time.Minute) }
	l := golemLog{claims: map[golemClaimKey][]golemClaim{{"s", 1, 60}: {{at(0), "a", "demand"}, {at(10), "b", "lower"}}}}
	for _, tt := range []struct {
		start time.Time
		level int32
		want  string
	}{
		{at(5), 60, "demand"},
		{at(10).Add(-time.Second), 60, "lower"}, // the two clocks, 2 s apart at most
		{at(29), 60, "lower"},
		{at(30), 60, "unjoined"},
		{at(-5), 60, "unjoined"},
		{at(5), 61, "unjoined"},
	} {
		if got := l.path(stay{Spot: "s", Class: 1, Level: tt.level, Start: tt.start}); got != tt.want {
			t.Errorf("path at %s level %d = %s, want %s", tt.start.Sub(golemT), tt.level, got, tt.want)
		}
	}
}

func TestGolemBars(t *testing.T) {
	// Ten deaths of three bots and ten stays of 6 minutes and 2 kills, one hour before at.
	var base []barEvent
	for i := range 10 {
		base = append(base, barEvent{at: golemT, level: 60, bot: int32(i%3 + 1), death: true},
			barEvent{at: golemT, level: 60, kills: 2, hours: 0.1})
	}
	at := golemT.Add(time.Hour)
	hourly, kills := barRule{perHour: 10}, barRule{kills: 2}
	change := func(f func([]barEvent)) []barEvent {
		e := slices.Clone(base)
		f(e)
		return e
	}
	for _, tt := range []struct {
		name   string
		rule   barRule
		events []barEvent
		level  int32
		at     time.Time
		want   bool
	}{
		{"10 deaths an hour", hourly, base, 60, at, true},
		{"2 kills a death", kills, base, 60, at, true},
		{"under the rate", barRule{perHour: 11}, base, 60, at, false},
		{"more kills a death", barRule{kills: 1.9}, base, 60, at, false},
		{"band", hourly, base, 65, at, true},
		{"past the band", hourly, base, 66, at, false},
		{"under the band", hourly, base, 54, at, false},
		{"out of the window", hourly, base, 60, golemT.Add(7 * time.Hour), false},
		{"nothing before at", hourly, base, 60, golemT, false},
		{"nine deaths", barRule{kills: 20}, slices.Delete(slices.Clone(base), 0, 1), 60, at, false},
		{"two bots", hourly, change(func(e []barEvent) {
			for i := range e {
				e[i].bot = min(e[i].bot, 2)
			}
		}), 60, at, false},
		{"nine stays", barRule{kills: 20}, slices.Delete(slices.Clone(base), 1, 2), 60, at, false},
	} {
		if got := tt.rule.bars(tt.events, tt.level, tt.at); got != tt.want {
			t.Errorf("%s: bars = %t", tt.name, got)
		}
	}

	deaths := []golemDeath{
		{at: golemT.Add(time.Hour), account: "b", spot: "f_02", level: 60, npc: 1},
		{at: golemT, account: "a", spot: "f_01", level: 60, npc: 1},
		{at: golemT, account: "a", spot: "f_01", level: 60},
	}
	stays := []stay{{Start: golemT, Spot: "f_01", Level: 60, Minutes: 30, Kills: 3}}
	maker := barEvents(barRule{}, deaths, stays)
	if len(maker) != 2 || len(maker["f_01"]) != 2 {
		t.Fatalf("by maker = %+v", maker)
	}
	family := barEvents(barRule{family: true}, deaths, stays)["f"]
	want := []barEvent{
		{at: golemT, level: 60, bot: 2, death: true},
		{at: golemT.Add(30 * time.Minute), level: 60, kills: 3, hours: 0.5},
		{at: golemT.Add(time.Hour), level: 60, bot: 1, death: true},
	}
	if !slices.Equal(family, want) {
		t.Errorf("by family = %+v", family)
	}
}

func TestGolemMostAtOnce(t *testing.T) {
	at := func(m int) time.Time { return golemT.Add(time.Duration(m) * time.Minute) }
	if got := mostAtOnce([]time.Time{at(300), at(0), at(119), at(120)}, 2*time.Hour); got != 2 {
		t.Errorf("mostAtOnce = %d", got)
	}
}

func TestGolemFits(t *testing.T) {
	s := stay{Minutes: 1, Margin: 2, ModelKill: 10, ModelDie: 100}
	// Reference odds: die/kill 8, read 4. The stay's: 10, so read 5 by its own terms.
	if f := golemFits(s, 4, 10, 80, 10, 40, true); !near(f.ref, 1) || !near(f.own, 2.5) {
		t.Errorf("fits = %+v", f)
	}
	s.ModelKill, s.ModelDie = 0, 0
	if f := golemFits(s, 4, 10, 80, 10, 40, true); !near(f.ref, 1) || !math.IsInf(f.own, 1) {
		t.Errorf("no recorded terms: %+v", f)
	}
	for _, f := range []golemFit{golemFits(s, 4, 10, 80, 10, 40, false), golemFits(s, 0, 10, 80, 10, 40, true)} {
		if !math.IsInf(f.ref, 1) || !math.IsInf(f.own, 1) {
			t.Errorf("not judged: %+v", f)
		}
	}
}

func TestGolemJoin(t *testing.T) {
	at := func(m int) time.Time { return golemT.Add(time.Duration(m) * time.Minute) }
	l := golemLog{
		claims: map[golemClaimKey][]golemClaim{
			{"s", 1, 60}: {{at(0), "a", "demand"}, {at(10), "b", "lower"}, {at(50), "a", "hunt"}, {at(52), "a", "hunt"}},
			{"r", 1, 60}: {{at(40), "b", "hunt"}},
		},
		deaths: []golemDeath{
			{at: at(-1), account: "a", spot: "s"}, // before any line
			{at: at(45), account: "a", spot: "s"},
			{at: at(45), account: "b", spot: "s"}, // its last line names r
			{at: at(45), account: "c", spot: "s"}, // a member: no line
		},
	}
	stays := []stay{
		{Spot: "s", Class: 1, Level: 60, Start: at(55)},
		{Spot: "s", Class: 1, Level: 60, Start: at(11)},
		{Spot: "s", Class: 1, Level: 60, Start: at(1)},
		{Spot: "s", Class: 2, Level: 60, Start: at(1)},
	}
	for i, want := range []struct {
		account    string
		ok, second bool
	}{{"a", true, false}, {"b", true, true}, {"a", true, false}, {"", false, false}} {
		if c, ok, second := l.claim(stays[i]); c.account != want.account || ok != want.ok || second != want.second {
			t.Errorf("claim of stay %d = %+v %t %t", i, c, ok, second)
		}
	}
	starts, joined, second := l.starts(stays)
	if joined != 3 || second != 1 || !slices.Equal(starts["a"], []time.Time{at(1), at(55)}) || !slices.Equal(starts["b"], []time.Time{at(11)}) {
		t.Errorf("starts = %v, %d, %d", starts, joined, second)
	}
	if own := l.own(); len(own) != 1 || own[0].account != "a" || own[0].at != at(45) {
		t.Errorf("own = %+v", own)
	}
}

func TestGolemLost(t *testing.T) {
	at := func(m int) time.Time { return golemT.Add(time.Duration(m) * time.Minute) }
	starts := map[string][]time.Time{"a": {at(0), at(20)}}
	deaths := map[string][]time.Time{"a": {at(5), at(8), at(30)}, "b": {at(1)}}
	// A death: the next death is sooner, then the next stay; the last one has neither, and
	// so has b's.
	got := golemLost([]golemFrom{{"a", at(5)}, {"a", at(8)}, {"a", at(30)}, {"b", at(1)}}, starts, deaths)
	if !slices.Equal(got, []float64{180, 720}) {
		t.Errorf("lost = %v", got)
	}
}

func TestGolemGaps(t *testing.T) {
	secs := []float64{7200, 100, 300, 200}
	g := gapOf(secs)
	if g != (golemGap{n: 4, q1: 200, med: 300, q3: 7200, mean: 1950, capped: 1050}) {
		t.Errorf("gapOf = %+v", g)
	}
	if secs[0] != 7200 {
		t.Errorf("gapOf sorted its argument: %v", secs)
	}
	if g := gapOf(nil); g != (golemGap{}) {
		t.Errorf("gapOf of none = %+v", g)
	}
	// 2 deaths a stay hour of half an hour each double the hour.
	if got := perPlay(10, 2, 1800); !near(got, 5) {
		t.Errorf("perPlay = %v", got)
	}
}
