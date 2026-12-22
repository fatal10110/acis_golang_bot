package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	// coolSkill is a magic skill with a one second hit time and a one second
	// cool time; poisonSkill a poison the bot's own effect list shows.
	coolSkill   = int32(1500)
	poisonSkill = int32(1600)
)

// withSkills makes the rig's travel map the base one's skills plus extra, and the
// zones z.
func withSkills(r *rig, z datapack.Zones, extra map[datapack.SkillRef]datapack.Skill) {
	r.t.Helper()
	skills := map[datapack.SkillRef]datapack.Skill{}
	for ref, s := range r.cfg.Travel.Skills() {
		skills[ref] = s
	}
	for ref, s := range extra {
		skills[ref] = s
	}
	r.cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{}, Zones: z, Skills: skills,
		Items: map[int32]datapack.Item{bowItem: {Type: "Weapon", Kind: "BOW", BodyPart: "lrhand", Price: 100}, arrow: {Type: "EtcItem", Kind: "ARROW"}},
	}, botclient.SupplyConfig{})
}

// guardRig is a bot that fights a flagged player (foeID, x 30), wired as the
// entry wires it.
func guardRig(t *testing.T, z zones) *rig {
	t.Helper()
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, z, Hooks{})
	r.p.Wire()
	r.player(foeID, foeName, Point{X: 30}, 1, 0)
	return r
}

func send(kind botclient.ActionKind, object, skill int32) Action {
	var a Action
	a.SetKind(kind)
	a.SetObject(object)
	a.SetSkill(skill)
	return a
}

// TestGuardStopsAttack: the bot's attack on a karma-free player whose flag starts
// blinking is stopped by a move that drops the intention, and one on a player
// with karma is not (docs/pvp/guards.md "Flag guard"); the move once sent ends
// the stop.
func TestGuardStopsAttack(t *testing.T) {
	tests := []struct {
		name  string
		karma int32
		stop  bool
	}{
		{"a karma-free player", 0, true},
		{"a player with karma", 20, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := guardRig(t, zones{})
			r.p.GuardSent(send(botclient.ActAttack, foeID, 0), t0)
			if _, ok := r.p.GuardRule(t0); ok {
				t.Fatal("the guard stops a steady flag")
			}
			r.feed(botclient.RelationChanged{ObjectID: foeID, PvPFlag: 2, Karma: tt.karma, AutoAttackable: true}, at(time.Second))
			a, ok := r.p.GuardRule(at(time.Second))
			if ok != tt.stop {
				t.Fatalf("the guard stops = %v, want %v", ok, tt.stop)
			}
			if !tt.stop {
				return
			}
			if a.Kind() != botclient.ActMove {
				t.Fatalf("the stop is a %v, want a move", a.Kind())
			}
			r.p.GuardSent(a, at(time.Second))
			if _, ok := r.p.GuardRule(at(time.Second)); ok {
				t.Error("the guard stops again after its move dropped the intention")
			}
		})
	}
}

// TestGuardEscapesCast: a damage cast in flight at a player whose flag blinks is
// Esc-cancelled while the server honours it, once per cast, and held after that
// with a wake at its end.
func TestGuardEscapesCast(t *testing.T) {
	r := guardRig(t, zones{})
	var woke []time.Time
	r.p.wakeBy = func(at time.Time) { woke = append(woke, at) }
	r.p.GuardSent(send(botclient.ActCast, foeID, windStrike), t0)
	r.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: foeID, SkillID: windStrike, Level: 1, HitTime: 2 * time.Second}, t0)
	r.feed(botclient.RelationChanged{ObjectID: foeID, PvPFlag: 2, AutoAttackable: true}, at(100*time.Millisecond))

	a, ok := r.p.GuardRule(at(200 * time.Millisecond))
	if !ok || a.Kind() != botclient.ActTargetCancel {
		t.Fatalf("the guard answered %v %v, want an Esc", a.Kind(), ok)
	}
	r.p.GuardSent(a, at(200*time.Millisecond))
	a, ok = r.p.GuardRule(at(300 * time.Millisecond))
	if !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("the guard answered %v %v after its Esc, want a hold", a.Kind(), ok)
	}
	if len(woke) != 1 || !woke[0].Equal(at(2*time.Second)) {
		t.Errorf("the hold woke at %v, want the cast's end at 2s", woke)
	}
	// Past the honour window no Esc goes: the hit lands, the hold stays.
	r2 := guardRig(t, zones{})
	r2.p.GuardSent(send(botclient.ActCast, foeID, windStrike), t0)
	r2.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: foeID, SkillID: windStrike, Level: 1, HitTime: 2 * time.Second}, t0)
	r2.feed(botclient.RelationChanged{ObjectID: foeID, PvPFlag: 2, AutoAttackable: true}, at(100*time.Millisecond))
	if a, ok := r2.p.GuardRule(at(1900 * time.Millisecond)); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("the guard answered %v %v inside escLead of the hit, want a hold", a.Kind(), ok)
	}
}

