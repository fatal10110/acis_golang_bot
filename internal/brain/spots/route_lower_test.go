package spots

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of a risky demand claim past the budget (#1690, routeFallback). The bot is payBot's
// level 14 squire. Spot 0 is the demand spot claimed, whose walk passes over, a pack of level 40;
// the lower spots (levels 4 to 6, which pay) follow, and every walk is a kept verdict, so a case
// says what each passes.

// The fallback rig's spots: the demand claim, then the packs a walk may pass, then the lower ones.
const (
	fallClaim = iota
	fallOver  // outlevels the bot
	fallHeavy // too far under it to read a risk, a sum of pack past routeHeavy
	fallGrey  // a pack a safe walk passes
	fallLow   // the first lower spot
)

// walkOf is what the walk to a lower spot passes.
type walkOf int

const (
	walkSafe walkOf = iota
	walkRisky
	walkCrowded
	walkUnrouted
)

// fallRig is the bot over the claim and one lower spot for each of walks, in claimLower's
// order: nearest first among spots of one worth.
func fallRig(t *testing.T, barren bool, walks ...walkOf) (*Spots, *bytes.Buffer) {
	t.Helper()
	spots := []datapack.Spot{
		paySpot("claim", 2500, 6, 5),
		packSpot("over", 30000, 30000, 1, 40, 0),
		packSpot("heavy", 30000, 30000, routeHeavy+1, 1, 0),
		packSpot("grey", 30000, 30000, 1, 1, 0),
	}
	for k := range walks {
		spots = append(spots, paySpot("low"+string(rune('0'+k)), 3000+int32(k)*300, 6, 5))
	}
	s := payBot(t, barren, spots...)
	buf := &bytes.Buffer{}
	s.log = slog.New(slog.NewTextHandler(buf, nil))
	here, ok := s.walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("off the navigation")
	}
	lo, _, _ := s.fitBand()
	verdict := func(i int, pass ...int) farRoute {
		c := farRoute{from: here.At, at: Point{X: spots[i].Center.X, Y: 2000, Z: here.At.Z}, level: s.routeLevel(lo), routed: true}
		for _, j := range pass {
			c.passed = append(c.passed, routeHit{i: j})
		}
		return c
	}
	s.visit.far = map[int]farRoute{fallClaim: verdict(fallClaim, fallOver)}
	for k, w := range walks {
		switch i := fallLow + k; w {
		case walkRisky:
			s.visit.far[i] = verdict(i, fallOver)
		case walkCrowded:
			s.visit.far[i] = verdict(i, fallHeavy)
		case walkUnrouted:
			c := verdict(i)
			c.routed = false
			s.visit.far[i] = c
		default:
			s.visit.far[i] = verdict(i, fallGrey)
		}
	}
	return s, buf
}

// pastBudget asks claim kind of fallClaim with the budget of risky walks spent.
func pastBudget(s *Spots, kind string) (routeClaim, bool) {
	f := &s.visit.route
	f.now, f.refused = at(0), routeRefuseMax
	s.registry().ClaimN([]int{fallClaim}, 1)
	return s.routeTake(routeClaim{i: fallClaim, at: s.visit.far[fallClaim].at, kind: kind}, 1, false)
}

