package spots

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// packBefore is the pack of newRouteRig: on the straight walk to the near spot, outleveling
// the bot.
func packBefore(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 10, 40, z) }

// refusedNear is a route rig whose bot picked once, was refused the near spot, claimed the far
// one and gave it up again, at a time the near spot's avoid is over: the verdict on the near
// spot is kept and reads risky.
func refusedNear(t *testing.T, extra ...datapack.Spot) (*routeRig, time.Time) {
	t.Helper()
	rig := newRouteRig(t, packBefore, extra...)
	rig.s.pickSpot(at(0))
	if f := rig.s.Farm(); !f.Held || f.Spot != 1 || rig.count("maker=near kind=pick") != 1 || rig.count("answer=refused") != 1 {
		t.Fatalf("farms %+v, want the far spot after the near one is refused\n%s", f, rig.buf)
	}
	rig.s.Leave()
	rig.buf.Reset()
	return rig, at(routeAvoid + time.Second)
}

// TestRouteKnownRiskyAskedLast holds #1577 point 4: a spot whose kept verdict reads the walk
// risky is not asked while the pick has another to claim, and is asked as before once the
// verdict no longer holds or its risk has passed.
func TestRouteKnownRiskyAskedLast(t *testing.T) {
	for _, tt := range []struct {
		name string
		// change alters what the bot knows of the near spot before the second pick.
		change func(s *Spots)
		// asked is set when the second pick asks the near spot again.
		asked bool
	}{
		{name: "the verdict holds: not asked"},
		{name: "planned too far from here: asked", asked: true, change: func(s *Spots) {
			c := s.visit.far[0]
			c.from.X -= farReuse + 100
			s.visit.far[0] = c
		}},
		{name: "another level: asked", asked: true, change: func(s *Spots) { s.w.Self.Level++ }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rig, now := refusedNear(t)
			if tt.change != nil {
				tt.change(rig.s)
			}
			rig.s.pickSpot(now)
			if f := rig.s.Farm(); !f.Held || f.Spot != 1 {
				t.Fatalf("farms %+v, want the far spot\n%s", f, rig.buf)
			}
			if got := rig.count("maker=near ") > 0; got != tt.asked {
				t.Errorf("near asked %v, want %v:\n%s", got, tt.asked, rig.buf)
			}
		})
	}
}

// TestRouteRiskPassedAskedInOrder holds that the order reads the risk of a kept verdict again:
// a lesson of a death on the way that is over leaves the spot its place.
func TestRouteRiskPassedAskedInOrder(t *testing.T) {
	// A pack of the bot's level, one monster: no risk but by the lesson.
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 2000, 1, 20, z) })
	s := rig.s
	s.visit.hazard = kit.Holds[int]{2: at(time.Minute)}
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 1 || rig.count("answer=refused") != 1 {
		t.Fatalf("farms %+v, want the far spot after the near one is refused\n%s", f, rig.buf)
	}
	s.Leave()
	rig.buf.Reset()
	// The far spot's verdict is gone: it can go ahead of the near one by nothing but the order.
	delete(s.visit.far, 1)
	s.pickSpot(at(routeAvoid + time.Second))
	if f := s.Farm(); !f.Held || f.Spot != 0 || rig.count("maker=near ") != 1 || rig.count("answer=kept") != 1 {
		t.Errorf("farms %+v, want the near spot kept\n%s", f, rig.buf)
	}
}

// TestRouteKnownRiskyIsStillTheBotsSpot holds that asking last takes no spot away: with no
// other to claim, the spot known risky is asked, and the refusal yields.
func TestRouteKnownRiskyIsStillTheBotsSpot(t *testing.T) {
	rig, now := refusedNear(t)
	rig.s.visit.avoid.Set(1, at(time.Hour))
	rig.s.pickSpot(now)
	if f := rig.s.Farm(); !f.Held || f.Spot != 0 {
		t.Fatalf("farms %+v, want the near spot\n%s", f, rig.buf)
	}
	if rig.count("answer=refused") != 1 || rig.count("answer=yielded") != 1 || rig.count("no spot") != 0 {
		t.Errorf("want one refusal and one yield:\n%s", rig.buf)
	}
}

