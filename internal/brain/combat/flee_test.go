package combat

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// TestFlee: the run away.
func TestFlee(t *testing.T) {
	now := at(time.Second)
	t.Run("away from the attacker, FleeDistance off", func(t *testing.T) {
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{})
		a := r.c.Flee(mobID, now)
		fleesFrom(t, a)
		from := r.w.Self.Position(now)
		if d := math.Sqrt(float64(horizontal2(from, r.walker.Dest()))); d < 200 || d > 401 {
			t.Errorf("flee point %v away, want about FleeDistance", d)
		}
	})
	t.Run("the servitor's stop goes first", func(t *testing.T) {
		stop := botclient.Action{}
		stop.SetKind(botclient.ActServitorStop)
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{ServitorStop: func(time.Time) (Action, bool) { return stop, true }})
		if a := r.c.Flee(mobID, now); a.Kind() != botclient.ActServitorStop {
			t.Errorf("= %v, want the servitor's stop", a.Kind())
		}
	})
	t.Run("seated: the stand-up", func(t *testing.T) {
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{})
		r.w.Self.Sitting = true
		if a := r.c.Flee(mobID, now); a.Kind() != botclient.ActSitStand {
			t.Errorf("= %v, want the stand-up", a.Kind())
		}
	})
	t.Run("Ultimate Defense: no move", func(t *testing.T) {
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{})
		r.w.Buffs = botclient.Buffs{botclient.SkillUltimateDefense: time.Time{}}
		if a := r.c.Flee(mobID, now); a.Kind() != botclient.ActHold {
			t.Errorf("= %v, want nothing", a.Kind())
		}
	})
	t.Run("the kit's Flee skill first, on the bot", func(t *testing.T) {
		const dash = int32(1004)
		r := fighting(t, 10, botclient.ClassKit{Flee: dash}, Hooks{})
		r.know(dash)
		r.w.Target = selfID
		a := r.c.Flee(mobID, now)
		if a.Kind() != botclient.ActCast || a.Skill() != dash {
			t.Errorf("= %v skill %d, want the Flee skill", a.Kind(), a.Skill())
		}
	})
	t.Run("a point is kept for fleeKeep, then picked afresh", func(t *testing.T) {
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{})
		r.c.Flee(mobID, now)
		picked := r.c.fleeing.to
		if picked == (Point{}) {
			t.Fatal("no flee point kept")
		}
		// A point a fresh pick would not give: kept shows as this very point.
		kept := scenePoint(openGround, 0, 8)
		if kept == picked {
			t.Fatal("the test's point is the picked one")
		}
		r.c.fleeing.to, r.c.fleeing.at = kept, now
		r.c.Flee(mobID, now.Add(fleeKeep))
		if r.c.fleeing.to != kept {
			t.Errorf("point %v at fleeKeep, want %v kept", r.c.fleeing.to, kept)
		}
		if !r.c.fleeing.at.Equal(now.Add(fleeKeep)) {
			t.Errorf("the run's decision time is %v, want it noted", r.c.fleeing.at)
		}
		r.c.fleeing.to, r.c.fleeing.at = kept, now
		r.c.Flee(mobID, now.Add(fleeKeep+time.Millisecond))
		if r.c.fleeing.to == kept {
			t.Error("the point is kept past fleeKeep")
		}
		// Another attacker: a fresh point at once.
		r.c.fleeing.to, r.c.fleeing.at = kept, now
		r.mob(mob2ID, scenePoint(openGround, -6, 0))
		r.c.Flee(mob2ID, now)
		if r.c.fleeing.to == kept || r.c.fleeing.from != mob2ID {
			t.Errorf("run %+v after another attacker, want a fresh point away from it", r.c.fleeing)
		}
	})
	t.Run("a run that arrived picks a fresh point at once", func(t *testing.T) {
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{})
		here := r.w.Self.Position(now)
		r.c.fleeing = fleeRun{from: mobID, to: here, at: now}
		a := r.c.Flee(mobID, now.Add(time.Second))
		fleesFrom(t, a)
		if r.c.fleeing.to == here {
			t.Error("the point the bot stands on is kept")
		}
	})
	t.Run("a karma line skips a heading, unless all do", func(t *testing.T) {
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{})
		from := r.w.Self.Position(now)
		plain := r.c.fleePoint(mobID, now)
		first := true
		r.c.hooks.KarmaLine = func(_, to Point) bool {
			if first && to == plain {
				first = false
				return true
			}
			return false
		}
		if got := r.c.fleePoint(mobID, now); got == plain || got == from {
			t.Errorf("point %v, want another heading than %v", got, plain)
		}
		r.c.hooks.KarmaLine = func(_, _ Point) bool { return true }
		if got := r.c.fleePoint(mobID, now); got != plain {
			t.Errorf("point %v with every heading in the margin, want %v", got, plain)
		}
	})
	t.Run("an attacker out of sight: some direction", func(t *testing.T) {
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{})
		if got := r.c.fleePoint(0, now); got == r.w.Self.Position(now) {
			t.Error("no flee point from an unseen attacker")
		}
	})
}

