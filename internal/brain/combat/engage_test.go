package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestEngageWalkOnStandPoints checks the fight's approach on the synthetic nav
// (the present TestFightOnStandPoints): an attack or a cast goes out only while
// the straight line to the target is open, else the bot walks through the
// walker to a stand point, and a target with none the bot reaches is
// blacklisted.
func TestEngageWalkOnStandPoints(t *testing.T) {
	n := testNav(t)
	tests := []struct {
		name      string
		self, mob Point
		cast      bool
		wantWalk  bool
		// wantReach is how far from the mob the walk's stand point may lie (a
		// melee one also has the straight line to it open).
		wantReach   int32
		wantBlocked bool
	}{
		{name: "melee, line open: attack", self: scenePoint(geotest.UBehind, 0, 0), mob: scenePoint(geotest.UBehind, 10, 0)},
		{
			name: "melee behind the U's base: walk to a stand point", self: scenePoint(geotest.UInside, 0, 0),
			mob: scenePoint(geotest.UBehind, 0, 0), wantWalk: true, wantReach: meleeStand,
		},
		{name: "cast, line open: cast", self: scenePoint(geotest.UBehind, 0, 0), mob: scenePoint(geotest.UBehind, 20, 0), cast: true},
		{
			name: "cast behind the U's base, out of sight: walk to a stand point in sight", self: scenePoint(geotest.UInside, 0, 0),
			mob: scenePoint(geotest.UBehind, 0, 0), cast: true, wantWalk: true, wantReach: rangedReach,
		},
		{
			name: "mob inside the walled pocket: blacklisted", self: scenePoint(geotest.PocketOutside, 0, 0),
			mob: scenePoint(geotest.PocketInside, 0, 0), wantWalk: false, wantBlocked: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, n, tt.self, nil, travelMap(), Hooks{})
			r.mob(mobID, tt.mob)
			r.w.Target = mobID
			reach := r.c.AttackReach()
			if tt.cast {
				r.know(shortNuke)
				reach, _ = r.c.CastReach(shortNuke)
			}
			now := at(time.Second)
			a, walks := r.c.EngageWalk(mobID, reach, now)
			if want := tt.wantWalk || tt.wantBlocked; walks != want {
				t.Fatalf("EngageWalk holds the bot = %v (%s), want %v", walks, r.walker.Failed(), want)
			}
			if tt.wantWalk {
				if a.Kind() != botclient.ActMove || !a.Walk() {
					t.Fatalf("EngageWalk = kind %v walk %v (status %v %q, stand %+v dest %+v), want a walker move", a.Kind(), a.Walk(), r.walker.Status(), r.walker.Failed(), r.c.EngageStand(), r.walker.Dest())
				}
				stand := r.c.EngageStand()
				if d := horizontal2(stand, tt.mob); d > int64(tt.wantReach)*int64(tt.wantReach) {
					t.Errorf("stand point %+v %d away from the mob, want within %d", stand, d, tt.wantReach)
				}
				if !tt.cast && !r.walker.LineOpen(stand, tt.mob) {
					t.Errorf("melee stand point %+v has no open line to the mob", stand)
				}
				if r.walker.Dest() != stand {
					t.Errorf("walk to %+v, want the stand point %+v", r.walker.Dest(), stand)
				}
				if r.c.EngageTarget() != mobID {
					t.Errorf("EngageTarget = %d, want the mob", r.c.EngageTarget())
				}
			}
			if blocked := r.c.Blacklisted(mobID, now); blocked != tt.wantBlocked {
				t.Errorf("blacklisted %v, want %v", blocked, tt.wantBlocked)
			}
		})
	}
}

// TestEngageWalksAgainWhenTheLineCloses has an engaged target step behind the
// U's base: the bot, standing still, walks to a new stand point, and the move
// drops the attack so it goes out again from there.
func TestEngageWalksAgainWhenTheLineCloses(t *testing.T) {
	n := testNav(t)
	r := newRig(t, n, scenePoint(geotest.UInside, 0, 0), nil, travelMap(), Hooks{})
	r.mob(mobID, scenePoint(geotest.UInside, 3, 0))
	r.w.Target = mobID
	now := at(time.Second)
	if _, walks := r.c.EngageWalk(mobID, r.c.AttackReach(), now); walks {
		t.Fatal("line open: the bot is held, want it free to attack")
	}
	var atk Action
	atk.SetKind(botclient.ActAttack)
	atk.SetObject(mobID)
	r.send(atk, now)
	if r.c.EngagedOn() != mobID || r.c.OpenedOn() != mobID {
		t.Fatalf("engaged %d opened %d after the attack, want the mob", r.c.EngagedOn(), r.c.OpenedOn())
	}
	r.mob(mobID, scenePoint(geotest.UBehind, 0, 0))
	now = now.Add(time.Second)
	a, walks := r.c.EngageWalk(mobID, r.c.AttackReach(), now)
	if !walks || a.Kind() != botclient.ActMove || !a.Walk() {
		t.Fatalf("line closed: walks %v kind %v walk %v (%s), want a walker move", walks, a.Kind(), a.Walk(), r.walker.Failed())
	}
	r.send(a, now)
	if r.c.EngagedOn() != 0 {
		t.Errorf("engaged %d after the move, want 0: the attack goes out again", r.c.EngagedOn())
	}
}

