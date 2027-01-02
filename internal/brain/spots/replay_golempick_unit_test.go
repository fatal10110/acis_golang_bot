package spots

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// pickDrops is the datapack of the pick's spots: their toads drop one ore a kill.
func pickDrops() *datapack.Datapack {
	return &datapack.Datapack{
		NPCs:   map[int32]datapack.NPC{payOreMob: dropsOf(datapack.DropKindDrop, 100, valueOre, 100, 1, 1)},
		Prices: map[int32]int32{valueOre: 150},
	}
}

// pickRig is the squire hunting nothing yet, among spots with no navigation: golemPick reads
// lines only.
func pickRig(t *testing.T, spots ...datapack.Spot) *Spots {
	t.Helper()
	return newRig(t, squire14, 3, pickDrops(), spots...).spots()
}

func TestGolemPick(t *testing.T) {
	// readRatio is die/(margin*kill) of the spot as the demand claim reads it: the bar it passes.
	readRatio := func(s *Spots, i int) float64 {
		margin, kill, die, ok := s.readOdds(s.spotAt(i), t0)
		if !ok {
			t.Fatalf("spot %d: no reading", i)
		}
		return die / (margin * kill)
	}
	wants := map[int32]int64{valueOre: 150}
	stayAt := stay{Level: 14, X: 1000, Y: 2000}
	pick := func(s *Spots, wants map[int32]int64, bar, tier float64, over bool) (string, string) {
		i, path := golemPick(s, s.registry().Spots(), stayAt, t0, wants, bar, tier, over)
		if path == "none" {
			return "", path
		}
		return s.spotAt(i).Maker, path
	}
	// Two lower spots: the deeper one (higher monsters) leaves fewer kills.
	lower := []datapack.Spot{paySpot("deep", 2000, 8, 40), paySpot("safe", 2500, 7, 5)}
	own := paySpot("own", 3000, 14, 5)

	t.Run("bar", func(t *testing.T) {
		s := pickRig(t, lower...)
		deep, safe := readRatio(s, 0), readRatio(s, 1)
		if !(deep < safe) {
			t.Fatalf("read ratios %v %v, want the deep spot's under the safe one's", deep, safe)
		}
		// A bar over deep's ratio leaves safe the one demand spot.
		if got, path := pick(s, wants, (deep+safe)/2, 1, true); got != "safe" || path != "demand" {
			t.Errorf("pick = %s %s, want safe demand", got, path)
		}
		// With no want there is no demand spot: claimLower's.
		if _, path := pick(s, nil, 1, 1, true); path != "lower" {
			t.Errorf("path with no want = %s, want lower", path)
		}
		// A bar no spot passes leaves no demand spot either.
		if _, path := pick(s, wants, safe*2, 1, true); path != "lower" {
			t.Errorf("path over every bar = %s, want lower", path)
		}
	})
	t.Run("tier", func(t *testing.T) {
		// With no drop nothing is worth anything: the tier, then the monsters' level, order the spots.
		s := newRig(t, squire14, 3, nil, lower...).spots()
		deep, safe := readRatio(s, 0), readRatio(s, 1)
		// Every spot passes the tier: the higher monsters first. The tier over deep's ratio ranks it
		// last, whatever it is worth.
		if got, _ := pick(s, nil, 1, deep/2, true); got != "deep" {
			t.Errorf("pick = %s, want deep: both pass, highest monsters first", got)
		}
		if got, _ := pick(s, nil, 1, (deep+safe)/2, true); got != "safe" {
			t.Errorf("pick = %s, want safe: deep fails the tier", got)
		}
	})
	t.Run("own and claims given back", func(t *testing.T) {
		s := pickRig(t, own, lower[1])
		for range 3 {
			if got, path := pick(s, nil, 1, 1, false); got != "own" || path != "own" {
				t.Fatalf("pick = %s %s, want own own", got, path)
			}
		}
	})
	t.Run("full", func(t *testing.T) {
		for name, spots := range map[string][]datapack.Spot{"lower": lower[1:], "own": {own, lower[1]}} {
			s := pickRig(t, spots...)
			for i := range spots {
				for {
					if _, ok := s.registry().ClaimN([]int{i}, 1); !ok {
						break
					}
				}
			}
			if got, path := pick(s, wants, 1, 1, false); path != "none" {
				t.Errorf("%s full, not over: pick = %s %s, want none", name, got, path)
			}
			if got, _ := pick(s, wants, 1, 1, true); got != spots[0].Maker {
				t.Errorf("%s full, over: pick = %q, want %s past its cap", name, got, spots[0].Maker)
			}
			s.p.Spots.Overflow = false
			if _, path := pick(s, wants, 1, 1, true); path != "none" {
				t.Errorf("%s full, no overflow by the persona: path %s, want none", name, path)
			}
		}
	})
	t.Run("thin", func(t *testing.T) {
		// A spot of its level whose deaths take all it pays: the lower spot that pays first.
		s := pickRig(t, paySpot("thin", 3000, 14, 30), lower[1])
		s.price = payPrice{death: defaultDeathSeconds}
		if got, path := pick(s, nil, 1, 1, true); got != "safe" || path != "lower" {
			t.Errorf("pick = %s %s, want safe lower", got, path)
		}
	})
}