// TestRouteDemandPastBudgetTakesASafeLower holds what a risky demand claim past the budget
// gives way to: the first of claimLower's next spots, four at most, that pays and whose walk
// reads neither risky nor crowded. Without one, and for any other claim, it goes on as before.
func TestRouteDemandPastBudgetTakesASafeLower(t *testing.T) {
	for _, tt := range []struct {
		name   string
		kind   string
		walks  []walkOf
		barren bool
		full   int // another bot fills this spot
		moved  int // this spot is moved past the other lower ones
		want   int // the spot claimed
	}{
		{name: "the first that pays", kind: "demand", walks: []walkOf{walkSafe, walkSafe}, want: fallLow},
		{name: "in claimLower's order", kind: "demand", walks: []walkOf{walkSafe, walkSafe}, moved: fallLow, want: fallLow + 1},
		{name: "past a walk with no route", kind: "demand", walks: []walkOf{walkUnrouted, walkSafe}, want: fallLow + 1},
		{name: "past a risky and a crowded walk", kind: "demand", walks: []walkOf{walkRisky, walkCrowded, walkSafe}, want: fallLow + 2},
		{name: "the fourth asked", kind: "demand", walks: []walkOf{walkRisky, walkRisky, walkRisky, walkSafe}, want: fallLow + 3},
		{name: "no fifth ask", kind: "demand", walks: []walkOf{walkRisky, walkRisky, walkRisky, walkRisky, walkSafe}, want: fallClaim},
		{name: "a full spot costs no ask", kind: "demand", walks: []walkOf{walkRisky, walkRisky, walkRisky, walkRisky, walkSafe}, full: fallLow, want: fallLow + 4},
		{name: "none pays", kind: "demand", walks: []walkOf{walkSafe}, barren: true, want: fallClaim},
		{name: "a pick keeps its claim", kind: "pick", walks: []walkOf{walkSafe}, want: fallClaim},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, buf := fallRig(t, tt.barren, tt.walks...)
			if tt.moved != 0 {
				s.registry().Spots()[tt.moved].Center.X = 3900
			}
			if tt.full != 0 {
				fill(s.registry().ClaimN, tt.full)
			}
			before := heldPlaces(s)
			got, ok := pastBudget(s, tt.kind)
			if !ok || got.i != tt.want {
				t.Fatalf("takes %d, %v, want %d:\n%s", got.i, ok, tt.want, buf)
			}
			if held := heldPlaces(s); held != before+1 {
				t.Errorf("registry holds %d places, want %d:\n%s", held, before+1, buf)
			}
			if tt.want == fallClaim {
				if got := lineOf(buf, "claim"); !slices.Equal(got, []string{"kept: out of refusals"}) {
					t.Errorf("lines of claim = %q:\n%s", got, buf)
				}
				return
			}
			maker := s.spotAt(tt.want).Maker
			if got.kind != "lower" || got.at != s.visit.far[tt.want].at {
				t.Errorf("claim %+v, want a lower one at %v", got, s.visit.far[tt.want].at)
			}
			if c, l := lineOf(buf, "claim"), lineOf(buf, maker); !slices.Equal(c, []string{routeForLower}) || !slices.Equal(l, []string{routeSafeLower}) {
				t.Errorf("lines = claim %q, %s %q:\n%s", c, maker, l, buf)
			}
			if !slices.Equal(s.visit.way, []int{fallGrey}) {
				t.Errorf("way %v, want the taken walk's", s.visit.way)
			}
			if s.registry().Held(fallClaim) != 0 || !s.visit.avoid.Held(fallClaim, at(time.Second)) {
				t.Errorf("claim held %d, avoided %v", s.registry().Held(fallClaim), s.visit.avoid.Held(fallClaim, at(time.Second)))
			}
		})
	}
}

// TestRouteDemandPastBudgetKeepsTheHeld holds that a bot with a spot that fits it, of its
// level or under it, keeps it rather than walk a risky demand claim past the budget, and that
// one with a spot that fails it takes a safe lower one.
func TestRouteDemandPastBudgetKeepsTheHeld(t *testing.T) {
	for _, tt := range []struct {
		name string
		held int // the held spot: low1, over, or low1 made of the bot's level
		own  bool
		fits bool
	}{
		{"a held lower spot that fits", fallLow + 1, false, true},
		{"a held spot of its level that fits", fallLow + 1, true, true},
		{"the held spot outlevels the bot", fallOver, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, buf := fallRig(t, false, walkSafe, walkSafe)
			if tt.own {
				s.registry().Spots()[tt.held] = paySpot("own", 3300, 14, 5)
			}
			s.registry().ClaimN([]int{tt.held}, 1)
			s.visit.idx, s.visit.held, s.visit.weight = tt.held, true, 1
			got, ok := pastBudget(s, "demand")
			if !tt.fits {
				if !ok || got.i != fallLow {
					t.Fatalf("takes %d, %v, want the lower spot:\n%s", got.i, ok, buf)
				}
				return
			}
			if ok {
				t.Fatalf("takes %d, want the held spot kept:\n%s", got.i, buf)
			}
			if got := lineOf(buf, "claim"); !slices.Equal(got, []string{routeForHeld}) {
				t.Errorf("lines of claim = %q:\n%s", got, buf)
			}
			if n := heldPlaces(s); n != 1 || s.registry().Held(tt.held) != 1 {
				t.Errorf("registry holds %d places, %d at the held spot", n, s.registry().Held(tt.held))
			}
			if s.visit.retryAt != at(0).Add(spotRetry) || !s.visit.avoid.Held(fallClaim, at(time.Second)) {
				t.Errorf("retry at %v, avoided %v", s.visit.retryAt, s.visit.avoid.Held(fallClaim, at(time.Second)))
			}
		})
	}
}