// TestRouteKnownRiskyAfterBeyondReach holds that a spot known risky within MaxTravel is asked
// after the others beyond it too.
func TestRouteKnownRiskyAfterBeyondReach(t *testing.T) {
	rig, now := refusedNear(t)
	// The near spot is 3,500 off, the far one 4,500.
	rig.s.p.Spots.MaxTravel = 4000
	rig.s.pickSpot(now)
	if f := rig.s.Farm(); !f.Held || f.Spot != 1 || rig.count("maker=near ") != 0 {
		t.Errorf("farms %+v, want the far spot with the near one not asked:\n%s", f, rig.buf)
	}
}

// TestRouteKnownRiskyKeepReachFirst holds the order among the spots known risky: the ones
// within MaxTravel before those beyond it, as before, also where one within reach is shared and
// one beyond is empty.
func TestRouteKnownRiskyKeepReachFirst(t *testing.T) {
	// Behind the pack as the near spot is, past MaxTravel.
	rig := newRouteRig(t, packBefore, farmSpot("behind", 5500, 18, 22))
	s := rig.s
	s.p.Spots.MaxTravel = 4000
	reg := botclient.NewSpotRegistry(s.registry().Spots(), 2)
	s.cfg.Spots = reg
	s.visit.avoid.Set(1, at(24*time.Hour))
	s.pickSpot(at(0))
	s.Leave()
	// Another bot holds a place of the near spot.
	if _, ok := reg.ClaimN([]int{0}, 1); !ok {
		t.Fatal("no room at the near spot")
	}
	rig.buf.Reset()
	s.pickSpot(at(routeAvoid + time.Second))
	if f := s.Farm(); !f.Held || f.Spot != 0 {
		t.Errorf("farms %+v, want the near spot yielded first:\n%s", f, rig.buf)
	}
}

// TestRouteKnownRiskyLastInOverflow holds that the claim past a cap sees the order too: of two
// full spots as full, the one not known risky.
func TestRouteKnownRiskyLastInOverflow(t *testing.T) {
	rig, now := refusedNear(t)
	reg := rig.s.registry()
	for _, i := range []int{0, 1} {
		for range 10 {
			if _, ok := reg.ClaimN([]int{i}, 1); !ok {
				break
			}
		}
	}
	rig.s.pickSpot(now)
	if f := rig.s.Farm(); !f.Held || f.Spot != 1 || rig.count("maker=near ") != 0 {
		t.Errorf("farms %+v, want a share of the far spot with the near one not asked:\n%s", f, rig.buf)
	}
}

// TestRouteKnownRiskyBehindACrowd holds that a spot known risky is asked after a crowded one,
// and that the crowd still yields first: the bot takes the crowded walk, not the risky.
func TestRouteKnownRiskyBehindACrowd(t *testing.T) {
	s, buf := crowdRig(t, func(z int32) []datapack.Spot {
		// near is east, past a pack that outlevels; far north, past routeCrowd spots.
		spots := []datapack.Spot{spotXY("near", 4500, 2000), spotXY("far", 1000, 6500), packSpot("pack", 2750, 2000, 10, 40, z)}
		for _, sp := range crowd(z, routeCrowd, 20) {
			sp.Territory = square(800, 1200, 3300+int32(len(spots))*100, 3700+int32(len(spots))*100)
			sp.Territory.MinZ, sp.Territory.MaxZ = z-100, z+100
			sp.Maker = "north-" + sp.Maker
			spots = append(spots, sp)
		}
		return spots
	})
	want := []string{"refused crowded", "yielded crowded"}
	// The first pick knows nothing of the walks, the second has the verdicts of the first.
	for k, farFirst := range []bool{false, true} {
		buf.Reset()
		s.pickSpot(at(time.Duration(k) * (routeAvoid + time.Second)))
		if f := s.Farm(); !f.Held || f.Spot != 1 {
			t.Fatalf("pick %d farms %+v, want the crowded spot\n%s", k, f, buf)
		}
		if got := lineOf(buf, "far"); !slices.Equal(got, want) {
			t.Errorf("pick %d: far answered %q, want %q\n%s", k, got, want, buf)
		}
		if got := strings.Index(buf.String(), "maker=far ") < strings.Index(buf.String(), "maker=near "); got != farFirst {
			t.Errorf("pick %d: far asked first %v, want %v:\n%s", k, got, farFirst, buf)
		}
		s.Leave()
		clear(s.visit.avoid)
		clear(s.visit.route.avoided)
		clear(s.visit.route.crowds)
	}
}