func TestWantSource(t *testing.T) {
	s := pickRig(t, paySpot("low", 2000, 8, 5))
	if !s.wantSource(s.spotAt(0), map[int32]int64{valueOre: 1}) || s.wantSource(s.spotAt(0), map[int32]int64{valueGem: 1}) {
		t.Error("wantSource, want the ore's spot a source of ore only")
	}
	dp := pickDrops()
	dp.NPCs[payOreMob] = dropsOf(datapack.DropKindSpoil, 100, valueOre, 100, 1, 1)
	sp := newRig(t, squire14, 3, dp, paySpot("low", 2000, 8, 5)).spots()
	if sp.wantSource(sp.spotAt(0), map[int32]int64{valueOre: 1}) {
		t.Error("wantSource counts a spoil drop")
	}
}

func TestDemandLines(t *testing.T) {
	lines, err := readDemandLines(strings.NewReader(`time=2026-12-30T21:00:00+02:00 level=INFO msg="hunt: demand spot" account=a spot=s item=5 price=30 lower=true
time=2026-12-30T21:30:00+02:00 level=INFO msg="hunt: demand spot" account=b spot=s item=5 price=10 lower=true
time=2026-12-30T22:00:00+02:00 level=INFO msg="spots: route" account=b item=6 price=1
time=2026-12-30T22:00:00+02:00 level=INFO msg="hunt: demand spot" account=b spot=s item=7 price=x lower=true
time=2026-12-30T22:10:00+02:00 level=INFO msg="hunt: demand spot" account=b spot=s item=5 price=20 lower=true
time=2026-12-30T22:20:00+02:00 level=INFO msg="hunt: demand spot" account=b spot=s item=8 price=4 lower=true
`))
	if err != nil || len(lines) != 4 {
		t.Fatalf("%d lines, %v", len(lines), err)
	}
	if got, want := medianPrices(lines), map[int32]int64{5: 20, 8: 4}; !maps.Equal(got, want) {
		t.Errorf("medianPrices = %v, want %v", got, want)
	}
	at := lines[2].at // 22:10
	for name, tt := range map[string]struct {
		at   time.Time
		want []int32
	}{
		"its own line, 2 s after": {lines[3].at.Add(-2 * time.Second), []int32{5, 8}},
		"a line over 2 s after":   {lines[3].at.Add(-3 * time.Second), []int32{5}},
		"not yet written":         {at.Add(-time.Minute), []int32{5}},
		"both of the hour":        {lines[3].at, []int32{5, 8}},
		"past the hour":           {lines[3].at.Add(golemPickWant + time.Second), nil},
		"before any":              {lines[0].at.Add(-time.Hour), nil},
	} {
		got := slices.Sorted(maps.Keys(openWants(lines, tt.at)))
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: open %v, want %v", name, got, tt.want)
		}
	}
}

