package spots

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The crowded walk (#1577): the bot, level 20, stands at (1000, 2000) of the split
// navigation. crowd is n spots of one aggressive monster of level aggro each, on the way
// east, none within reach of the walk's two ends.
func crowd(z int32, n, aggro int) []datapack.Spot {
	var spots []datapack.Spot
	for k := range n {
		spots = append(spots, packSpot(fmt.Sprintf("crowd%d", k), 2300+int32(k)*150, 2000, 1, aggro, z))
	}
	return spots
}

// spotXY is a spot of the bot's level at x, y.
func spotXY(name string, x, y int32) datapack.Spot {
	sp := farmSpot(name, x, 18, 22)
	sp.Center.Y = y
	return sp
}

// crowdRig is a bot over the spots make builds for its Z, its lines in the buffer.
func crowdRig(t *testing.T, make func(z int32) []datapack.Spot) (*Spots, *bytes.Buffer) {
	t.Helper()
	here, ok := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 20).walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("off the navigation")
	}
	s := claimer(t, splitNav(t), botclient.NewSpotRegistry(make(here.At.Z), 1), 20)
	buf := &bytes.Buffer{}
	s.log = slog.New(slog.NewTextHandler(buf, nil))
	return s, buf
}

// lineOf is the route lines of maker, each as "answer" or "answer crowded".
func lineOf(buf *bytes.Buffer, maker string) []string {
	var got []string
	for _, l := range strings.Split(buf.String(), "\n") {
		if !strings.Contains(l, "maker="+maker+" ") {
			continue
		}
		answer := l[strings.Index(l, "answer=")+len("answer="):]
		answer = strings.Trim(answer, `"`)
		if strings.Contains(l, "crowded=true") {
			answer += " crowded"
		}
		got = append(got, answer)
	}
	return got
}

// TestRouteCrowdedWalk holds the crowded walk: a walk past routeCrowd or more spots of the
// bot's level is refused, though no one of them reads as a risk, and the refusal yields
// when it is all there is, before any refusal of a risky walk does.
func TestRouteCrowdedWalk(t *testing.T) {
	// near is east of the bot, past the crowd; far north, clear of it.
	near, far := spotXY("near", 4500, 2000), spotXY("far", 1000, 6500)
	for _, tt := range []struct {
		name  string
		spots func(z int32) []datapack.Spot
		farms string
		lines map[string][]string
	}{
		{"one under the count is kept", func(z int32) []datapack.Spot {
			return append([]datapack.Spot{near, far}, crowd(z, routeCrowd-1, 20)...)
		}, "near", map[string][]string{"near": {"kept"}}},
		{"the count is refused", func(z int32) []datapack.Spot {
			return append([]datapack.Spot{near, far}, crowd(z, routeCrowd, 20)...)
		}, "far", map[string][]string{"near": {"refused crowded"}, "far": {"kept"}}},
		{"spots far under the bot do not count", func(z int32) []datapack.Spot {
			return append([]datapack.Spot{near, far}, crowd(z, routeCrowd, 20-routeReadBelow-1)...)
		}, "near", map[string][]string{"near": {"kept"}}},
		{"the only spot is taken", func(z int32) []datapack.Spot {
			return append([]datapack.Spot{near}, crowd(z, routeCrowd, 20)...)
		}, "near", map[string][]string{"near": {"refused crowded", "yielded crowded"}}},
		{"the crowd yields before a risk", func(z int32) []datapack.Spot {
			// hard is past a spot that outlevels the bot.
			return append([]datapack.Spot{near, spotXY("hard", 1000, 4500), packSpot("over", 1000, 3400, 3, 40, z)},
				crowd(z, routeCrowd, 20)...)
		}, "near", map[string][]string{"near": {"refused crowded", "yielded crowded"}, "hard": {"refused"}}},
		{"a risky walk past a crowd is a risky one", func(z int32) []datapack.Spot {
			return append([]datapack.Spot{near, packSpot("over", 3500, 2000, 3, 40, z)}, crowd(z, routeCrowd, 20)...)
		}, "near", map[string][]string{"near": {"refused", "yielded"}}},
		{"crowded refusals leave the risky ones their own", func(z int32) []datapack.Spot {
			// Three spots past the crowd, then a risky one, then a clean one: each
			// farther than the one before.
			return append([]datapack.Spot{
				near, spotXY("near2", 4500, 2300), spotXY("near3", 4500, 1700),
				spotXY("hard", 1000, 7400), spotXY("clean", 5000, 7000), packSpot("over", 1000, 5000, 3, 40, z),
			},
				crowd(z, routeCrowd, 20)...)
		}, "clean", map[string][]string{
			"near": {"refused crowded"}, "near2": {"refused crowded"}, "near3": {"refused crowded"},
			"hard": {"refused"}, "clean": {"kept"},
		}},
		{"a fourth crowded claim is kept", func(z int32) []datapack.Spot {
			return append([]datapack.Spot{near, spotXY("near2", 4500, 2300), spotXY("near3", 4500, 1700), spotXY("near4", 4900, 2000), far},
				crowd(z, routeCrowd, 20)...)
		}, "near4", map[string][]string{
			"near": {"refused crowded"}, "near2": {"refused crowded"}, "near3": {"refused crowded"},
			"near4": {"kept: out of refusals crowded"},
		}},
		{"a risky walk past its refusals waits for the crowd to yield", func(z int32) []datapack.Spot {
			return append(append([]datapack.Spot{near, packSpot("over", 1000, 5000, 3, 40, z)}, hardSpots()...), crowd(z, routeCrowd, 20)...)
		}, "near", map[string][]string{
			"near":  {"refused crowded", "yielded crowded"},
			"hard0": {"refused"}, "hard1": {"refused"}, "hard2": {"refused"}, "hard3": {"refused: crowd first"},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, buf := crowdRig(t, tt.spots)
			s.pickSpot(at(0))
			f := s.Farm()
			if !f.Held {
				t.Fatalf("no spot:\n%s", buf)
			}
			if got := s.spotAt(f.Spot).Maker; tt.farms != "" && got != tt.farms {
				t.Errorf("farms %s, want %s:\n%s", got, tt.farms, buf)
			}
			for maker, want := range tt.lines {
				if got := lineOf(buf, maker); strings.Join(got, ", ") != strings.Join(want, ", ") {
					t.Errorf("lines of %s = %q, want %q:\n%s", maker, got, want, buf)
				}
			}
			// One place claimed: every refused claim gave its own back.
			held := 0
			for i := range s.registry().Spots() {
				// A risky spot stays avoided where only the crowd yielded.
				if s.spotAt(i).Maker == "hard" && !s.visit.avoid.Held(i, at(time.Second)) {
					t.Errorf("the risky spot is not avoided any more:\n%s", buf)
				}
				held += s.registry().Held(i)
			}
			if held != 1 {
				t.Errorf("%d places held, want the one spot's:\n%s", held, buf)
			}
		})
	}
}

