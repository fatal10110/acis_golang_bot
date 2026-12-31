package spots_test

// The helpers of TestReplayPartyNear, which itself skips without a run.

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

var replayT0 = time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC)

func after(min float64) time.Time { return replayT0.Add(time.Duration(min * float64(time.Minute))) }

func TestReplayPartyStay(t *testing.T) {
	stays, err := readPartyStays(strings.NewReader(`{"spot":"a","party":3,"brain":"new","start":"2026-12-30T21:00:00Z","minutes":10}
not a line
{"party":2}`))
	if err != nil || len(stays) != 1 || stays[0].Party != 3 {
		t.Fatalf("stays %v, %v", stays, err)
	}
	s := stays[0]
	for _, c := range []struct {
		name string
		at   time.Time
		s    pstay
		want bool
	}{
		{"at its start", after(0), s, true},
		{"during", after(9), s, true},
		{"before", after(-1), s, false},
		{"ended", after(10), s, false},
		{"beside holds no place", after(1), pstay{Start: replayT0, Minutes: 10, Beside: true}, false},
	} {
		if got := c.s.heldAt(c.at); got != c.want {
			t.Errorf("%s: held %v, want %v", c.name, got, c.want)
		}
	}
	for _, c := range []struct {
		name string
		s    pstay
		want bool
	}{
		{"a party's", pstay{Party: 2, Brain: "new", Spot: "a"}, true},
		{"solo", pstay{Party: 1, Brain: "new", Spot: "a"}, false},
		{"the present brain's", pstay{Party: 2, Brain: "present", Spot: "a"}, false},
		{"at the spot left out", pstay{Party: 2, Brain: "new", Spot: "godard04_2416_20m1"}, false},
	} {
		if got := c.s.party(); got != c.want {
			t.Errorf("%s: party %v, want %v", c.name, got, c.want)
		}
	}
}

const replayLog = `time=2026-12-30T21:00:00Z level=INFO msg="party order" account=lead order="lead A B"
time=2026-12-30T21:01:00Z level=INFO msg="spots: route" account=lead maker=one kind=pick char_level=60 answer=kept
time=2026-12-30T21:02:00Z level=INFO msg="bot: restart" account=lead x=10 y=20 z=30
time=2026-12-30T21:03:00Z level=INFO msg="spots: route" account=lead maker=refused char_level=60 answer=refused
time=2026-12-30T21:03:30Z level=INFO msg="spots: route" account=lead maker=held char_level=60 answer="held back"
time=2026-12-30T21:04:00Z level=INFO msg="spots: route" account=lead maker=two kind=pick char_level=61 answer="kept: out of refusals"
time=2026-12-30T21:05:00Z level=INFO msg="bot: died" account=lead char_level=62 x=1 y=2 z=3
time=2026-12-30T21:06:00Z level=INFO msg="party order" account=lead order=unparty
time=2026-12-30T21:07:00Z level=INFO msg="other"
`

func TestReplayPartyLog(t *testing.T) {
	accounts, err := readAccounts(strings.NewReader(replayLog))
	if err != nil {
		t.Fatal(err)
	}
	a := accounts["lead"]
	if a == nil || len(accounts) != 1 {
		t.Fatalf("accounts %v", accounts)
	}
	if got := a.membersAt(after(5)); !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("members %v", got)
	}
	if a.membersAt(after(6)) != nil || a.membersAt(after(-1)) != nil {
		t.Error("leads after unparty or before its order")
	}
	var makers []string
	for _, r := range a.routes {
		makers = append(makers, r.maker)
	}
	if !slices.Equal(makers, []string{"one", "two"}) {
		t.Errorf("claim lines %v: refused and held back ones claim nothing", makers)
	}
	if r, ok := a.routeAt(after(4)); !ok || r.maker != "two" || r.level != 61 {
		t.Errorf("claim at its line: %v %v", r, ok)
	}
	if r, ok := a.routeAt(after(3)); !ok || r.maker != "one" {
		t.Errorf("claim before: %v %v", r, ok)
	}
	if _, ok := a.routeAt(after(0)); ok {
		t.Error("a claim before any line")
	}
	// Strictly before: the claim's own line never places the leader.
	if p, ok := a.placeBefore(after(4)); !ok || !p.town || p.x != 10 || p.y != 20 || p.z != 30 {
		t.Errorf("place before the second claim: %+v %v", p, ok)
	}
	if p, ok := a.placeBefore(after(2)); !ok || p.maker != "one" {
		t.Errorf("place at the restart: %+v %v", p, ok)
	}
	if p, ok := a.placeBefore(after(6)); !ok || p.town || p.x != 1 {
		t.Errorf("place after a death: %+v %v", p, ok)
	}
	for _, c := range []struct {
		at   float64
		want int32
	}{{0, 60}, {4.4, 61}, {4.6, 62}, {60, 62}} {
		if l, ok := a.levelNear(after(c.at)); !ok || l != c.want {
			t.Errorf("level near %v: %d %v, want %d", c.at, l, ok, c.want)
		}
	}
	if _, ok := (&account{}).levelNear(replayT0); ok {
		t.Error("a level with no line")
	}
}