func TestTableFeeds(t *testing.T) {
	at := time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC)
	got := tableFeeds([]stay{
		{Start: at.Add(time.Minute), Spot: "b", Level: 60, Role: "support", Minutes: 2},
		{Start: at, Spot: "a", Level: 61, Minutes: 12, Deaths: 2},
		{Start: at, Spot: "party", Party: 2, Minutes: 60},
		{Start: at, Spot: "earning", Earning: true, Minutes: 60},
		{Start: at, Spot: "none", Party: 1},
	})
	feed := func(min int, spot string, level int32, role botclient.Role, hours, deaths float64) tableFeed {
		return tableFeed{at.Add(time.Duration(min) * time.Minute), spot, level, role, hours, deaths}
	}
	d, s := botclient.RoleDamage, botclient.RoleSupport
	want := []tableFeed{
		feed(0, "none", 0, d, 0, 0),
		feed(3, "b", 60, s, 2./60, 0),
		feed(5, "a", 61, d, 5./60, 0),
		feed(10, "a", 61, d, 5./60, 0),
		feed(12, "a", 61, d, 2./60, 2),
	}
	if len(got) != len(want) {
		t.Fatalf("%d feeds %v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if g, w := got[i], want[i]; !g.at.Equal(w.at) || g.spot != w.spot || g.level != w.level || g.role != w.role || !near(g.hours, w.hours) || g.deaths != w.deaths {
			t.Errorf("feed %d = %+v, want %+v", i, g, w)
		}
	}
}

func TestPickRecords(t *testing.T) {
	at := time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC)
	hour := func(n int) time.Time { return at.Add(time.Duration(n) * time.Hour) }
	log := golemLog{claims: map[golemClaimKey][]golemClaim{}}
	var stays []stay
	add := func(account, spot string, class, level int32, n int, s stay) {
		s.Start, s.Spot, s.Class, s.Level = hour(n), spot, class, level
		k := golemClaimKey{spot, class, level}
		log.claims[k] = append(log.claims[k], golemClaim{at: s.Start, account: account})
		stays = append(stays, s)
	}
	add("me", "x", 1, 60, 0, stay{Minutes: 60, Exp: 1000})
	add("a", "x", 1, 60, 1, stay{Minutes: 60, Exp: 100, Adena: 10, Deaths: 1})
	add("b", "x", 1, 62, 3, stay{Minutes: 60, Exp: 300, Adena: 30, Deaths: 1})
	add("c", "x", 1, 63, 1, stay{Minutes: 60, Exp: 5000})
	add("d", "x", 2, 60, 1, stay{Minutes: 60, Exp: 400, Adena: 40, Deaths: 2})
	add("e", "y", 1, 60, 1, stay{Minutes: 60, Exp: 600, Adena: 60})
	add("e", "y", 2, 60, 1, stay{Minutes: 60, Exp: 800, Adena: 80, Deaths: 4})
	add("f", "thin", 1, 60, 1, stay{Minutes: 20, Exp: 1})
	add("g", "x", 1, 60, 1, stay{Minutes: 60, Exp: 7000, Beside: true})
	add("h", "x", 1, 60, 1, stay{Minutes: 60, Exp: 7000, Earning: true})
	add("i", "x", 1, 60, 1, stay{Minutes: 60, Exp: 7000, Party: 2})
	stays = append(stays, stay{Start: hour(1), Spot: "x", Class: 1, Level: 59, Minutes: 60, Exp: 9000}) // no claim line
	died := func(account, spot string, class, level int32, n int) golemDeath {
		return golemDeath{at: hour(n), account: account, spot: spot, class: class, level: level}
	}
	r := newPickRecords(stays, log, []golemDeath{
		died("a", "x", 1, 60, 1), died("b", "x", 1, 62, 3), died("j", "x", 1, 60, 3), died("me", "x", 1, 60, 1), died("k", "x", 2, 60, 1), died("c", "x", 1, 63, 1),
	})
	me := stay{Start: hour(2), Class: 1, Level: 60}
	// a and b: level 63, the other class, me, beside, earning, party and unnamed stays are out; 3
	// died lines of the class in 2 hours, over the stays' 2 deaths.
	if got, ok := r.at("x", me, "me", pickView{}); !ok || got != (pickRate{200, 20, 1, 1.5}) {
		t.Errorf("same class = %+v %t", got, ok)
	}
	// The stays after the replayed one's start only: b's, and 2 died lines (b, j) in its hour.
	if got, ok := r.at("x", me, "me", pickView{after: true}); !ok || got != (pickRate{300, 30, 1, 2}) {
		t.Errorf("after = %+v %t", got, ok)
	}
	if _, ok := r.at("thin", me, "me", pickView{}); ok {
		t.Error("a record under the least hours counts")
	}
	if _, ok := r.at("x", stay{Class: 3, Level: 60}, "me", pickView{}); ok {
		t.Error("a class with no stay has a record")
	}
	// Adjusted: a, b and d over what their classes made everywhere, on class 1's scale.
	c1, c2 := r.cells[cellOf(1, 60)], r.cells[cellOf(2, 60)]
	got, ok := r.at("x", me, "me", pickView{adjusted: true})
	want := (100 + 300 + 400.) / (2*c1.exp + c2.exp) * c1.exp
	if !ok || !near(got.exp, want) || !near(got.deaths, 4/(2*c1.deaths+c2.deaths)*c1.deaths) || got.allDeaths < got.deaths {
		t.Errorf("adjusted = %+v %t, want exp %v", got, ok, want)
	}
	// a, b, j and k's died lines are the 4 the stays record.
	if want := 4 / (2*c1.allDeaths + c2.allDeaths) * c1.allDeaths; !near(got.allDeaths, max(want, got.deaths)) {
		t.Errorf("adjusted allDeaths = %v, want %v", got.allDeaths, want)
	}
	// A class with no stay anywhere near its level has no scale.
	if _, ok := r.at("x", stay{Class: 3, Level: 60}, "me", pickView{adjusted: true}); ok {
		t.Error("adjusted, a class with no cell has a record")
	}
}

