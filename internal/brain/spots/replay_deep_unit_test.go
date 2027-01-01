package spots_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

func deepAt(s int) time.Time { return time.Date(2026, 12, 30, 21, 0, s, 0, time.UTC) }

// deepEnv is a replay's spots alone: "a" at the origin, "b" 10000 east of it and "c" 20000 east,
// with monsters up to level 30, 45 and 60.
func deepEnv() *nearEnv {
	e := &nearEnv{index: map[string]int{}, tops: map[string]int{}}
	for i, s := range []struct {
		name   string
		x, top int
	}{{"a", 0, 30}, {"b", 10000, 45}, {"c", 20000, 60}} {
		var sp datapack.Spot
		sp.Maker, sp.MaxLevel = s.name, s.top
		sp.Center.X = int32(s.x)
		e.list = append(e.list, sp)
		e.index[s.name], e.tops[s.name] = i, s.top
	}
	return e
}

func TestReplayDeepBins(t *testing.T) {
	for gap, want := range map[int]string{17: "<18", 18: "18-23", 24: "24-29", 35: "30-35", 36: "36-45", 45: "36-45", 46: "46+"} {
		if got := deepBin(gap); got != want {
			t.Errorf("deepBin(%d) = %q, want %q", gap, got, want)
		}
	}
	for line, want := range map[float64]string{10000: "<=10k", 20000: "10-20k", 20001: "20-40k", 40001: ">40k"} {
		if got := lineBins[lineBin(line)]; got != want {
			t.Errorf("lineBin(%.0f) = %q, want %q", line, got, want)
		}
	}
}

func TestReplayDeepReadsClaimLines(t *testing.T) {
	log := `time=2026-12-30T21:00:00Z level=INFO msg="spots: route" account=lead maker=a kind=pick line=900 char_level=70 answer=kept
time=2026-12-30T21:00:01Z level=INFO msg="spots: route" account=lead maker=b kind=pick line=30000 char_level=70 answer=refused
time=2026-12-30T21:00:02Z level=INFO msg="bot: died" account=lead entered_dead=true spot=a
time=2026-12-30T21:00:03Z level=INFO msg="bot: died" account=lead entered_dead=false spot=a npc_of_spot=false
time=2026-12-30T21:00:04Z level=INFO msg="party leader: no spot of its band in reach, no trip" account=lead lo=50 hi=70
time=2026-12-30T21:03:20Z level=INFO msg="spots: route" account=lead maker=c kind=pick line=100 char_level=70 answer=kept
`
	got, err := readDeep(strings.NewReader(log))
	if err != nil {
		t.Fatal(err)
	}
	a := got["lead"]
	if len(a.routes) != 2 || a.routes[0].maker != "a" || a.routes[0].line != 900 || a.routes[0].kind != "pick" {
		t.Errorf("kept claims %+v, want a's and c's", a.routes)
	}
	if len(a.asked) != 3 {
		t.Errorf("claim lines %d, want the refused one too", len(a.asked))
	}
	if len(a.deaths) != 1 || len(a.noSpot) != 1 || a.noSpot[0].lo != 50 {
		t.Errorf("deaths %+v, no spot %+v", a.deaths, a.noSpot)
	}
	if n := len(a.linesNear(deepAt(61), time.Minute)); n != 1 {
		t.Errorf("lines within a minute of 61 s: %d, want 1", n)
	}
}

func TestReplayDeepWalkDeaths(t *testing.T) {
	d := &deepAccount{
		routes: []deepRoute{{at: deepAt(0), maker: "a", line: 1000}, {at: deepAt(500), maker: "b", line: 1000}},
		deaths: []deepDeath{
			{deepAt(30), "a", false}, // on the way
			{deepAt(40), "a", true},  // a monster of the spot
			{deepAt(50), "z", false}, // another spot's
			{deepAt(71), "a", false}, // past the walk's time
		},
	}
	if got := walkDeaths(d, 0); got != 1 {
		t.Errorf("walk deaths %d, want 1", got)
	}
}