func TestReplayPartyJoin(t *testing.T) {
	claimed := func(at float64, maker string, level int32) *account {
		return &account{
			orders: []leading{{at: after(-90), members: []string{"m"}}},
			routes: []routeLine{{after(at), maker, level}},
		}
	}
	stay := pstay{Start: after(30), Spot: "a", Class: 5, Level: 60}
	class := map[string]int32{"x": 5, "y": 5, "other": 6}
	follower := claimed(29, "a", 60)
	follower.orders = append(follower.orders, leading{at: after(0)})
	// moved claimed the spot and then another before the stay.
	moved := claimed(25, "a", 60)
	moved.routes = append(moved.routes, routeLine{after(28), "b", 60})
	for _, c := range []struct {
		name      string
		accounts  map[string]*account
		want      string
		ambiguous bool
	}{
		{"its claim", map[string]*account{"x": claimed(29, "a", 60)}, "x", false},
		{"a level up since", map[string]*account{"x": claimed(29, "a", 59)}, "x", false},
		{"two levels under", map[string]*account{"x": claimed(29, "a", 58)}, "", false},
		{"a level over", map[string]*account{"x": claimed(29, "a", 61)}, "", false},
		{"another spot since", map[string]*account{"x": moved}, "", false},
		{"another class", map[string]*account{"other": claimed(29, "a", 60)}, "", false},
		{"not leading", map[string]*account{"x": follower}, "", false},
		{"written after the start", map[string]*account{"x": claimed(31, "a", 60)}, "", false},
		{"kept for under an hour", map[string]*account{"x": claimed(-25, "a", 60)}, "x", false},
		{"older than a claim is kept", map[string]*account{"x": claimed(-31, "a", 60)}, "", false},
		{"two leaders", map[string]*account{"x": claimed(29, "a", 60), "y": claimed(28, "a", 60)}, "", true},
		{"the fresh one of two", map[string]*account{"x": claimed(29, "a", 60), "y": claimed(0, "a", 60)}, "x", false},
		{"two old ones", map[string]*account{"x": claimed(1, "a", 60), "y": claimed(0, "a", 60)}, "", true},
	} {
		k, ok, ambiguous := joinStay(stay, c.accounts, class)
		if k.account != c.want || ok != (c.want != "") || ambiguous != c.ambiguous {
			t.Errorf("%s: joined %q %v %v, want %q ambiguous %v", c.name, k.account, ok, ambiguous, c.want, c.ambiguous)
		}
		if ok && !k.at.Equal(c.accounts[c.want].routes[0].at) {
			t.Errorf("%s: claim at %v", c.name, k.at)
		}
	}
}

func TestReplayPartyHeld(t *testing.T) {
	stays := []pstay{
		{Start: replayT0, Minutes: 30, Spot: "a", Party: 3, account: "other"},
		{Start: replayT0, Minutes: 30, Spot: "a", Party: 1},
		{Start: replayT0, Minutes: 30, Spot: "b", Party: 2, account: "me"},
		{Start: replayT0, Minutes: 30, Spot: "c"},
		{Start: after(20), Minutes: 30, Spot: "d", Party: 2},
	}
	got := heldSpots(stays, after(10), "me")
	if len(got) != 2 || got["a"] != 4 || got["c"] != 1 {
		t.Errorf("held %v, want a 4 and c 1", got)
	}
}

