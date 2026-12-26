package spots

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The route question (route.go, #1564). The bot is a level 20 at (1000, 2000) of the split
// navigation (open flat ground); the spots it can claim lie east of it, and a pack of
// aggressive monsters lies on the straight walk to the nearer.

const packNPC int32 = 777

// packSpot is a spot that is a pack for the walk, not a spot for the bot (its monsters are
// level 90, none the bot fits): n aggressive monsters of aggro level aggro within 1,000 of the square
// 400 wide around x, y, in the Z band z-100..z+100.
func packSpot(name string, x, y int32, n, aggro int, z int32) datapack.Spot {
	sp := farmSpot(name, x, 90, 90)
	sp.Center.Y = y
	sp.Territory = square(x-200, x+200, y-200, y+200)
	sp.Territory.MinZ, sp.Territory.MaxZ = z-100, z+100
	sp.Area = 400 * 400
	sp.Aggressive, sp.AggroLevel, sp.AggroRange = n, aggro, 1000
	sp.Mobs = []datapack.Mob{{NPCID: packNPC, Level: aggro, Count: n}}
	return sp
}

// routeRig is a bot over [near, far, pack]: a spot 3,500 east of it, one 4,500 away to the
// north-east (its walk clear of the pack), and the pack between the bot and the first.
type routeRig struct {
	s   *Spots
	buf *bytes.Buffer
	z   int32
}

func newRouteRig(t *testing.T, pack func(z int32) datapack.Spot, extra ...datapack.Spot) *routeRig {
	t.Helper()
	probe := claimer(t, splitNav(t), botclient.NewSpotRegistry(nil, 1), 20)
	here, ok := probe.walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("off the navigation")
	}
	spots := []datapack.Spot{farmSpot("near", 4500, 18, 22), farmSpot("far", 1000, 18, 22), pack(here.At.Z)}
	spots[1].Center.Y = 6500
	spots = append(spots, extra...)
	rig := &routeRig{buf: &bytes.Buffer{}, z: here.At.Z}
	rig.s = claimer(t, splitNav(t), botclient.NewSpotRegistry(spots, 1), 20)
	rig.s.log = slog.New(slog.NewTextHandler(rig.buf, nil))
	return rig
}

func (r *routeRig) count(sub string) int { return strings.Count(r.buf.String(), sub) }

// TestRouteQuestionReadsThePacksOnTheWay holds the reading: the walk to the nearer spot
// is refused for the pack it passes, and the bot claims the other; each row changes the
// pack or the walk.
func TestRouteQuestionReadsThePacksOnTheWay(t *testing.T) {
	for _, tt := range []struct {
		name string
		pack func(z int32) datapack.Spot
		// hazard is set on the pack (a death on the way taught it) and learned the pack bound
		// of a death at a spot.
		hazard, learned bool
		want            int
		answer          string
	}{
		{"a pack of its level", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 20, z) }, false, false, 1, "answer=refused"},
		{"a pack above its level", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) }, false, false, 1, "hard=true"},
		{"a pack well under its level", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 10, z) }, false, false, 0, ""},
		{"a small pack", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 2, 20, z) }, false, false, 0, ""},
		{"a pack of the other floor", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 20, z+5000) }, false, false, 0, ""},
		{"a pack out of its aggro range", func(z int32) datapack.Spot { return packSpot("pack", 2750, 3800, 10, 20, z) }, false, false, 0, ""},
		{"a pack the destination stands beside", func(z int32) datapack.Spot { return packSpot("pack", 4500, 2500, 10, 20, z) }, false, false, 0, ""},
		{"a small pack a death on the way taught", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 2, 20, z) }, true, false, 1, "answer=refused"},
		{"a small pack a death at a spot taught", func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 2, 20, z) }, false, true, 1, "answer=refused"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rig := newRouteRig(t, tt.pack)
			s := rig.s
			if tt.hazard {
				s.visit.hazard.Set(2, at(time.Hour))
			}
			if tt.learned {
				s.visit.pack = packBound{pack: 1, above: -100, until: at(time.Hour)}
			}
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != tt.want {
				t.Fatalf("farms %+v, want spot %d\n%s", f, tt.want, rig.buf)
			}
			refused := rig.count("answer=refused")
			if (tt.want == 1) != (refused == 1) || refused > 1 {
				t.Errorf("%d refusals, want %d:\n%s", refused, map[bool]int{true: 1}[tt.want == 1], rig.buf)
			}
			if tt.answer != "" && rig.count(tt.answer) != 1 {
				t.Errorf("log lacks %q once:\n%s", tt.answer, rig.buf)
			}
			// One line per claim, and a route planned once a claim, not once a candidate.
			if lines, claims := rig.count("spots: route"), 1+refused; lines != claims || len(s.visit.far) != claims {
				t.Errorf("%d lines and %d verdicts, want %d each:\n%s", lines, len(s.visit.far), claims, rig.buf)
			}
			if tt.want == 1 && !strings.Contains(rig.buf.String(), "maker=far kind=pick") {
				t.Errorf("no line for the claimed spot:\n%s", rig.buf)
			}
		})
	}
}

