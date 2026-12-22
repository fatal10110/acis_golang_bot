package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// arenaZones is an arena 2000 to each side of the origin, the bot at its middle.
var arenaZones = zones{arenas: []datapack.Zone{box(-2000, 2000, -2000, 2000)}}

// arenaRig is a bot in the arena with an attack speed of 333, fighting a
// karma-free player standing edge from the arena's east side, running at 100
// (docs/pvp/guards.md "Arena edge").
func arenaRig(t *testing.T, edge int32) *rig {
	t.Helper()
	r := guardRig(t, arenaZones)
	r.w.Self.PAtkSpd = 333
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Pos: Point{X: 2000 - edge}, RunSpeed: 100, Running: true, CollisionRadius: 9}, t0)
	return r
}

// swingMargin is how far from the edge the swing's length lets a 100-speed
// opponent reach it: its run speed times the swing and the slack.
func swingMargin(r *rig) int32 {
	return int32(100 * (r.w.SwingLength() + edgeSlack).Seconds())
}

// castMargin is the same for a cast with landing left.
func castMargin(landing time.Duration) int32 { return int32(100 * (landing + edgeSlack).Seconds()) }

// TestGuardArenaEdgeStop: the stop of an attack intention or a damage cast in
// flight on an arena opponent near the edge: the intention's margin is the
// swing's, the cast's its landing's, and the bot's own root on the opponent
// takes its duration off the free time. The guard's answer is a move for the
// intention and an Esc for the cast.
func TestGuardArenaEdgeStop(t *testing.T) {
	probe := arenaRig(t, 0)
	swing, cast := swingMargin(probe), castMargin(4*time.Second-100*time.Millisecond)
	if swing+50 >= cast {
		t.Fatalf("swing margin %d is no narrower than the cast's %d: the rig proves nothing", swing, cast)
	}
	tests := []struct {
		name  string
		edge  int32
		cast  bool
		root  bool
		match botclient.ActionKind
	}{
		{"an intention well inside", swing + 400, false, false, 0},
		{"an intention within the swing's margin", swing - 30, false, false, botclient.ActMove},
		{"an intention just past the swing's margin", swing + 30, false, false, 0},
		{"a cast well inside", cast + 400, true, false, 0},
		{"a cast within its landing's margin", cast - 30, true, false, botclient.ActTargetCancel},
		{"a cast past the swing's margin, within its landing's", swing + 30, true, false, botclient.ActTargetCancel},
		{"a cast under the bot's root", cast - 30, true, true, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := arenaRig(t, tt.edge)
			if tt.root {
				r.w.Skills[rootSkill] = botclient.KnownSkill{ID: rootSkill, Level: 1}
				r.feed(ownCast(rootSkill, foeID, time.Second), t0)
				r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Pos: Point{X: 2000 - tt.edge}, RunSpeed: 100, Running: true, Abnormal: rootAbnormal, CollisionRadius: 9}, at(1100*time.Millisecond))
			}
			start := at(2 * time.Second)
			if tt.cast {
				r.p.GuardSent(send(botclient.ActCast, foeID, windStrike), start)
				r.feed(ownCast(windStrike, foeID, 4*time.Second), start)
			} else {
				r.p.GuardSent(send(botclient.ActAttack, foeID, 0), start)
			}
			a, ok := r.p.GuardRule(start.Add(100 * time.Millisecond))
			if ok != (tt.match != 0) || ok && a.Kind() != tt.match {
				t.Fatalf("the guard answered %v %v, want kind %v", a.Kind(), ok, tt.match)
			}
		})
	}
}

// TestGuardPoleStop: the intention of a pole swing the bot is engaged in stops
// while a flagged bystander stands in its cone, and not without the pole, the
// bystander or the engagement.
func TestGuardPoleStop(t *testing.T) {
	tests := []struct {
		name      string
		pole      bool
		bystander bool
		engaged   bool
		stop      bool
	}{
		{"a pole swing with a bystander in the cone", true, true, true, true},
		{"no bystander", true, false, true, false},
		{"no pole", false, true, true, false},
		{"not engaged on the foe", true, true, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
			r.p.Wire()
			r.player(foeID, foeName, Point{X: 40}, 1, 0)
			if tt.pole {
				r.wield(1, poleItem, rhand)
			}
			if tt.bystander {
				r.player(thirdID, "x", Point{X: 70, Y: 5}, 1, 0)
			}
			swing := send(botclient.ActAttack, foeID, 0)
			if tt.engaged {
				r.c.AttackSent(swing, t0)
			}
			r.p.GuardSent(swing, t0)
			a, ok := r.p.GuardRule(at(100 * time.Millisecond))
			if ok != tt.stop || ok && a.Kind() != botclient.ActMove {
				t.Errorf("the guard answered %v %v, want a stop %v", a.Kind(), ok, tt.stop)
			}
		})
	}
}