func TestReplayPartyRecords(t *testing.T) {
	stay := func(spot string, level int32, minutes float64, deaths int, account string) pstay {
		return pstay{Spot: spot, Level: level, Minutes: minutes, Deaths: deaths, Exp: float64(deaths) * 100, Adena: float64(deaths) * 10, Party: 2, Brain: "new", account: account}
	}
	stays := []pstay{
		stay("a", 60, 60, 2, "x"),
		stay("a", 63, 60, 4, ""),
		stay("a", 64, 60, 100, "x"), // past recordLevels
		stay("a", 60, 60, 100, "me"),
		stay("b", 60, 29, 100, "x"), // under half an hour
		stay("c", 60, 60, 8, "x"),
		{Spot: "a", Level: 60, Minutes: 60, Deaths: 100, Party: 1, Brain: "new", account: "x"}, // solo
	}
	r, ok := spotRecord(stays, "a", 60, "me")
	if !ok || r != (rate{deaths: 3, exp: 300, adena: 30, hours: 2}) {
		t.Errorf("record of a: %+v %v", r, ok)
	}
	if _, ok := spotRecord(stays, "b", 60, "me"); ok {
		t.Error("a record of under half an hour")
	}
	tops := map[string]int{"a": 58, "b": 58, "c": 30}
	if r, ok := classRecord(stays, tops, "low", 60, "me"); !ok || r.deaths != 8 || r.hours != 1 {
		t.Errorf("record of the low class: %+v %v", r, ok)
	}
	if r, ok := classRecord(stays, tops, "near", 60, "me"); !ok || math.Abs(r.deaths-(6+100)/(2+29./60)) > 1e-9 {
		t.Errorf("record of the near class: %+v %v", r, ok)
	}
}

func TestReplayPartyRefuses(t *testing.T) {
	for _, c := range []struct {
		level int32
		top   int
		want  string
	}{{60, 62, "near"}, {60, 52, "near"}, {60, 51, "mid"}, {60, 43, "mid"}, {60, 42, "low"}} {
		if got := gapClass(c.level, c.top); got != c.want {
			t.Errorf("gap class of %d at %d: %s, want %s", c.level, c.top, got, c.want)
		}
	}
	floor := arm{floor: 3}
	all := arm{floor: math.Inf(1)}
	for _, c := range []struct {
		name      string
		a         arm
		top       int
		die, kill float64
		read      bool
		scale     float64
		lowered   bool
		want      bool
	}{
		{"near under the floor", floor, 60, 29, 10, true, 1, false, true},
		{"near at the floor", floor, 60, 30, 10, true, 1, false, false},
		{"the floor on the run's scale", floor, 60, 39, 10, true, 1.4, false, true},
		{"no reading", floor, 60, 0, 10, false, 1, false, false},
		{"no floor", arm{}, 60, 1, 10, true, 1, false, false},
		{"every near spot, unread", all, 60, 0, 0, false, 1, false, true},
		{"between, the band as it is", floor, 50, 1, 10, true, 1, false, false},
		{"between, the floor dropped", floor, 50, 100, 10, true, 1, true, true},
		{"far under, the floor dropped", all, 40, 1, 10, true, 1, true, false},
	} {
		if got := c.a.refuses(60, c.top, c.die, c.kill, c.read, c.scale, c.lowered); got != c.want {
			t.Errorf("%s: refused %v, want %v", c.name, got, c.want)
		}
	}
}

func TestReplayPartyShare(t *testing.T) {
	if got := leaderShare(60, []int32{60, 60}); math.Abs(got-1./3) > 1e-9 {
		t.Errorf("share of an even band %v", got)
	}
	if got := leaderShare(60, []int32{30}); math.Abs(got-.8) > 1e-9 {
		t.Errorf("share above a member %v", got)
	}
}

