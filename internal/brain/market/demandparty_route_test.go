package market

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// crowdSpot is a spot of one aggressive monster of level 30 at x, none the leader fits.
func crowdSpot(k int, x, z int32) datapack.Spot {
	sp := spotOf(fmt.Sprintf("crowd%d", k), x, 90, 90, 3)
	sp.Center.Y = 2000
	sp.Territory = &datapack.Territory{
		MinZ: z - 100, MaxZ: z + 100,
		Nodes: []datapack.Point{{X: x - 100, Y: 1900}, {X: x + 100, Y: 1900}, {X: x + 100, Y: 2100}, {X: x - 100, Y: 2100}},
	}
	sp.Area = 200 * 200
	sp.Aggressive, sp.AggroLevel, sp.AggroRange = 1, 30, 1000
	return sp
}

// stand moves the leader of r to (1000, 2000), off the navigation's edge, and returns where
// it stands.
func stand(t *testing.T, r *rig) walk.NavPoint {
	t.Helper()
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 1000, Y: 2000}, Fast: true}, t0)
	here, ok := r.m.locate(t0)
	if !ok {
		t.Fatal("the leader is off walkable ground")
	}
	return here
}

// TestHuntSpotRefusedForItsWalk: a demand party's leader does not claim a hunt spot whose
// walk the route question refuses (six spots of its level on the way): it gives its claim
// back and says so once, however often it looks while the spot is avoided and after.
func TestHuntSpotRefusedForItsWalk(t *testing.T) {
	for _, tt := range []struct {
		crowd  int
		claims bool
	}{{5, true}, {6, false}} {
		t.Run(fmt.Sprint(tt.crowd, " on the way"), func(t *testing.T) {
			// The walk from the leader to the hunt spot 3,500 east, the crowd in its middle.
			low := spotOf("low", 4500, 22, 24, 9)
			low.Center.Y = 2000
			probe, _, _ := leaderRig(t, "low", low)
			z := stand(t, probe).At.Z
			list := []datapack.Spot{low}
			for k := range tt.crowd {
				list = append(list, crowdSpot(k, 2400+int32(k)*120, z))
			}
			r, _, _ := leaderRig(t, "low", list...)
			here := stand(t, r)
			var logged strings.Builder
			r.m.d.Log = newLogger(&logged)
			r.m.d.Spots = spots.New(spots.Deps{
				World: r.w, Persona: r.p, Cfg: r.cfg, Walker: r.m.d.Walker, Log: newLogger(&logged),
				Build: func() facts.Build { return facts.Build{} },
			})
			if got := r.m.ClaimHuntSpot(&here, at(time.Second)); got != tt.claims {
				t.Fatalf("claimed %v, want %v:\n%s", got, tt.claims, logged.String())
			}
			if tt.claims {
				return
			}
			for _, now := range []time.Time{at(2 * spotRetry), at(20 * spotRetry)} {
				if r.m.ClaimHuntSpot(&here, now) {
					t.Fatalf("claimed at %v:\n%s", now, logged.String())
				}
			}
			if got := r.cfg.Spots.Held(0); got != 0 {
				t.Errorf("%d places held at the refused spot", got)
			}
			if got := strings.Count(logged.String(), "hunt spot refused"); got != 1 {
				t.Errorf("logged %d refusals, want 1:\n%s", got, logged.String())
			}
			if want := `why="` + huntRisky + `"`; !strings.Contains(logged.String(), want) {
				t.Errorf("log = %s, want %s", logged.String(), want)
			}
		})
	}
}

// TestHuntSpotRefusedPickFallsToTheBand: in the leader's pick, a hunt spot refused for its
// walk leaves the leader at a spot of its band, and the later looks, which read the avoided
// spot as none, log nothing more.
func TestHuntSpotRefusedPickFallsToTheBand(t *testing.T) {
	low := spotOf("low", 4500, 22, 24, 9)
	low.Center.Y = 2000
	band := spotOf("band", 1000, 32, 35, 9)
	band.Center.Y = 6500
	probe, _, _ := leaderRig(t, "low", band, low)
	z := stand(t, probe).At.Z
	list := []datapack.Spot{band, low}
	for k := range 6 {
		list = append(list, crowdSpot(k, 2400+int32(k)*120, z))
	}
	r, _, _ := leaderRig(t, "low", list...)
	stand(t, r)
	var logged strings.Builder
	r.m.d.Log = newLogger(&logged)
	s := spots.New(spots.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Walker: r.m.d.Walker, Log: newLogger(&logged),
		Build: func() facts.Build { return facts.Build{} },
		Hooks: spots.Hooks{ClaimHuntSpot: r.m.ClaimHuntSpot, HuntMoves: r.m.HuntMoves},
	})
	r.m.d.Spots = s
	for _, now := range []time.Time{at(time.Second), at(2 * spotRetry), at(4 * spotRetry)} {
		s.Rule(now)
		if f := s.Farm(); !f.Held || f.Spot != 0 {
			t.Fatalf("farms %+v at %v, want the band's spot:\n%s", f, now, logged.String())
		}
	}
	if got := r.cfg.Spots.Held(1); got != 0 {
		t.Errorf("%d places held at the refused spot", got)
	}
	if got := strings.Count(logged.String(), "hunt spot refused"); got != 1 {
		t.Errorf("logged %d refusals, want 1:\n%s", got, logged.String())
	}
	if got := strings.Count(logged.String(), "kind=hunt"); got != 1 {
		t.Errorf("asked the walk %d times while the spot is avoided, want 1:\n%s", got, logged.String())
	}
}