// TestRouteKeepsTheVerdictOfAPlan holds that a claim asks the question of the route planned
// already (the far walk's, claimFar) and plans none again: a verdict kept for the spot, from
// where the bot stands, is the answer.
func TestRouteKeepsTheVerdictOfAPlan(t *testing.T) {
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 20, z) })
	s := rig.s
	here := Point{X: 1000, Y: 2000}
	// The verdict of a walk that passes nothing, which the pack would refuse were it planned.
	s.visit.far = map[int]farRoute{0: {from: here, at: Point{X: 4500, Y: 2000}, level: 20, routed: true, safe: true}}
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 0 || rig.count("answer=kept") != 1 || rig.count("passes=0") != 1 {
		t.Errorf("farms %+v, want the near spot on the verdict kept:\n%s", f, rig.buf)
	}
}

// TestRouteRefusalYields holds that a refused route leaves the bot a spot, as the fleet bar
// does: with no other spot to claim, the one refused is taken, its line says so, and the
// bot does not wait.
func TestRouteRefusalYields(t *testing.T) {
	pack := func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 20, z) }
	rig := newRouteRig(t, pack)
	s := rig.s
	// The far spot is full: the near one is all the bot can have.
	s.visit.avoid.Set(1, at(time.Hour))
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 0 {
		t.Fatalf("farms %+v, want the near spot\n%s", f, rig.buf)
	}
	if rig.count("answer=refused") != 1 || rig.count("answer=yielded") != 1 || rig.count("no spot") != 0 {
		t.Errorf("want one refusal and one yield:\n%s", rig.buf)
	}
	if s.visit.avoid.Held(0, at(0)) {
		t.Error("the spot yielded is still avoided")
	}
	// A refusal the bot is not left without a spot after is not a yield.
	rig = newRouteRig(t, pack)
	rig.s.pickSpot(at(0))
	if rig.count("answer=yielded") != 0 {
		t.Errorf("a yield with a spot to claim:\n%s", rig.buf)
	}
	if !rig.s.visit.avoid.Held(0, at(0)) || rig.s.visit.avoid.Held(0, at(routeAvoid+time.Second)) {
		t.Error("the refused spot is not avoided for routeAvoid")
	}
}

// TestRouteRefusalsAreBounded holds that a pick refuses routeRefuseMax claims at most and
// keeps the next one.
func TestRouteRefusalsAreBounded(t *testing.T) {
	var behind []datapack.Spot
	for i := range 3 {
		behind = append(behind, farmSpot(fmt.Sprintf("behind%d", i), 4600+int32(i)*100, 18, 22))
	}
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 20, z) }, behind...)
	// The far spot is out of reach: every spot the bot can claim lies behind the pack.
	rig.s.visit.avoid.Set(1, at(time.Hour))
	rig.s.pickSpot(at(0))
	if !rig.s.Farm().Held {
		t.Fatalf("no spot:\n%s", rig.buf)
	}
	if rig.count("answer=refused") != routeRefuseMax || rig.count("out of refusals") != 1 || rig.count("answer=yielded") != 0 {
		t.Errorf("want %d refusals and the next kept:\n%s", routeRefuseMax, rig.buf)
	}
}

// TestRouteLearnsFromADeathOnTheWay holds point 3: a death to a monster of a spot the route
// passes, on the way to a spot, refuses the walks that pass it for DeathAvoid, its siblings
// among them, and no other.
func TestRouteLearnsFromADeathOnTheWay(t *testing.T) {
	for _, tt := range []struct {
		name    string
		npc     int32
		arrived bool
		// stale is set when the death NoteDeath noted is not the one that gave the spot back.
		stale  bool
		after  time.Duration
		refuse bool
	}{
		{"a death on the way", packNPC, false, false, time.Minute, true},
		{"another monster killed it", 888, false, false, time.Minute, false},
		{"a death by a player after one by the monster", packNPC, false, true, time.Minute, false},
		{"a death at the spot", packNPC, true, false, time.Minute, false},
		{"the window is over", packNPC, false, false, botclient.DefaultPersona().Spots.DeathAvoid + time.Minute, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sibling := farmSpot("sibling", 4600, 18, 22)
			// A small pack: no reading but the lesson makes it a risk.
			rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 2, 20, z) }, sibling)
			s := rig.s
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != 0 {
				t.Fatalf("farms %+v, want the near spot first\n%s", f, rig.buf)
			}
			s.visit.arrived = tt.arrived
			noted := at(time.Second)
			if tt.stale {
				noted = at(-time.Hour)
			}
			s.NoteDeath(tt.npc, noted)
			s.Died(at(time.Second))
			rig.buf.Reset()
			s.pickSpot(at(tt.after))
			f := s.Farm()
			if refused := rig.count("answer=refused"); (refused > 0) != tt.refuse {
				t.Errorf("%d refusals, want refused %v:\n%s", refused, tt.refuse, rig.buf)
			}
			if want := map[bool]int{true: 1, false: 3}[tt.refuse]; !f.Held || tt.refuse && f.Spot != want || !tt.refuse && f.Spot == 1 {
				t.Errorf("farms %+v, want %v\n%s", f, map[bool]string{true: "the far spot", false: "a spot of the pack's walk"}[tt.refuse], rig.buf)
			}
		})
	}
}

