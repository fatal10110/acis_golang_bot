package combat

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// wetRig is a rig on the lake navigation with the bot on the shore at from, a
// swimmer of speed 50.
func wetRig(t *testing.T, from Point) *rig {
	t.Helper()
	r := newRig(t, testNavLake(t), from, &botclient.Persona{BlacklistFor: time.Minute, BlacklistAfter: 3}, travelMap(), Hooks{})
	r.build = kitWith(botclient.ClassKit{})
	r.w.Self.SwimSpeed = 50
	return r
}

// TestFightWetChase: the server chases an attacked target as it moves; one that
// stepped into the lake would pull the bot in past its breath (#884), so the
// fight walks to a dry stand point instead, and a target still on dry ground is
// chased on.
func TestFightWetChase(t *testing.T) {
	shore := Point{X: 3500, Y: 500}
	now := at(100 * time.Millisecond)
	chase := func(t *testing.T, mob Point) *rig {
		r := wetRig(t, shore)
		r.mob(mobID, mob)
		r.w.Target = mobID
		r.send(attackAction(mobID, shore, false), t0)
		r.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Origin: shore, Dest: Point{X: 3680, Y: 500}}, t0)
		if !r.w.Self.Moving(now) {
			t.Fatal("the bot is not moving, want it chasing")
		}
		return r
	}
	t.Run("a target in the lake: a dry stand point, the move stays", func(t *testing.T) {
		r := chase(t, Point{X: 5010, Y: 500})
		a := r.c.Fight(mobID, now)
		if a.Kind() != botclient.ActMove {
			t.Fatalf("= %v, want the walk to a dry stand point", a.Kind())
		}
		if m, ok := mustDecode(t, a).(botwire.ClientMoveBackwardToLocation); !ok || int(m.To.X) >= lake.X1 {
			t.Errorf("frame %#v, want a move that stays short of the lake at %d", mustDecode(t, a), lake.X1)
		}
		if r.c.progressAt.Equal(now) {
			t.Error("progress noted while the chase is cut")
		}
	})
	t.Run("a target on dry ground is chased on", func(t *testing.T) {
		r := chase(t, Point{X: 3700, Y: 500})
		if a := r.c.Fight(mobID, now); a.Kind() != botclient.ActHold {
			t.Errorf("= %v, want nothing", a.Kind())
		}
		if !r.c.progressAt.Equal(now) {
			t.Errorf("progress at %v, want the chase noted at %v", r.c.progressAt, now)
		}
	})
}

// TestStepEndsDry: a short step never ends in water (a bot left standing in
// water drowns), so the angle into the lake is skipped for the next one, or
// the step goes nowhere.
func TestStepEndsDry(t *testing.T) {
	now := at(time.Second)
	edge := Point{X: 4950, Y: 500}
	r := wetRig(t, edge)
	a := r.c.CheckedStep(100, now, 0, math.Pi)
	if a.Kind() != botclient.ActMove {
		t.Fatalf("= %v, want the step away from the lake", a.Kind())
	}
	if m, ok := mustDecode(t, a).(botwire.ClientMoveBackwardToLocation); !ok || m.To.X >= edge.X {
		t.Errorf("frame %#v, want a step west", mustDecode(t, a))
	}
	if a := r.c.CheckedStep(100, now, 0); a.Kind() != botclient.ActHold {
		t.Errorf("a step into the lake = %v, want nothing", a.Kind())
	}
}
