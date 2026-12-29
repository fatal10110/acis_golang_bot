package spots

import (
	"bytes"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The spare rig's spots: the candidates c0 to c3, then over, which outlevels the bot, then
// the fillers, which are only passed.
const (
	spareOver   = routeRefuseMax + 1
	spareFiller = spareOver + 1
	spareSpots  = spareFiller + 8
)

// spareRig is a bot of level 20 over four candidates claimed in order (each farther than the
// one before), with a kept verdict for each that passes over and passes[k]-1 fillers: every
// walk reads risky, and passes[k] spots are on the walk to c<k>.
func spareRig(t *testing.T, passes ...int) (*Spots, *bytes.Buffer) {
	t.Helper()
	spots := make([]datapack.Spot, spareSpots)
	for i := range spots {
		switch {
		case i < spareOver:
			spots[i] = farmSpot(fmt.Sprintf("c%d", i), 2500+int32(i)*600, 18, 22)
		default:
			// Far off and of no level the bot farms: a spot of a walk, not a candidate.
			spots[i] = packSpot(fmt.Sprintf("way%d", i), 30000, 30000, 1, 3, 0)
		}
	}
	spots[spareOver] = packSpot("over", 30000, 30000, 1, 40, 0)
	s := claimer(t, splitNav(t), botclient.NewSpotRegistry(spots, 1), 20)
	buf := &bytes.Buffer{}
	s.log = slog.New(slog.NewTextHandler(buf, nil))
	here, ok := s.walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("off the navigation")
	}
	lo, _, _ := s.fitBand()
	s.visit.far = map[int]farRoute{}
	for k, n := range passes {
		c := farRoute{from: here.At, at: Point{X: spots[k].Center.X, Y: 2000, Z: here.At.Z}, level: s.routeLevel(lo), routed: true}
		c.passed = []routeHit{{i: spareOver}}
		for j := range n - 1 {
			c.passed = append(c.passed, routeHit{i: spareFiller + j})
		}
		s.visit.far[k] = c
	}
	return s, buf
}

// heldPlaces is the places the registry holds over all its spots.
func heldPlaces(s *Spots) (n int) {
	for i := range s.registry().Spots() {
		n += s.registry().Held(i)
	}
	return n
}

// TestRouteOutOfRefusalsTakesTheFewestPassed holds the claim past the budget of risky walks:
// of the walks the pick asked about it takes the one that passes the fewest spots, the fourth
// on a tie, and the first asked among the refused that pass as few.
func TestRouteOutOfRefusalsTakesTheFewestPassed(t *testing.T) {
	for _, tt := range []struct {
		name   string
		passes []int
		want   int
	}{
		{"a refused walk passes fewer", []int{3, 1, 2, 4}, 1},
		{"the first asked is the fewest", []int{1, 2, 3, 4}, 0},
		{"two refused pass as few", []int{2, 2, 3, 4}, 0},
		{"a tie keeps the fourth", []int{3, 2, 4, 2}, 3},
		{"the fourth passes the fewest", []int{3, 2, 4, 1}, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, buf := spareRig(t, tt.passes...)
			s.pickSpot(at(0))
			f := s.Farm()
			if !f.Held || f.Spot != tt.want {
				t.Fatalf("farms %+v, want c%d:\n%s", f, tt.want, buf)
			}
			if held := heldPlaces(s); held != 1 || s.registry().Held(tt.want) != 1 {
				t.Errorf("registry holds %d places, %d at c%d, want the one claim:\n%s", held, s.registry().Held(tt.want), tt.want, buf)
			}
			if want := s.visit.far[tt.want].at; f.At != want {
				t.Errorf("walks to %v, want %v", f.At, want)
			}
			var way []int
			for _, h := range s.visit.far[tt.want].passed {
				way = append(way, h.i)
			}
			if !slices.Equal(s.visit.way, way) {
				t.Errorf("way %v, want the kept walk's %v", s.visit.way, way)
			}
			for k := range tt.passes {
				if avoided := s.visit.avoid.Held(k, at(time.Second)); avoided == (k == tt.want) {
					t.Errorf("c%d avoided = %v:\n%s", k, avoided, buf)
				}
			}
			maker := fmt.Sprintf("c%d", tt.want)
			switch got := lineOf(buf, maker); {
			case tt.want == 3 && !slices.Equal(got, []string{"kept: out of refusals"}):
				t.Errorf("lines of %s = %q:\n%s", maker, got, buf)
			case tt.want != 3 && !slices.Equal(got, []string{"refused", routeShorter}):
				t.Errorf("lines of %s = %q:\n%s", maker, got, buf)
			case tt.want != 3 && !slices.Equal(lineOf(buf, "c3"), []string{routeLonger}):
				t.Errorf("lines of c3 = %q:\n%s", lineOf(buf, "c3"), buf)
			}
		})
	}
}

// fill has other bots take places of spot i as take claims them, until it takes no more.
func fill(take func([]int, int) (int, bool), i int) {
	for {
		if _, ok := take([]int{i}, 1); !ok {
			return
		}
	}
}