// TestRouteCrowdAvoidAndYield holds what a crowded refusal leaves: the spot is avoided for
// routeAvoid, and a later pick that has nothing else takes it, its avoid lifted.
func TestRouteCrowdAvoidAndYield(t *testing.T) {
	s, buf := crowdRig(t, func(z int32) []datapack.Spot {
		return append([]datapack.Spot{spotXY("near", 4500, 2000), spotXY("far", 1000, 6500)}, crowd(z, routeCrowd, 20)...)
	})
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 1 || !s.visit.avoid.Held(0, at(routeAvoid-time.Second)) {
		t.Fatalf("farms %+v, the crowded spot avoided %v:\n%s", f, s.visit.avoid.Held(0, at(0)), buf)
	}
	s.leaveSpot()
	s.visit.avoid.Set(1, at(time.Hour))
	s.pickSpot(at(time.Minute))
	if f := s.Farm(); !f.Held || f.Spot != 0 || s.visit.avoid.Held(0, at(time.Minute)) || len(s.visit.route.crowds) != 0 {
		t.Errorf("farms %+v, want the crowded spot, its avoid lifted:\n%s", f, buf)
	}
	// Past its time the avoid is forgotten.
	s.leaveSpot()
	s.visit.route.crowds.Set(1, at(time.Minute))
	s.pickSpot(at(2 * time.Hour))
	if _, kept := s.visit.route.crowds[1]; kept {
		t.Errorf("a crowded avoid is kept past its time: %v", s.visit.route.crowds)
	}
}

// hardSpots are one more spot than a pick refuses for a risky walk, north of a pack that
// outlevels the bot.
func hardSpots() []datapack.Spot {
	var spots []datapack.Spot
	for k := range routeRefuseMax + 1 {
		spots = append(spots, spotXY(fmt.Sprintf("hard%d", k), 1000, 7400+int32(k)*100))
	}
	return spots
}

// TestRouteCrowdAvoidYieldsBeforeARisk holds the later pick: while a crowded refusal's avoid
// lasts, a pick with nothing but risky walks besides takes the crowded spot, not the risky
// one past the pick's refusals.
func TestRouteCrowdAvoidYieldsBeforeARisk(t *testing.T) {
	s, buf := crowdRig(t, func(z int32) []datapack.Spot {
		spots := []datapack.Spot{spotXY("near", 4500, 2000), spotXY("far", 5000, 7000), packSpot("over", 1000, 5000, 3, 40, z)}
		return append(append(spots, hardSpots()...), crowd(z, routeCrowd, 20)...)
	})
	maker := func() string { return s.spotAt(s.Farm().Spot).Maker }
	for i := range s.registry().Spots() {
		if strings.HasPrefix(s.spotAt(i).Maker, "hard") {
			s.visit.avoid.Set(i, at(30*time.Second))
		}
	}
	s.pickSpot(at(0))
	if !s.Farm().Held || maker() != "far" {
		t.Fatalf("farms %+v, want far:\n%s", s.Farm(), buf)
	}
	s.visit.avoid.Set(s.Farm().Spot, at(time.Hour))
	s.leaveSpot()
	s.pickSpot(at(time.Minute))
	if !s.Farm().Held || maker() != "near" {
		t.Fatalf("farms %+v, want near:\n%s", s.Farm(), buf)
	}
	if got := lineOf(buf, "hard3"); strings.Join(got, ", ") != "refused: crowd first" {
		t.Errorf("lines of hard3 = %q:\n%s", got, buf)
	}
	for i := range s.registry().Spots() {
		if s.spotAt(i).Maker == "hard3" && s.visit.avoid.Held(i, at(time.Minute)) {
			t.Errorf("the risky spot given back for the crowd is avoided:\n%s", buf)
		}
	}
}