func TestPickSides(t *testing.T) {
	r := pickRate{exp: 1000, adena: 100, deaths: 2, allDeaths: 4}
	// 2 deaths at 900 s an hour cost half an hour, 4 at 900 s an hour.
	if lo, hi := r.low(r.exp), r.high(r.exp, 900); !near(lo, 1000/1.5) || !near(hi, 500) {
		t.Errorf("low, high = %v, %v", lo, hi)
	}
	var a pickSide
	if lo, hi := a.play(1); lo != 0 || hi != 0 {
		t.Errorf("an empty side plays %v, %v", lo, hi)
	}
	a.add(1, r, 900)
	a.add(3, pickRate{exp: 200, allDeaths: 1}, 1800)
	// 4 h of stays, exp 1600: 2 stay deaths at 900 s, and 4 died lines at 900 s and 3 at 1800 s.
	if lo, hi := a.play(a.exp); !near(lo, 1600/4.5) || !near(hi, 1600/6.5) {
		t.Errorf("play = %v, %v", lo, hi)
	}
	exp := func(r pickRate) float64 { return r.exp }
	for name, tt := range map[string]struct {
		control, cand pickRate
		gap, candGap  float64
		want          int
	}{
		"control pays more":            {pickRate{exp: 200}, pickRate{exp: 100}, 900, 900, 0},
		"candidate pays more":          {pickRate{exp: 100}, pickRate{exp: 200}, 900, 900, 1},
		"equal":                        {pickRate{exp: 100}, pickRate{exp: 100}, 900, 900, 2},
		"only at the low cost":         {pickRate{exp: 110, allDeaths: 4}, pickRate{exp: 100}, 900, 900, 2},
		"the candidate's dearer gap":   {pickRate{exp: 100, allDeaths: 1}, pickRate{exp: 110, allDeaths: 1}, 0, 3600, 2},
		"the candidate only at a cost": {pickRate{exp: 100, allDeaths: 4}, pickRate{exp: 90}, 900, 900, 2},
	} {
		if got := better(tt.control, tt.cand, exp, tt.gap, tt.candGap); got != tt.want {
			t.Errorf("%s: better = %d, want %d", name, got, tt.want)
		}
	}
	var c pickCompare
	c.add(2, pickRate{exp: 100}, pickRate{exp: 200}, true, true, 900, 900)
	c.add(1, pickRate{}, pickRate{exp: 200}, false, true, 900, 900)
	c.add(1, pickRate{exp: 200}, pickRate{}, true, false, 900, 900)
	if c.both != 1 || c.noControl != 1 || c.noCand != 1 || c.control.h != 2 || c.cand.exp != 400 || c.exp != [3]int{0, 1, 0} || c.expHours[1] != 2 {
		t.Errorf("compare = %+v", c)
	}
}

func TestTopCounts(t *testing.T) {
	if got := toGolems(map[string]int{"schuttgart14_2214_03m1": 2, "schuttgart14_2214_95m1": 3, "aden01_2418_1": 7}); got != 5 {
		t.Errorf("toGolems = %d", got)
	}
	if got := topCounts(map[string]int{"a": 1, "c": 3, "b": 3, "d": 2}, 3); got != "b 3, c 3, d 2" {
		t.Errorf("topCounts = %q", got)
	}
	if got := topCounts(nil, 3); got != "" {
		t.Errorf("topCounts of none = %q", got)
	}
}