// TestRouteDemandFallbackIsHeldAsLower holds the pick: after three refused demand claims the
// fourth gives way to a lower spot the demand does not rank, held as claimLower's, with no want
// claimed for it.
func TestRouteDemandFallbackIsHeldAsLower(t *testing.T) {
	// claim and low0 to low2 are the demand spots, all past over; low3 is the safe one.
	s, buf := fallRig(t, false, walkRisky, walkRisky, walkRisky, walkSafe)
	demand := []int{fallClaim, fallLow, fallLow + 1, fallLow + 2}
	const safe = fallLow + 3
	s.Hooks().DemandCands = func(_ walk.NavPoint, now time.Time) (low []Cand) {
		for _, i := range demand {
			if !s.visit.avoid.Held(i, now) {
				low = append(low, Cand{I: i, At: s.visit.far[i].at, Line: 2000, D: 2000})
			}
		}
		return low
	}
	wants := 0
	s.Hooks().ClaimWantsAt = func(int, bool, time.Time) bool { wants++; return true }
	// A bot on a lower trip's tiers keeps to them, as claimLower's claim leaves them.
	s.visit.tiered = true
	s.pickSpot(at(0))
	if !s.visit.tiered {
		t.Errorf("the trip's tiers are dropped:\n%s", buf)
	}
	f := s.Farm()
	if !f.Held || f.Spot != safe || !s.visit.lower || s.visit.demand || wants != 0 {
		t.Errorf("farms %+v, lower %v, demand %v, %d wants claimed, want the lower spot %d:\n%s", f, s.visit.lower, s.visit.demand, wants, safe, buf)
	}
	if held := heldPlaces(s); held != 1 {
		t.Errorf("registry holds %d places:\n%s", held, buf)
	}
	if got := strings.Count(buf.String(), "answer=refused "); got+strings.Count(buf.String(), "answer=refused\n") != routeRefuseMax {
		t.Errorf("%d refusals before it:\n%s", got, buf)
	}
}

// pastCrowdBudget asks claim kind of fallClaim, whose walk passes the packs of pass, with the
// budget of crowded walks spent.
func pastCrowdBudget(s *Spots, kind string, pass ...int) (routeClaim, bool) {
	c := s.visit.far[fallClaim]
	c.passed = nil
	for _, i := range pass {
		c.passed = append(c.passed, routeHit{i: i})
	}
	s.visit.far[fallClaim] = c
	f := &s.visit.route
	f.now, f.crowded = at(0), routeRefuseMax
	s.registry().ClaimN([]int{fallClaim}, 1)
	return s.routeTake(routeClaim{i: fallClaim, at: c.at, kind: kind}, 1, false)
}

// TestRouteCrowdedDemandPastBudget holds what a crowded demand claim past the budget gives way
// to (#1703): where its walk passes a spot near counts, the held spot or a safe lower one, as a
// risky claim does; where only packs far under the bot crowd it, and for any other claim or with
// nothing to take, it is walked as before. The bot is level 20, so the heavy pack, of level 1,
// is not one near counts.
func TestRouteCrowdedDemandPastBudget(t *testing.T) {
	for _, tt := range []struct {
		name  string
		kind  string
		near  bool // the walk passes a pack of the bot's level besides the heavy one
		walk  walkOf
		held  bool
		want  int // the claim the pick goes on with, -1 for none
		lines []string
	}{
		{"past a pack of its level takes a lower spot", "demand", true, walkSafe, false, fallLow, []string{routeForLower + " crowded"}},
		{"past a pack of its level keeps the held spot", "demand", true, walkSafe, true, -1, []string{routeForHeld + " crowded"}},
		{"crowded by packs far under it alone is walked", "demand", false, walkSafe, false, fallClaim, []string{"kept: out of refusals crowded"}},
		{"with a held spot it is walked too", "demand", false, walkSafe, true, fallClaim, []string{"kept: out of refusals crowded"}},
		{"with no safe lower spot it is walked", "demand", true, walkCrowded, false, fallClaim, []string{"kept: out of refusals crowded"}},
		{"a pick keeps its claim", "pick", true, walkSafe, false, fallClaim, []string{"kept: out of refusals crowded"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, buf := fallRig(t, false, tt.walk, walkSafe)
			if tt.walk == walkCrowded {
				s.visit.far[fallLow+1] = s.visit.far[fallLow]
			}
			s.w.Self.Level = 20
			lo, _, _ := s.fitBand()
			for i, c := range s.visit.far {
				c.level = s.routeLevel(lo)
				s.visit.far[i] = c
			}
			pass := []int{fallHeavy}
			if tt.near {
				s.registry().Spots()[fallOver] = packSpot("own", 30000, 30000, 1, 20, 0)
				pass = append(pass, fallOver)
			}
			if tt.held {
				s.registry().ClaimN([]int{fallLow + 1}, 1)
				s.visit.idx, s.visit.held, s.visit.weight = fallLow+1, true, 1
			}
			got, ok := pastCrowdBudget(s, tt.kind, pass...)
			if ok != (tt.want >= 0) || ok && got.i != tt.want {
				t.Fatalf("takes %d, %v, want %d:\n%s", got.i, ok, tt.want, buf)
			}
			if got := lineOf(buf, "claim"); !slices.Equal(got, tt.lines) {
				t.Errorf("lines of claim = %q, want %q:\n%s", got, tt.lines, buf)
			}
			places := 1
			if tt.held && tt.want >= 0 {
				places = 2
			}
			if held := heldPlaces(s); held != places {
				t.Errorf("registry holds %d places, want %d:\n%s", held, places, buf)
			}
		})
	}
}