func TestReplayDeepJoin(t *testing.T) {
	stay := pstay{Start: deepAt(7200), Spot: "a", Class: 5, Level: 71}
	leading := func(from int) *account {
		return &account{orders: []leading{{deepAt(from), []string{"M"}}}}
	}
	claim := func(at int, maker string) *deepAccount {
		return &deepAccount{routes: []deepRoute{{at: deepAt(at), maker: maker, level: 70}}}
	}
	for _, tc := range []struct {
		name          string
		accounts      map[string]*account
		deep          map[string]*deepAccount
		ok, ambiguous bool
		pre           bool
	}{
		{name: "held for two hours", accounts: map[string]*account{"x": leading(0)}, deep: map[string]*deepAccount{"x": claim(0, "a")}, ok: true},
		{name: "claimed before the party", accounts: map[string]*account{"x": leading(100)}, deep: map[string]*deepAccount{"x": claim(0, "a")}, ok: true, pre: true},
		{name: "another spot claimed since", accounts: map[string]*account{"x": leading(0)}, deep: map[string]*deepAccount{"x": claim(0, "b")}},
		{name: "two leaders fit", accounts: map[string]*account{"x": leading(0), "y": leading(0)}, deep: map[string]*deepAccount{"x": claim(0, "a"), "y": claim(1, "a")}, ambiguous: true},
		{name: "the fresh claim of two", accounts: map[string]*account{"x": leading(0), "y": leading(0)}, deep: map[string]*deepAccount{"x": claim(0, "a"), "y": claim(7000, "a")}, ok: true},
	} {
		j, ok, many := joinDeep(stay, tc.accounts, tc.deep, map[string]int32{"x": 5, "y": 5})
		if ok != tc.ok || many != tc.ambiguous || j.preParty != tc.pre {
			t.Errorf("%s: ok %v, ambiguous %v, pre-party %v", tc.name, ok, many, j.preParty)
		}
		if tc.name == "the fresh claim of two" && j.account != "y" {
			t.Errorf("%s: joined %q", tc.name, j.account)
		}
	}
}

func TestReplayDeepPosition(t *testing.T) {
	e := deepEnv()
	// 50 s into a walk from a to c at 91 units a second.
	a := &account{places: []place{{at: deepAt(0), maker: "a"}, {at: deepAt(100), maker: "c"}}}
	got := e.track(a, deepAt(150), botclient.Point{})
	if got.X != 50*trackSpeed || got.Y != 0 {
		t.Errorf("track: %+v, want %d east", got, 50*trackSpeed)
	}
	// A line fits two spots as far from it; the log's place picks one, and one line alone is
	// trusted only near that place.
	at := deepAt(0)
	from, agrees := e.place(botclient.Point{X: 19000}, at, []deepRoute{{at: at, maker: "b", line: 10000}})
	if from.X != 20000 || !agrees {
		t.Errorf("place near c: %+v, %v", from, agrees)
	}
	from, agrees = e.place(botclient.Point{X: 1000}, at, []deepRoute{{at: at, maker: "b", line: 10000}})
	if from.X != 0 || !agrees {
		t.Errorf("place near a: %+v, %v", from, agrees)
	}
	if _, agrees = e.place(botclient.Point{X: 10000, Y: 90000}, at, []deepRoute{{at: at, maker: "b", line: 10000}}); agrees {
		t.Error("one line far from the log's place agrees")
	}
	// Two spots' lines fix it wherever the log's place was.
	two := []deepRoute{{at: at, maker: "b", line: 10000}, {at: at, maker: "c", line: 20000}}
	if from, agrees = e.place(botclient.Point{X: 20000, Y: 90000}, at, two); from.X != 0 || !agrees {
		t.Errorf("place by two lines: %+v, %v", from, agrees)
	}
}

func TestReplayDeepCharge(t *testing.T) {
	w := &walks{claims: [4]int{0, 10, 0, 0}, deaths: [4]int{0, 5, 0, 0}}
	// 15000 units at 150 a second is 100 s, beside a stay of 100 s.
	got := charge(rate{deaths: 36, exp: 100, adena: 10}, 100.0/3600, 15000, 150, w)
	want := rate{deaths: (36*100.0/3600 + .5) / (200.0 / 3600), exp: 50, adena: 5}
	if math.Abs(got.deaths-want.deaths) > 1e-9 || math.Abs(got.exp-want.exp) > 1e-9 || math.Abs(got.adena-want.adena) > 1e-9 {
		t.Errorf("charge %+v, want %+v", got, want)
	}
}

func TestReplayDeepBetweenKills(t *testing.T) {
	// A kill of 100 exp in 10 s is 36000 an hour; with 20 s between kills a third of it.
	if got := betweenKillsRate(100, 36000, 20); math.Abs(got-12000) > 1e-9 {
		t.Errorf("rate %v, want 12000", got)
	}
}

func TestReplayDeepFallbackOnly(t *testing.T) {
	e := deepEnv()
	lower, nearer := []spots.Cand{{I: 0}}, []spots.Cand{{I: 0}, {I: 2}}
	for _, tc := range []struct {
		name  string
		wide  bool
		calls [][]spots.Cand
		want  int
	}{
		{"a narrow band's first order is the fallback's", false, [][]spots.Cand{lower}, 1},
		{"a wide band's first order is its band pick's", true, [][]spots.Cand{lower, lower}, 1},
		{"an order with a nearer spot is left", false, [][]spots.Cand{nearer}, 0},
	} {
		changed := 0
		f := e.lowerOnly(60, tc.wide, func([]spots.Cand, map[int]float64) { changed++ })
		for _, c := range tc.calls {
			f(c, nil)
		}
		if changed != tc.want {
			t.Errorf("%s: changed %d orders, want %d", tc.name, changed, tc.want)
		}
	}
}
