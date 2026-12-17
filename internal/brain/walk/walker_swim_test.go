package walk

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// swimLake cuts the open ground of row 0 across X 5000..6000, inside its
// second cluster, its floor at height 0 inside the band: the ground east of
// it has no abstract node.
var swimLake = nav.WaterBox{X1: 5000, Y1: -100, X2: 6000, Y2: 5000, MinZ: -50, MaxZ: 50}

// TestWalkerSwims walks across the lake, into it after a leader, and out of
// it: the hierarchy keeps out of water and holds no ground in it, so the
// walker takes the swimming cell planner's route, each segment passing its
// checks, the wet ones timed at the swim speed, with no desync and no
// blocked stop. Without a swim speed the far shore is unreachable, and so
// is a place in the lake for any walk but a follower's: no move is sent.
func TestWalkerSwims(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	shore, lake, far := Point{X: 3500, Y: 500}, Point{X: 5500, Y: 500}, Point{X: 6500, Y: 500}
	for _, tc := range []struct {
		name        string
		start, dest Point
		purpose     Purpose
		swim        int32
		arrive      bool
	}{
		{"across the lake", shore, far, Place, 50, true},
		{"into the lake after a leader", shore, lake, Follow, 50, true},
		{"out of the lake", lake, shore, Place, 50, true},
		{"across without a swim speed", shore, far, Place, 0, false},
		{"a place in the lake", shore, lake, Place, 50, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, reg := newRig(t, n, tc.start)
			b.world.Self.SwimSpeed = tc.swim
			if !tc.arrive {
				// The bot would drown in the lake, or cannot swim at all.
				if a, st := b.walk.GoTo(tc.dest, 0, tc.purpose, t0); st != Unreachable || a.Kind() == ActMove {
					t.Fatalf("status %v kind %v (%s), want unreachable and no move", st, a.Kind(), b.walk.reason)
				}
				return
			}
			now, prev, swum := t0, Point{}, false
			var segs int
			for i := 0; ; i++ {
				if i > 60 {
					t.Fatal("no arrival after 60 decisions")
				}
				a, st := b.walk.GoTo(tc.dest, 0, tc.purpose, now)
				if a.Kind() != ActHold {
					if ok, err := b.send(a, now); !ok || err != nil {
						t.Fatalf("send %v: sent %v, %v", a.Kind(), ok, err)
					}
				}
				if st == Arrived {
					break
				}
				if st != Walking || a.Kind() != ActMove {
					t.Fatalf("decision %d: status %v kind %v (%s), want a move", i, st, a.Kind(), b.walk.reason)
				}
				origin, to := moveOrigin(a.Payload()), moveTarget(a.Payload())
				if !b.walk.SegmentOK(origin, to) {
					t.Fatalf("segment %d %+v -> %+v fails the walker's checks", segs, origin, to)
				}
				segs++
				ans := segAnswer(origin, to)
				b.handle([]Event{ans}, now)
				run := b.world.Self.Arrival().Sub(now)
				if t0, t1, ok := n.Water.Span(toLoc(origin), toLoc(to)); ok && t1 > t0 {
					swum = true
					if dry := runFor(origin, to) - positionTick; run <= dry {
						t.Errorf("segment %d in water takes %v, want longer than the %v it runs dry", segs, run, dry)
					}
				}
				now, prev = now.Add(run+positionTick+time.Millisecond), to
			}
			if !swum {
				t.Error("the walk never swam")
			}
			if horizontal2(prev, tc.dest) > walkSlop*walkSlop {
				t.Errorf("ended at %+v, want %+v", prev, tc.dest)
			}
			if s := reg.Collect(now); s.NavBlocked+s.NavDesync != 0 {
				t.Errorf("blocked %d desync %d, want none", s.NavBlocked, s.NavDesync)
			}
		})
	}
}