// TestRouteCrowdedDemandFallbackEndsThePick holds the pick: after three refused crowded demand
// claims the fourth gives way to a lower spot, and no run that yields the crowd takes one of
// them after all.
func TestRouteCrowdedDemandFallbackEndsThePick(t *testing.T) {
	s, buf := fallRig(t, false, walkCrowded, walkCrowded, walkCrowded, walkSafe)
	demand := []int{fallClaim, fallLow, fallLow + 1, fallLow + 2}
	s.visit.far[fallClaim] = s.visit.far[fallLow]
	const safe = fallLow + 3
	s.Hooks().DemandCands = func(_ walk.NavPoint, now time.Time) (low []Cand) {
		for _, i := range demand {
			if !s.visit.avoid.Held(i, now) {
				low = append(low, Cand{I: i, At: s.visit.far[i].at, Line: 2000, D: 2000})
			}
		}
		return low
	}
	s.pickSpot(at(0))
	f := s.Farm()
	if !f.Held || f.Spot != safe || heldPlaces(s) != 1 {
		t.Errorf("farms %+v, %d places, want the lower spot %d:\n%s", f, heldPlaces(s), safe, buf)
	}
	if got := strings.Count(buf.String(), "crowded=true answer=refused\n"); got != routeRefuseMax {
		t.Errorf("%d crowded refusals before it:\n%s", got, buf)
	}
	if got := strings.Count(buf.String(), "yielded"); got != 0 {
		t.Errorf("%d claims yielded:\n%s", got, buf)
	}
}

// TestRoutePastBudgetSorts holds what stays apart between the two budgets: a risky demand
// claim gives way though its walk passes no spot near counts, and a crowded claim is not
// given back for the spare of a risky refusal (routeSpare).
func TestRoutePastBudgetSorts(t *testing.T) {
	t.Run("a risky walk needs no pack of its level", func(t *testing.T) {
		s, buf := fallRig(t, false, walkSafe)
		s.w.Self.Level = 20
		lo, _, _ := s.fitBand()
		for i, c := range s.visit.far {
			c.level = s.routeLevel(lo)
			s.visit.far[i] = c
		}
		// Risky for the death it taught, not for its level.
		s.visit.far[fallClaim].passed[0].i = fallHeavy
		s.visit.hazard.Set(fallHeavy, at(time.Hour))
		got, ok := pastBudget(s, "demand")
		if !ok || got.i != fallLow || !strings.Contains(buf.String(), " near=0 ") {
			t.Fatalf("takes %d, %v, want the lower spot past a walk with near=0:\n%s", got.i, ok, buf)
		}
	})
	t.Run("a crowded pick keeps its claim before a spare", func(t *testing.T) {
		s, buf := fallRig(t, false, walkSafe)
		s.visit.route.spare = routeClaim{i: fallLow, kind: "pick", walk: s.visit.far[fallLow]}
		s.visit.route.spared = true
		got, ok := pastCrowdBudget(s, "pick", fallHeavy)
		if !ok || got.i != fallClaim || !slices.Equal(lineOf(buf, "claim"), []string{"kept: out of refusals crowded"}) {
			t.Fatalf("takes %d, %v, want the claim:\n%s", got.i, ok, buf)
		}
	})
}