// TestSteps: the short steps, with geodata and without.
func TestSteps(t *testing.T) {
	now := at(time.Second)
	t.Run("without geodata the first angle goes", func(t *testing.T) {
		r := newRig(t, nil, Point{X: 10}, nil, travelMap(), Hooks{})
		a := r.c.CheckedStep(100, now, 0, math.Pi)
		if a.Kind() != botclient.ActMove {
			t.Fatalf("= %v, want a step", a.Kind())
		}
		if p := mustDecode(t, a); p == nil {
			t.Fatal("no packet")
		}
		if a := r.c.TurnAround(0, now); a.Kind() != botclient.ActMove {
			t.Errorf("turn = %v, want a step", a.Kind())
		}
	})
	t.Run("moveOK refuses every heading: nowhere, and disengage stays put", func(t *testing.T) {
		r := newRig(t, nil, Point{X: 10}, nil, travelMap(), Hooks{MoveOK: func(_, _ Point, _ time.Time) bool { return false }})
		if a := r.c.TurnAround(0, now); a.Kind() != botclient.ActHold {
			t.Errorf("turn = %v, want nothing", a.Kind())
		}
		a := r.c.disengage(now)
		if a.Kind() != botclient.ActMove {
			t.Fatalf("disengage = %v, want a move where the bot stands", a.Kind())
		}
	})
	t.Run("on geodata a step holds both ways and ends dry", func(t *testing.T) {
		n := testNav(t)
		r := newRig(t, n, scenePoint(openGround, 0, 0), nil, travelMap(), Hooks{})
		a := r.c.CheckedStep(40, now, 0)
		if a.Kind() != botclient.ActMove {
			t.Fatalf("= %v, want a step on open ground", a.Kind())
		}
		// A step into the U's wall holds nowhere.
		r = newRig(t, n, scenePoint(geotest.UBehind, 0, 0), nil, travelMap(), Hooks{})
		if a := r.c.CheckedStep(300, now, math.Pi); a.Kind() != botclient.ActHold {
			t.Errorf("a step through the wall = %v, want nothing", a.Kind())
		}
	})
	t.Run("a side step goes across the line to the target, or stays", func(t *testing.T) {
		r := newRig(t, nil, Point{}, nil, travelMap(), Hooks{})
		r.mob(mobID, Point{X: 100})
		a := r.c.sideStep(mobID, now)
		if a.Kind() != botclient.ActMove {
			t.Fatalf("= %v, want a step", a.Kind())
		}
		if m, ok := mustDecode(t, a).(botwire.ClientMoveBackwardToLocation); !ok || m.To.X != m.Origin.X && horizontal2(Point{X: m.To.X, Y: m.To.Y}, Point{X: m.Origin.X, Y: m.Origin.Y}) != sideStepDist*sideStepDist {
			t.Errorf("frame %#v, want a step of sideStepDist", mustDecode(t, a))
		}
	})
}