// TestGuardFlagExemptions: a flag that blinks stops the fight with a karma-free
// player, but not at mutual war with the bot's war policy, not on PK mode's
// victim, not with both in an arena and not in a running battlefield.
func TestGuardFlagExemptions(t *testing.T) {
	blink := botclient.RelationChanged{ObjectID: foeID, PvPFlag: 2, AutoAttackable: true}
	war := blink
	war.Relation = mutualWar
	tests := []struct {
		name   string
		policy botclient.PvPPolicy
		zones  zones
		hooks  Hooks
		event  botclient.RelationChanged
		pk     bool
		stop   bool
	}{
		{"a blinking flag", botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{}, blink, false, true},
		{"a war enemy with war mode on", botclient.PvPPolicy{FightFlagged: true, FightWar: true}, zones{}, Hooks{}, war, false, false},
		{"a war enemy with war mode off", botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{}, war, false, true},
		{"PK mode's victim", botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{}, blink, true, false},
		{"both in an arena", botclient.PvPPolicy{FightFlagged: true}, arenaZones, Hooks{}, blink, false, false},
		{"in a running battlefield", botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{FieldHolds: func(Point, time.Time) bool { return true }}, blink, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.policy, tt.zones, tt.hooks)
			r.p.Wire()
			r.player(foeID, foeName, Point{X: 30}, 1, 0)
			r.p.GuardSent(send(botclient.ActAttack, foeID, 0), t0)
			if tt.pk {
				r.p.PkStart(foeID, t0)
			}
			r.feed(tt.event, at(time.Second))
			a, ok := r.p.GuardRule(at(time.Second))
			if ok != tt.stop || ok && a.Kind() != botclient.ActMove {
				t.Errorf("the guard answered %v %v, want a stop %v", a.Kind(), ok, tt.stop)
			}
		})
	}
}

// TestGuardEdgeWalk: the walk of an arena opponent toward the edge wakes the
// guards at the frame it crosses the swing margin (EdgeCross, GuardWake), and
// the guard's move goes then and not a frame before (docs/pvp/guards.md "Arena
// edge"). In the test arena the margin of a run speed of 124 is
// 124 x (swing + 0.5 s) off the edge; a walk from 490 off it reaches the margin
// after 1.95 s.
func TestGuardEdgeWalk(t *testing.T) {
	const (
		start    = time.Second
		crossing = start + 1950*time.Millisecond
		frame    = time.Second / botclient.FrameRate
	)
	tests := []struct {
		name string
		dest Point
		want bool
	}{
		{"a walk out of the arena", Point{Y: 2100}, true},
		{"a walk ending 300 off the edge", Point{Y: 1700}, false},
		{"a walk deeper in", Point{Y: 1000}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := guardRig(t, arenaZones)
			r.w.Self.PAtkSpd = 333
			r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Pos: Point{Y: 1510}, RunSpeed: 124, Running: true, CollisionRadius: 9}, t0)
			r.p.GuardSent(send(botclient.ActAttack, foeID, 0), t0)
			walk := botclient.MoveToLocation{ObjectID: foeID, Origin: Point{Y: 1510}, Dest: tt.dest}
			r.w.Apply(walk, at(start))
			got := r.p.GuardWake(walk, at(start))
			if got != r.p.EdgeCross(at(start)) {
				t.Errorf("GuardWake %v differs from EdgeCross %v", got, r.p.EdgeCross(at(start)))
			}
			if !tt.want {
				if !got.IsZero() {
					t.Fatalf("edge wake at %v, want none", got.Sub(t0))
				}
				return
			}
			if got.Before(at(crossing)) || got.After(at(crossing+frame)) {
				t.Fatalf("edge wake at %v, want in [%v, %v]", got.Sub(t0), crossing, crossing+frame)
			}
			if a, ok := r.p.GuardRule(got.Add(-frame)); ok {
				t.Errorf("a frame before the crossing the guard answered %v", a.Kind())
			}
			if a, ok := r.p.GuardRule(got); !ok || a.Kind() != botclient.ActMove {
				t.Errorf("at the crossing the guard answered %v %v, want its move", a.Kind(), ok)
			}
		})
	}
	// No intention, nothing to watch.
	r := guardRig(t, arenaZones)
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Pos: Point{Y: 1510}, RunSpeed: 124, Running: true, CollisionRadius: 9}, t0)
	if got := r.p.EdgeCross(at(start)); !got.IsZero() {
		t.Errorf("edge wake at %v with no attack intention", got)
	}
}

// TestSelectPending: a selecting Action on an opponent the guards hold the swing
// at is pending until the target is the opponent or combat.CastTimeout passed,
// so a second one is not sent into the late Esc; it is not for another
// creature or an opponent the swing is free on.
func TestSelectPending(t *testing.T) {
	tests := []struct {
		name  string
		edge  int32
		id    int32
		at    time.Duration
		focus int32
		want  bool
	}{
		{"unanswered under a held swing", 30, foeID, 100 * time.Millisecond, 0, true},
		{"answered: the target is the opponent", 30, foeID, 100 * time.Millisecond, foeID, false},
		{"past the cast timeout", 30, foeID, combat.CastTimeout, 0, false},
		{"another creature", 30, thirdID, 100 * time.Millisecond, 0, false},
		{"the swing is free", 900, foeID, 100 * time.Millisecond, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := arenaRig(t, tt.edge)
			r.p.GuardSent(send(botclient.ActSelect, foeID, 0), t0)
			r.w.Target = tt.focus
			if got := r.p.SelectPending(tt.id, at(tt.at)); got != tt.want {
				t.Errorf("SelectPending = %v, want %v", got, tt.want)
			}
		})
	}
}