// TestRouteSpareClaimedPastCap holds that a spare the pick took past its cap (every
// candidate at its cap, or a party's weight over it) is taken back the same way.
func TestRouteSpareClaimedPastCap(t *testing.T) {
	for _, tt := range []struct {
		name string
		// full fills every candidate to its cap; party makes the bot a leader of one
		// member, whose two places no candidate's cap of one takes.
		full, party bool
		places      int // held by the registry after the pick
		atSpare     int // of them at c1
	}{
		{name: "every candidate at its cap", full: true, places: spareOver + 1, atSpare: 2},
		{name: "a party's weight over the cap", party: true, places: 2, atSpare: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, buf := spareRig(t, 3, 1, 2, 4)
			if tt.party {
				asLeader(s, 20)
			}
			if tt.full {
				for i := range spareOver {
					fill(s.registry().ClaimN, i)
				}
			}
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != 1 {
				t.Fatalf("farms %+v, want c1:\n%s", f, buf)
			}
			if held := heldPlaces(s); held != tt.places || s.registry().Held(1) != tt.atSpare {
				t.Errorf("registry holds %d places, %d at c1, want %d and %d:\n%s", held, s.registry().Held(1), tt.places, tt.atSpare, buf)
			}
		})
	}
}

// TestRouteSpareIsOfThisPick holds that a pick takes no spare of the one before.
func TestRouteSpareIsOfThisPick(t *testing.T) {
	s, buf := spareRig(t, 3, 2, 4, 5)
	// Left by another pick: a spot passed by fewer than any asked now.
	s.visit.route.spare, s.visit.route.spared = routeClaim{i: spareFiller, kind: "pick"}, true
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 1 {
		t.Errorf("farms %+v, want c1:\n%s", f, buf)
	}
}

// How far the other bots have filled the spare in TestRouteSpare.
const (
	toCap = iota + 1
	toLimit
)

// TestRouteSpare holds what stops the spare from being taken: a claim of another path than
// the pick's, and a spare another bot has filled meanwhile, to its cap for one claimed
// under it and to its limit for one claimed past it.
func TestRouteSpare(t *testing.T) {
	for _, tt := range []struct {
		name, kind string
		over       bool // the spare was claimed past its cap
		full       int  // the other bots fill the spare: toCap, toLimit
		want       int
	}{
		{name: "a pick takes it", kind: "pick", want: 1},
		{name: "a demand claim takes it", kind: "demand", want: 1},
		{name: "a lower claim keeps its own", kind: "lower", want: 3},
		{name: "another bot filled it", kind: "pick", full: toCap, want: 3},
		{name: "claimed past its cap, filled to it", kind: "pick", over: true, full: toCap, want: 1},
		{name: "claimed past its cap, filled to its limit", kind: "pick", over: true, full: toLimit, want: 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, buf := spareRig(t, 3, 1, 2, 4)
			f := &s.visit.route
			f.now, f.refused = at(0), routeRefuseMax
			f.spare, f.spared = routeClaim{i: 1, kind: "pick", over: tt.over, walk: s.visit.far[1], passes: 1}, true
			reg := s.registry()
			reg.ClaimN([]int{3}, 1)
			switch tt.full {
			case toCap:
				fill(reg.ClaimN, 1)
			case toLimit:
				fill(reg.ClaimOverN, 1)
			}
			before := reg.Held(1)
			got, ok := s.routeTake(routeClaim{i: 3, kind: tt.kind}, 1, false)
			if !ok || got.i != tt.want {
				t.Fatalf("takes %d, %v, want %d:\n%s", got.i, ok, tt.want, buf)
			}
			if tt.want == 3 && (reg.Held(3) != 1 || reg.Held(1) != before) {
				t.Errorf("holds %d at c3 and %d at c1, want 1 and %d", reg.Held(3), reg.Held(1), before)
			}
		})
	}
}

// TestRouteSpareDemandClaim holds that a spare taken as a demand claim is held as one: the
// lower spot, at its own point, with its wants claimed, in the place of the claim given back.
func TestRouteSpareDemandClaim(t *testing.T) {
	s, buf := spareRig(t, 3, 1, 2, 4)
	low := s.registry().Spots()
	low[1].MinLevel, low[1].MaxLevel = 5, 9
	lowAt := Point{X: low[1].Center.X, Y: 2000, Z: s.visit.far[1].at.Z + 8}
	var lower []bool
	s.Hooks().DemandCands = func(_ walk.NavPoint, now time.Time) []Cand {
		if s.visit.avoid.Held(1, now) {
			return nil
		}
		return []Cand{{I: 1, At: lowAt}}
	}
	s.Hooks().ClaimWantsAt = func(_ int, l bool, _ time.Time) bool {
		lower = append(lower, l)
		return true
	}
	s.pickSpot(at(0))
	f := s.Farm()
	if !f.Held || f.Spot != 1 || f.At != lowAt || !s.visit.lower || !s.visit.demand || !slices.Equal(lower, []bool{true}) {
		t.Errorf("farms %+v, lower %v, demand %v, wants %v, want the lower spot c1 at %v:\n%s",
			f, s.visit.lower, s.visit.demand, lower, lowAt, buf)
	}
}