func TestReplayPartyJudge(t *testing.T) {
	pairs := []paired{
		{"a", 1, rate{deaths: 4, exp: 10, adena: 8}, rate{deaths: 1, exp: 20, adena: 2}},
		{"b", 3, rate{deaths: 0, exp: 10, adena: 8}, rate{deaths: 1, exp: 12, adena: 2}},
	}
	c, o := sums(pairs)
	if c != (rate{deaths: 1, exp: 10, adena: 8, hours: 4}) || o != (rate{deaths: 1, exp: 14, adena: 2, hours: 4}) {
		t.Errorf("sums %+v %+v", c, o)
	}
	// By leader: a resample is both a (-3 deaths an hour), both b (+1) or one of each (0).
	lo, hi := spread(pairs, 500)
	if lo.deaths != -3 || hi.deaths != 1 || lo.exp != 2 || hi.exp != 10 || lo.adena != -6 || hi.adena != -6 {
		t.Errorf("spread %+v %+v", lo, hi)
	}
	// One leader alone has no spread, however many claims it made.
	lo, hi = spread([]paired{pairs[0], {"a", 3, pairs[1].control, pairs[1].option}}, 100)
	if lo != hi || lo.deaths != 0 {
		t.Errorf("one leader's spread %+v %+v", lo, hi)
	}
	if lo, hi := spread(nil, 10); lo != (rate{}) || hi != (rate{}) {
		t.Errorf("no pair: %+v %+v", lo, hi)
	}
}

func TestReplayPartyAdenaSplit(t *testing.T) {
	// 19 stays of half an hour at 10 an hour and one of two hours that dropped 1000.
	var stays []pstay
	for range 19 {
		stays = append(stays, pstay{Minutes: 30, Adena: 5})
	}
	stays = append(stays, pstay{Minutes: 120, Adena: 1000})
	want := adenaSplit{n: 20, hours: 11.5, rate: 1095 / 11.5, median: 10, trimmed: 10, topPart: 1000. / 1095}
	if got := splitAdena(stays); got != want {
		t.Errorf("split %+v, want %+v", got, want)
	}
	if got := splitAdena(nil); got != (adenaSplit{}) {
		t.Errorf("split of no stay %+v", got)
	}
}

func TestReplayPartyFrom(t *testing.T) {
	spot := func(maker string, x int32) datapack.Spot {
		sp := datapack.Spot{Maker: maker}
		sp.Center.X = x
		return sp
	}
	e := &nearEnv{
		list:  []datapack.Spot{spot("own", 1000), spot("near", 2000), spot("far", 90000)},
		index: map[string]int{"own": 0, "near": 1, "far": 2},
		towns: []botclient.Point{{X: 50000}, {X: 3000}},
	}
	for _, c := range []struct {
		name   string
		places []place
		want   int32
		placed bool
	}{
		{"its last spot", []place{{at: after(1), maker: "near"}}, 2000, true},
		{"the nearest town after a restart", []place{{at: after(1), x: 4000, town: true}}, 3000, true},
		{"where it died", []place{{at: after(1), x: 4000}}, 4000, true},
		{"out of the pick's reach", []place{{at: after(1), maker: "far"}}, 1000, false},
		{"an unknown spot", []place{{at: after(1), maker: "gone"}}, 1000, false},
		{"none before", []place{{at: after(9), maker: "near"}}, 1000, false},
	} {
		got, placed := e.from(&account{places: c.places}, after(5), "own")
		if got.X != c.want || placed != c.placed {
			t.Errorf("%s: from %d %v, want %d %v", c.name, got.X, placed, c.want, c.placed)
		}
	}
}

func TestReplayPartyLoss(t *testing.T) {
	levels, err := player.NewLevelTable(map[int]player.Level{
		70: {RequiredExpToLevelUp: 1000, ExpLossAtDeath: 4},
		71: {RequiredExpToLevelUp: 1500, ExpLossAtDeath: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &nearEnv{levels: levels}
	if got := e.loss(70); got != 20 {
		t.Errorf("loss %v, want 4 %% of the level's 500", got)
	}
	if got := e.loss(71); got != 0 {
		t.Errorf("loss past the table %v", got)
	}
}