// TestEngageWalkWithoutGeodata: with no navigation the bot acts as it would,
// and while Ultimate Defense holds it no walk starts.
func TestEngageWalkWithoutGeodata(t *testing.T) {
	r := newRig(t, nil, Point{X: 0, Y: 0, Z: 0}, nil, travelMap(), Hooks{})
	r.mob(mobID, Point{X: 500})
	if _, walks := r.c.EngageWalk(mobID, r.c.AttackReach(), t0); walks {
		t.Error("with no geodata the bot is held")
	}
	n := testNav(t)
	r = newRig(t, n, scenePoint(geotest.UInside, 0, 0), nil, travelMap(), Hooks{})
	r.mob(mobID, scenePoint(geotest.UBehind, 0, 0))
	r.w.Buffs = botclient.Buffs{botclient.SkillUltimateDefense: {}}
	if _, walks := r.c.EngageWalk(mobID, r.c.AttackReach(), t0); walks {
		t.Error("under Ultimate Defense the bot walks")
	}
}

// TestReach holds the reach checks to the server's: the flat attack range and
// the 3D cast range, strictly inside, and the stand point search a reach takes.
func TestReach(t *testing.T) {
	from := Point{}
	tests := []struct {
		name  string
		r     Reach
		to    Point
		holds bool
	}{
		{"cast inside in 3D", Reach{Rng: 600}, Point{X: 400, Z: 400}, true},
		{"cast outside in 3D", Reach{Rng: 600}, Point{X: 500, Z: 400}, false},
		{"attack flat ignores Z", Reach{Rng: 500, Flat: true}, Point{X: 400, Z: 4000}, true},
		{"the range itself is out", Reach{Rng: 500, Flat: true}, Point{X: 500}, false},
		{"melee holds nothing", Reach{}, Point{X: 1}, false},
	}
	for _, tt := range tests {
		if got := tt.r.Holds(from, tt.to); got != tt.holds {
			t.Errorf("%s: Holds = %v, want %v", tt.name, got, tt.holds)
		}
	}
	if mode, rng := (Reach{Rng: 600}).Stand(); mode != nav.StandSight || rng != 600-standMargin {
		t.Errorf("Stand of 600 = %v %v, want a sight stand %d inside", mode, rng, 600-standMargin)
	}
	if mode, rng := (Reach{Rng: 120}).Stand(); mode != nav.StandLine || rng != meleeStand {
		t.Errorf("Stand of 120 = %v %v, want a melee stand %d", mode, rng, meleeStand)
	}
}

// TestCastReach: the cast range of the travel map at the level the bot knows,
// the common spell's below it for a map without the level, none for a skill
// the server casts with no approach.
func TestCastReach(t *testing.T) {
	r := newRig(t, nil, Point{}, nil, travelMap(), Hooks{})
	r.know(windStrike, touchSkill, plainSkill)
	for _, tt := range []struct {
		skill  int32
		want   Reach
		wantOK bool
	}{
		{windStrike, Reach{Rng: 600}, true},
		{touchSkill, Reach{}, true},
		{plainSkill, Reach{}, false},
		{9999, Reach{Rng: rangedReach}, true},
	} {
		if got, ok := r.c.CastReach(tt.skill); got != tt.want || ok != tt.wantOK {
			t.Errorf("CastReach(%d) = %+v %v, want %+v %v", tt.skill, got, ok, tt.want, tt.wantOK)
		}
	}
	bare := newRig(t, nil, Point{}, nil, nil, Hooks{})
	if got, ok := bare.c.CastReach(windStrike); got.Rng != rangedReach || !ok {
		t.Errorf("CastReach with no travel map = %+v %v, want the ranged reach", got, ok)
	}
	if bare.c.AttackReach() != (Reach{}) {
		t.Error("AttackReach with no travel map is not a melee attack's")
	}
}