// TestRouteNotesHuntAndGoOrder holds that a demand hunt and a go order ask the question and
// write the line, and are never refused.
func TestRouteNotesHuntAndGoOrder(t *testing.T) {
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 20, z) })
	s := rig.s
	if moved, err := s.GoTo("near", at(0)); err != nil || !moved {
		t.Fatalf("GoTo = %v, %v", moved, err)
	}
	if f := s.Farm(); !f.Held || f.Spot != 0 {
		t.Fatalf("farms %+v after the go order", f)
	}
	i, _ := s.registry().ClaimN([]int{1}, 1)
	s.TakeHunt(i, Point{X: 1000, Y: 6500}, 1)
	if f := s.Farm(); !f.Held || f.Spot != 1 {
		t.Fatalf("farms %+v after the hunt", f)
	}
	for _, line := range []string{"maker=near kind=go", "maker=far kind=hunt"} {
		if rig.count(line) != 1 {
			t.Errorf("no line %q:\n%s", line, rig.buf)
		}
	}
	if rig.count("answer=noted") != 2 || rig.count("risk=pack") != 1 {
		t.Errorf("want two noted lines, the go order's naming the pack:\n%s", rig.buf)
	}
}

// TestRouteHuntIsNotRefusedByThePick holds that the spot a demand hunt took (TakeHunt) is not
// asked again, nor refused, by the pick that follows it.
func TestRouteHuntIsNotRefusedByThePick(t *testing.T) {
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 20, z) })
	s := rig.s
	i, _ := s.registry().ClaimN([]int{0}, 1)
	s.TakeHunt(i, Point{X: 4500, Y: 2000}, 1)
	if !s.routeKeeps(at(0)) {
		t.Errorf("the pick refused the hunt's spot:\n%s", rig.buf)
	}
	if f := s.Farm(); !f.Held || f.Spot != 0 || rig.count("answer=refused") != 0 || rig.count("kind=hunt") != 1 {
		t.Errorf("farms %+v, the hunt spot was asked again or refused:\n%s", f, rig.buf)
	}
}

// TestLegReach holds the Z band of a pass: a leg reaches a spot's monsters within their
// aggro range in 3D, the leg's Z range against the territory's.
func TestLegReach(t *testing.T) {
	sp := packSpot("pack", 2000, 2000, 10, 20, 1000)
	for _, tt := range []struct {
		name string
		a, b Point
		want bool
	}{
		{"in the band", Point{X: 0, Y: 2000, Z: 1000}, Point{X: 4000, Y: 2000, Z: 1000}, true},
		{"beside it, in range", Point{X: 0, Y: 3000, Z: 1000}, Point{X: 4000, Y: 3000, Z: 1000}, true},
		{"beside it, out of range", Point{X: 0, Y: 3400, Z: 1000}, Point{X: 4000, Y: 3400, Z: 1000}, false},
		{"a floor above", Point{X: 0, Y: 2000, Z: 3000}, Point{X: 4000, Y: 2000, Z: 3000}, false},
		{"a floor above, the range shrinks", Point{X: 0, Y: 2000, Z: 1700}, Point{X: 4000, Y: 2000, Z: 1700}, true},
		{"a floor above, past the shrunk range", Point{X: 0, Y: 2900, Z: 1900}, Point{X: 4000, Y: 2900, Z: 1900}, false},
		{"a ramp into the band", Point{X: 0, Y: 2000, Z: 3000}, Point{X: 4000, Y: 2000, Z: 1000}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := legReach(&sp, tt.a, tt.b); got != tt.want {
				t.Errorf("legReach = %v, want %v", got, tt.want)
			}
		})
	}
}

// BenchmarkRoutePasses is the cost of the route question's sweep (routePasses): a walk of 60
// legs over 20,000 units against 5,000 aggressive spots spread over a 100,000 square, the
// size of the shipped map's list. The route's plan (Hierarchy.Route) is the walker's own and
// is not in it.
func BenchmarkRoutePasses(b *testing.B) {
	spots := make([]datapack.Spot, 5000)
	for i := range spots {
		x, y := int32(i%71)*1400, int32(i/71)*1400
		spots[i] = packSpot(fmt.Sprintf("s%d", i), x, y, 10, 20, 0)
	}
	s := &Spots{cfg: &botclient.BrainConfig{Spots: botclient.NewSpotRegistry(spots, 1)}}
	path := make([]Point, 61)
	for i := range path {
		path[i] = Point{X: int32(i) * 330, Y: 20000 + int32(i%7)*300}
	}
	b.ReportAllocs()
	for b.Loop() {
		s.routePasses(path, -1)
	}
}