// TestRouteHeldBackKeepsTheHeldSpot holds a pick that gives a risky claim back for the crowd
// while the bot holds a spot it would leave (outlevelled): it keeps the spot, and looks again
// a spotRetry later, not on its next tick.
func TestRouteHeldBackKeepsTheHeldSpot(t *testing.T) {
	s, buf := crowdRig(t, func(z int32) []datapack.Spot {
		low := spotXY("low", 1000, 2300)
		low.MinLevel, low.MaxLevel = 8, 10
		spots := []datapack.Spot{low, spotXY("near", 4500, 2000), packSpot("over", 1000, 5000, 3, 40, z)}
		return append(append(spots, hardSpots()...), crowd(z, routeCrowd, 20)...)
	})
	if _, ok := s.registry().ClaimN([]int{0}, 1); !ok {
		t.Fatal("the low spot was not claimed")
	}
	s.visit.idx, s.visit.held, s.visit.weight = 0, true, 1
	if !s.repicks(at(0)) {
		t.Fatal("the bot does not pick off its outlevelled spot")
	}
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 0 || len(lineOf(buf, "hard3")) != 1 {
		t.Fatalf("farms %+v, want the held spot kept after the last risky claim was given back:\n%s", f, buf)
	}
	if s.repicks(at(spotRetry-time.Millisecond)) || !s.repicks(at(spotRetry)) {
		t.Errorf("want the next pick a spotRetry later:\n%s", buf)
	}
}

// TestRouteCrowdedGoOrderIsNoted holds that a go order past a crowd is taken, its line
// saying so.
func TestRouteCrowdedGoOrderIsNoted(t *testing.T) {
	s, buf := crowdRig(t, func(z int32) []datapack.Spot {
		return append([]datapack.Spot{spotXY("near", 4500, 2000)}, crowd(z, routeCrowd, 20)...)
	})
	if moved, err := s.GoTo("near", at(0)); err != nil || !moved {
		t.Fatalf("GoTo = %v, %v", moved, err)
	}
	if got := lineOf(buf, "near"); len(got) != 1 || got[0] != "noted crowded" {
		t.Errorf("lines = %q, want one noted and crowded:\n%s", got, buf)
	}
}

// TestRouteHuntSpotRefused holds the demand party's hunt spot (#1577): the leader's claim of
// it is refused as any other, and the pick falls to a spot of its band; with none it yields
// and hunts.
func TestRouteHuntSpotRefused(t *testing.T) {
	for _, tt := range []struct {
		name  string
		band  bool
		farms string
		lines []string
	}{
		{"a spot of the band to fall to", true, "far", []string{"refused crowded"}},
		{"none", false, "near", []string{"refused crowded", "yielded crowded"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, buf := crowdRig(t, func(z int32) []datapack.Spot {
				// The hunt's spot is over the leader's level window, as no pick of its own
				// would take it.
				hunt := spotXY("near", 4500, 2000)
				hunt.MinLevel, hunt.MaxLevel = 60, 60
				spots := append([]datapack.Spot{hunt}, crowd(z, routeCrowd, 20)...)
				if tt.band {
					spots = append(spots, spotXY("far", 1000, 6500))
				}
				return spots
			})
			asLeader(s, 20)
			s.slotOf = func() botclient.Command {
				return botclient.Command{Kind: botclient.CommandLead, Arg: "Mate", Hunt: &botclient.PartyHunt{Spot: "near"}}
			}
			s.hooks.ClaimHuntSpot = func(_ *walk.NavPoint, _ time.Time) bool {
				if s.visit.avoid.Held(0, at(0)) || s.visit.held {
					return false
				}
				i, ok := s.registry().ClaimN([]int{0}, 1)
				return ok && s.TakeHunt(i, Point{X: 4500, Y: 2000}, 1)
			}
			s.pickSpot(at(0))
			f := s.Farm()
			if !f.Held || s.spotAt(f.Spot).Maker != tt.farms {
				t.Fatalf("farms %+v, want %s:\n%s", f, tt.farms, buf)
			}
			if got := lineOf(buf, "near"); strings.Join(got, ", ") != strings.Join(tt.lines, ", ") {
				t.Errorf("lines of the hunt spot = %q, want %q:\n%s", got, tt.lines, buf)
			}
		})
	}
}