// TestGuardArenaEdge: in an arena the bot holds a damage step on a karma-free
// opponent standing within the edge margin, and not on one well inside it.
func TestGuardArenaEdge(t *testing.T) {
	z := zones{arenas: []datapack.Zone{box(-2000, 2000, -2000, 2000)}}
	tests := []struct {
		name string
		x    int32
		held bool
	}{
		{"well inside", 100, false},
		{"within the run of the edge", 1970, true},
		{"outside the arena", 2500, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := guardRig(t, z)
			r.player(foeID, foeName, Point{X: tt.x}, 0, 0)
			if got := r.p.StepHeld(foeID, windStrike, t0); got != tt.held {
				t.Errorf("StepHeld = %v, want %v", got, tt.held)
			}
			if got := r.p.SwingHeld(foeID, t0); got != tt.held {
				t.Errorf("SwingHeld = %v, want %v", got, tt.held)
			}
		})
	}
}

// TestGuardWake: an event the stop reads wakes the brain at the next frame while
// a stop is due, and not otherwise; a walk of the watched opponent toward the
// edge wakes it at the frame it crosses the margin.
func TestGuardWake(t *testing.T) {
	r := guardRig(t, zones{})
	ev := botclient.CharInfo{ObjectID: foeID}
	if at := r.p.GuardWake(ev, t0); !at.IsZero() {
		t.Errorf("woke at %v with nothing due", at)
	}
	r.p.GuardSent(send(botclient.ActAttack, foeID, 0), t0)
	r.feed(botclient.RelationChanged{ObjectID: foeID, PvPFlag: 2, AutoAttackable: true}, t0)
	if at := r.p.GuardWake(ev, t0); !at.Equal(t0.Add(time.Second / botclient.FrameRate)) {
		t.Errorf("woke at %v, want the next frame", at)
	}
	if at := r.p.GuardWake(botclient.Die{}, t0); !at.IsZero() {
		t.Errorf("a Die woke the guard at %v", at)
	}
}

// TestCastCool: the cool time of the bot's own cast is kept on its start when its
// hit time is past the launch split, so an action sent then is held to its end.
func TestCastCool(t *testing.T) {
	r := guardRig(t, zones{})
	withSkills(r, datapack.Zones{}, map[datapack.SkillRef]datapack.Skill{
		{ID: coolSkill, Level: 1}: {ID: coolSkill, Magic: true, HitTime: time.Second, CoolTime: time.Second, Target: "ONE"},
	})
	r.w.Self.CastSpd = 333
	r.w.Skills[coolSkill] = botclient.KnownSkill{ID: coolSkill, Level: 1}
	own := botclient.MagicSkillUse{CasterID: selfID, TargetID: foeID, SkillID: coolSkill, Level: 1, HitTime: time.Second}
	r.p.CastCool(own, t0)
	if !r.w.Self.Casting(at(1500 * time.Millisecond)) {
		t.Error("the bot is not casting through the cool time")
	}
	other := own
	other.CasterID = foeID
	r2 := guardRig(t, zones{})
	r2.p.CastCool(other, t0)
	short := own
	short.HitTime = 300 * time.Millisecond
	r2.p.CastCool(short, t0)
	if r2.w.Self.Casting(at(time.Second)) {
		t.Error("another's cast, or one under the launch split, holds the bot")
	}
}

// TestRootCast: the bot's own root landing is confirmed by the target's next
// CharInfo mask and held for the root's duration from the landing; a 139 ends it.
func TestRootCast(t *testing.T) {
	r := guardRig(t, zones{})
	r.w.Skills[rootSkill] = botclient.KnownSkill{ID: rootSkill, Level: 1}
	r.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: foeID, SkillID: rootSkill, Level: 1, HitTime: time.Second}, t0)
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Pos: Point{X: 30}, Abnormal: rootAbnormal, PvPFlag: 1, CollisionRadius: 9}, at(1100*time.Millisecond))
	if got := r.p.rootHold(foeID, at(2*time.Second)); got != 9*time.Second {
		t.Errorf("the root holds %v at 2 s, want 9 s (10 s from the landing at 1 s)", got)
	}
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Pos: Point{X: 30}, PvPFlag: 1, CollisionRadius: 9}, at(3*time.Second))
	if got := r.p.rootHold(foeID, at(4*time.Second)); got != 0 {
		t.Errorf("the root holds %v after the bit went", got)
	}
	// Resisted: the same cast confirms nothing.
	r.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: foeID, SkillID: rootSkill, Level: 1, HitTime: time.Second}, at(10*time.Second))
	r.feed(botclient.SystemMessage{ID: msgResisted}, at(10*time.Second+500*time.Millisecond))
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Pos: Point{X: 30}, Abnormal: rootAbnormal, PvPFlag: 1, CollisionRadius: 9}, at(11*time.Second))
	if got := r.p.rootHold(foeID, at(12*time.Second)); got != 0 {
		t.Errorf("a resisted root holds %v", got)
	}
}
