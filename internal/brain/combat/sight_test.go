package combat

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// TestCastSight checks the cast after a 181 refusal (can't see target, #545;
// the present TestCastSight): a cast the server refused for sight walks before
// it is cast again: to a stand point the bot's geodata sees the target from
// within the cast's range, or, where it sees the target from where it stands
// though the server did not, to a melee stand point with the straight line
// open. With no geodata, a target that moved, the bot held in place by
// Ultimate Defense, or the server taking a cast at the target meanwhile, the
// cast goes out again from where the bot stands and the refusal is forgotten.
func TestCastSight(t *testing.T) {
	// inU is inside the U's west mouth, 208 from behindBase past the U's base: in
	// cast range, out of sight. open and openFar stand on open ground 240 apart,
	// in sight of each other.
	inU, behindBase := scenePoint(geotest.UInside, 5, 0), scenePoint(geotest.UBehind, -12, 0)
	open, openFar := scenePoint(geotest.UBehind, 0, 0), scenePoint(geotest.UBehind, 15, 0)
	tests := []struct {
		name     string
		geodata  bool
		self, at Point
		// between runs between the refusal and the next cast.
		between func(r *rig, now time.Time)
		// wantWalk: the next cast walks first; wantReach bounds the stand point's
		// 3D distance from the target, wantLine asks the straight line to it open
		// (a melee stand point), else the sight.
		wantWalk  bool
		wantReach float64
		wantLine  bool
	}{
		{name: "behind a wall: walks into sight", geodata: true, self: inU, at: behindBase, wantWalk: true, wantReach: 400 - standMargin},
		{name: "in sight of the geodata, not the server's: walks up to melee", geodata: true, self: open, at: openFar, wantWalk: true, wantReach: meleeStand, wantLine: true},
		{name: "no geodata: casts again", self: inU, at: behindBase},
		{
			name: "the target moved off: casts again", geodata: true, self: inU, at: behindBase,
			between: func(r *rig, now time.Time) { r.mob(mobID, scenePoint(geotest.UBehind, 12, 0)) },
		},
		{
			name: "held by Ultimate Defense: casts again", geodata: true, self: inU, at: behindBase,
			between: func(r *rig, now time.Time) {
				r.w.Buffs = botclient.Buffs{botclient.SkillUltimateDefense: {}}
			},
		},
		{
			name: "the server took a cast at it: casts again", geodata: true, self: inU, at: behindBase,
			between: func(r *rig, now time.Time) { r.c.Seen(ownCast(shortNuke, mobID, 0)) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var n *botclient.Nav
			if tt.geodata {
				n = testNav(t)
			}
			r := newRig(t, n, tt.self, nil, travelMap(), Hooks{})
			r.mob(mobID, tt.at)
			r.w.Target = mobID
			r.know(shortNuke)
			now := at(time.Second)
			cast := r.c.CastOn(mobID, shortNuke, true, now)
			if cast.Kind() != botclient.ActCast {
				t.Fatalf("first cast = %v, want the cast", cast.Kind())
			}
			r.send(cast, now)
			now = now.Add(time.Second)
			r.c.CastAnswered()
			r.c.SightRefused(now)
			if tt.between != nil {
				tt.between(r, now)
			}
			now = now.Add(time.Second)
			a := r.c.CastOn(mobID, shortNuke, true, now)
			if !tt.wantWalk {
				if a.Kind() != botclient.ActCast {
					t.Fatalf("next cast = %v, want the cast again", a.Kind())
				}
				if r.c.unseen.id != 0 {
					t.Errorf("the refusal is not forgotten: %+v", r.c.unseen)
				}
				return
			}
			if a.Kind() != botclient.ActMove || !a.Walk() {
				t.Fatalf("next cast = %v walk %v (%s), want a walker move", a.Kind(), a.Walk(), r.walker.Failed())
			}
			stand, mob := r.c.unseen.stand, r.w.Objects[mobID].Position(now)
			if d := dist3(stand, mob); d > tt.wantReach {
				t.Errorf("stand point %+v is %.0f from the target, want within %.0f", stand, d, tt.wantReach)
			}
			if tt.wantLine && !r.walker.LineOpen(stand, mob) || !tt.wantLine && !r.walker.SightOpen(stand, mob, defaultTargetHeight) {
				t.Errorf("stand point %+v does not see the target as asked", stand)
			}
		})
	}
}

// TestSightRefusedOfASelfCast: a cast at the bot itself is never refused for
// sight, and a refusal with no cast in flight is no record.
func TestSightRefusedOfASelfCast(t *testing.T) {
	r := newRig(t, nil, Point{}, nil, travelMap(), Hooks{})
	r.know(plainSkill)
	r.send(castAction(plainSkill, selfID, false, false), t0)
	r.c.SightRefused(t0)
	if r.c.unseen.id != 0 {
		t.Error("a cast at the bot was refused for sight")
	}
}

func dist3(a, b Point) float64 {
	dz := float64(a.Z - b.Z)
	return math.Sqrt(float64(horizontal2(a, b)) + dz*dz)
}
