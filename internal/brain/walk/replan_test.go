package walk

import (
	"errors"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/door"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// doorScene is the walled room of TestWalkerDoorGoal, its one door (41) open or closed, a
// rig standing outside it and a point inside.
func doorScene(t testing.TB, opened bool) (b *rig, doors *botclient.DoorTable, from, dest Point) {
	t.Helper()
	ter := &geotest.Terrain{}
	ter.Raise(850, 850, 880, 850, geotest.Wall).Raise(850, 880, 880, 880, geotest.Wall).Raise(880, 850, 880, 880, geotest.Wall).
		Raise(850, 850, 850, 862, geotest.Wall).Raise(850, 867, 850, 880, geotest.Wall)
	n, err := buildTestNav(ter, navWindow(2, 3, 3, 3))
	if err != nil {
		t.Fatal(err)
	}
	// Built open: the table closes a door that starts closed in the engine itself.
	table, err := door.NewTable([]*door.Template{roomDoorAt(41, 850, 863, 866, opened)})
	if err != nil {
		t.Fatal(err)
	}
	n.Doors = botclient.NewDoorTable(n.Engine, table, discardLog())
	from = scenePoint(geotest.Point{CellX: 600, CellY: 865, Z: geotest.Ground}, 0, 0)
	dest = scenePoint(geotest.Point{CellX: 865, CellY: 865, Z: geotest.Ground}, 0, 0)
	b, _, _ = newRig(t, n, from)
	return b, n.Doors, from, dest
}

// TestWalkTakesTheRouteAsked holds that the walk after HierRoute takes its answer, route or
// error, with no search of its own, and reads a door toggled between the two.
func TestWalkTakesTheRouteAsked(t *testing.T) {
	for _, tt := range []struct {
		name string
		// open is the door at the ask, atWalk at the walk.
		open, atWalk bool
		searches     int
	}{
		{"a route", true, true, 1},
		{"a closed door", false, false, 1},
		{"the door opened in between", false, true, 2},
		{"the door closed in between", true, false, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, doors, from, dest := doorScene(t, tt.open)
			b.walk.Size()
			_, err := b.walk.HierRoute(toLoc(from), toLoc(dest))
			if tt.open != (err == nil) || !tt.open && !errors.Is(err, nav.ErrDoor) {
				t.Fatalf("ask with the door open=%v: %v", tt.open, err)
			}
			doors.Set(41, !tt.atWalk)
			a, st := walkStep(t, b, dest, t0)
			switch {
			case tt.atWalk && (st != Walking || a.Kind() != ActMove):
				t.Errorf("status %v kind %v (%s), want a move", st, a.Kind(), b.walk.reason)
			case !tt.atWalk && (st != Unreachable || b.walk.reason != reasonDoor):
				t.Errorf("status %v (%s), want unreachable for the door", st, b.walk.reason)
			}
			if got := b.walk.Searches(); got != tt.searches {
				t.Errorf("searches %d, want %d", got, tt.searches)
			}
		})
	}
}

// TestHierRouteSearchesAgain holds what makes HierRoute search again: another end, or any
// planner setting a search reads. A planner with avoided columns or an area neither takes
// the kept answer nor replaces it.
func TestHierRouteSearchesAgain(t *testing.T) {
	for _, tt := range []struct {
		name string
		set  func(w *Walker, from, to *location.Location)
		// after is the searches of two asks with set, after one without and before one more
		// without.
		asks, last int
	}{
		{"the same ask", func(*Walker, *location.Location, *location.Location) {}, 0, 0},
		{"a height on the same floor", func(_ *Walker, from, _ *location.Location) { from.Z += 8 }, 0, 0},
		{"another start", func(_ *Walker, from, _ *location.Location) { from.X += 16 }, 1, 1},
		{"another end", func(_ *Walker, _, to *location.Location) { to.Y += 16 }, 1, 1},
		{"another step length", func(w *Walker, _, _ *location.Location) { w.plan.Lmax += 1 }, 1, 1},
		{"another collision height", func(w *Walker, _, _ *location.Location) { w.plan.CollisionHeight += 1 }, 1, 1},
		{"another segment cap", func(w *Walker, _, _ *location.Location) { w.plan.MaxSegment = movingSegment }, 1, 1},
		{"avoided columns", func(w *Walker, from, to *location.Location) { w.plan.Avoid.AddLine(*from, *to) }, 2, 0},
		{"an area", func(w *Walker, _, _ *location.Location) { w.plan.Avoid.Area = func(int, int) bool { return false } }, 2, 0},
		{"an end off the geodata", func(_ *Walker, _, to *location.Location) { to.X, to.Y = 1<<30, 1<<30 }, 2, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, _, from, dest := doorScene(t, true)
			w := b.walk.Size()
			plain := w.plan
			f, to := toLoc(from), toLoc(dest)
			ask := func(f, to location.Location) { _, _ = w.HierRoute(f, to) }
			if _, err := w.HierRoute(f, to); err != nil {
				t.Fatal(err)
			}
			f2, to2 := f, to
			tt.set(w, &f2, &to2)
			ask(f2, to2)
			ask(f2, to2)
			if got := w.Searches() - 1; got != tt.asks {
				t.Errorf("searches of the changed asks %d, want %d", got, tt.asks)
			}
			w.plan = plain
			w.plan.Avoid.Clear()
			ask(f, to)
			if got := w.Searches() - 1 - tt.asks; got != tt.last {
				t.Errorf("searches of the first ask again %d, want %d", got, tt.last)
			}
		})
	}
}

// BenchmarkClaimThenWalk is a claim's route question and the plan of the walk that follows
// it, the walk taking the route asked and, as before #1613, searching it again.
func BenchmarkClaimThenWalk(b *testing.B) {
	for _, door := range []struct {
		name string
		open bool
	}{{"routed", true}, {"door closed", false}} {
		for _, walk := range []struct {
			name string
			anew bool
		}{{"taken", false}, {"searched again", true}} {
			b.Run(door.name+"/"+walk.name, func(b *testing.B) {
				r, _, from, dest := doorScene(b, door.open)
				w := r.walk.Size()
				to, _ := w.plan.Locate(toLoc(dest))
				at := location.Location{X: int(dest.X), Y: int(dest.Y), Z: int(to.Z)}
				b.ResetTimer()
				for b.Loop() {
					w.last = lastRoute{}
					w.reset(dest, 0, Place)
					w.Size()
					_, _ = w.HierRoute(toLoc(from), at)
					if walk.anew {
						w.last = lastRoute{}
					}
					w.planRoute(from, t0)
				}
				if want := 1.0; !walk.anew && float64(w.Searches())/float64(b.N) != want {
					b.Fatalf("searches %d in %d, want one each", w.Searches(), b.N)
				}
			})
		}
	}
}
