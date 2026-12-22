package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestRotationCast: the rotation casts the first step of the first pass whose
// gates pass and whose skill is ready: the self steps, then the attacks, then
// the fillers; an attack or a filler only above the MP reserve.
func TestRotationCast(t *testing.T) {
	const (
		buff   = plainSkill
		filler = touchSkill
	)
	rot := []botclient.Step{
		{Skill: filler, Target: botclient.TargetEnemy, Filler: true},
		{Skill: windStrike, Target: botclient.TargetEnemy},
		{Skill: buff, Target: botclient.TargetSelf},
	}
	tests := []struct {
		name         string
		underReserve bool
		known        []int32
		want         int32
		wantKind     botclient.ActionKind
	}{
		{name: "the self step first", known: []int32{buff, windStrike, filler}, want: buff, wantKind: botclient.ActCast},
		{name: "then the attack", known: []int32{windStrike, filler}, want: windStrike, wantKind: botclient.ActCast},
		{name: "then the filler", known: []int32{filler}, want: filler, wantKind: botclient.ActCast},
		{name: "under the MP reserve only the self step", underReserve: true, known: []int32{buff, windStrike, filler}, want: buff, wantKind: botclient.ActCast},
		{name: "under the reserve nothing else", underReserve: true, known: []int32{windStrike, filler}, wantKind: botclient.ActHold},
		{name: "no skill known", wantKind: botclient.ActHold},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fought(t, Hooks{}, tt.known...)
			a, ok := r.c.RotationCast(mobID, rot, tt.underReserve, at(time.Second))
			if ok != (tt.wantKind != botclient.ActHold) || a.Kind() != tt.wantKind || a.Skill() != tt.want {
				t.Errorf("RotationCast = skill %d kind %v ok %v, want skill %d kind %v", a.Skill(), a.Kind(), ok, tt.want, tt.wantKind)
			}
		})
	}
	if _, ok := (&Combat{}).RotationCast(mobID, nil, false, t0); ok {
		t.Error("an empty rotation casts")
	}
}

// TestRotationGates: a step's gates are the kit's StepState: the guards hold
// it, a reagent it consumes must be carried, a Once step does not go twice on
// one target, a leader's-target step goes only on the leader's target, and a
// step ready holds only after its reuse.
func TestRotationGates(t *testing.T) {
	now := at(time.Second)
	t.Run("a reagent not carried", func(t *testing.T) {
		r := fought(t, Hooks{}, costlySkill)
		rot := []botclient.Step{{Skill: costlySkill, Target: botclient.TargetEnemy}}
		if _, ok := r.c.RotationCast(mobID, rot, false, now); ok {
			t.Error("a skill whose reagent is not carried goes out")
		}
		r.w.Inventory.Items = map[int32]botclient.Item{1: {ObjectID: 1, TemplateID: crystal, Count: 2}}
		if a, ok := r.c.RotationCast(mobID, rot, false, now); !ok || a.Skill() != costlySkill {
			t.Error("a skill whose reagent is carried is held")
		}
	})
	t.Run("a guard holds the step", func(t *testing.T) {
		held := false
		r := fought(t, Hooks{StepHeld: func(int32, int32, time.Time) bool { return held }}, windStrike)
		rot := []botclient.Step{{Skill: windStrike, Target: botclient.TargetEnemy}}
		held = true
		if _, ok := r.c.RotationCast(mobID, rot, false, now); ok {
			t.Error("a held step goes out")
		}
		held = false
		if _, ok := r.c.RotationCast(mobID, rot, false, now); !ok {
			t.Error("a step no guard holds is held")
		}
	})
	t.Run("once per target", func(t *testing.T) {
		r := fought(t, Hooks{}, windStrike)
		rot := []botclient.Step{{Skill: windStrike, Target: botclient.TargetEnemy, Once: true}}
		a, ok := r.c.RotationCast(mobID, rot, false, now)
		if !ok {
			t.Fatal("the Once step does not go the first time")
		}
		r.send(a, now)
		e := ownCast(windStrike, mobID, 0)
		r.c.OnceCast(e, now.Add(time.Second))
		r.c.CastAnswered()
		r.w.HoldSkill(windStrike, time.Time{})
		if _, ok := r.c.RotationCast(mobID, rot, false, now.Add(10*time.Second)); ok {
			t.Error("the Once step goes twice on the target the server took it on")
		}
		r.c.Engaged(botclient.TargetUnselected{ObjectID: selfID})
		r.c.Once(botclient.TargetUnselected{ObjectID: selfID})
		if _, ok := r.c.RotationCast(mobID, rot, false, now.Add(10*time.Second)); !ok {
			t.Error("the Once step is forgotten with the target")
		}
	})
	t.Run("the leader's target", func(t *testing.T) {
		assisted, target := int32(7), mob2ID
		r := fought(t, Hooks{Assist: func() (int32, int32) { return assisted, target }}, windStrike)
		rot := []botclient.Step{{Skill: windStrike, Target: botclient.TargetLeaderTarget}}
		if _, ok := r.c.RotationCast(mobID, rot, false, now); ok {
			t.Error("a leader's-target step goes on another target while the bot assists")
		}
		target = mobID
		if _, ok := r.c.RotationCast(mobID, rot, false, now); !ok {
			t.Error("a leader's-target step is held on the leader's target")
		}
		assisted = 0
		target = mob2ID
		if _, ok := r.c.RotationCast(mobID, rot, false, now); !ok {
			t.Error("a leader's-target step is held with no one assisted")
		}
	})
}

// TestSideCast: a step on another attacker selects the first attacker that is
// not the fight's, then casts on it once selected; the select is not repeated
// on the same attacker.
func TestSideCast(t *testing.T) {
	r := fought(t, Hooks{}, windStrike)
	r.mob(mob2ID, Point{X: 150})
	now := at(time.Second)
	r.w.HitBy(mobID, 10, now)
	r.w.HitBy(mob2ID, 10, now)
	rot := []botclient.Step{{Skill: windStrike, Target: botclient.TargetOtherAttacker}}
	a, ok := r.c.RotationCast(mobID, rot, false, now)
	if !ok || a.Kind() != botclient.ActSelect || a.Object() != mob2ID {
		t.Fatalf("RotationCast = %v on %d ok %v, want to select the other attacker", a.Kind(), a.Object(), ok)
	}
	r.w.Target = mob2ID
	a, ok = r.c.SideCasting(mob2ID, now)
	if !ok || a.Kind() != botclient.ActCast || a.Object() != mob2ID {
		t.Fatalf("SideCasting = %v on %d ok %v, want the cast on the other attacker", a.Kind(), a.Object(), ok)
	}
	if _, ok := r.c.SideCasting(mob2ID, now); ok {
		t.Error("the side cast is due twice")
	}
	r.w.Target = mobID
	if _, ok := r.c.RotationCast(mobID, rot, false, now.Add(10*time.Second)); ok {
		t.Error("a side cast goes to the same attacker again")
	}
	r.c.ForgetSide(mob2ID)
	if r.c.sided != 0 {
		t.Error("ForgetSide leaves the attacker marked")
	}
}

// TestToggles: a combat toggle goes on while fighting with MP above its bound
// and off out of the fight, each switch waits for the last to settle, and a
// seated bot casts its toggles off before it sits.
func TestToggles(t *testing.T) {
	const toggle = plainSkill
	toggles := []botclient.Toggle{{Skill: toggle, MPAbove: 50}}
	r := fought(t, Hooks{}, toggle)
	r.build = kitWith(botclient.ClassKit{Toggles: toggles})
	now := at(time.Second)
	a, ok := r.c.ToggleCast(toggles, true, now)
	if !ok || a.Kind() != botclient.ActCast || a.Skill() != toggle {
		t.Fatalf("fighting with MP above: %v %d %v, want the toggle cast", a.Kind(), a.Skill(), ok)
	}
	r.send(a, now)
	r.c.CastAnswered()
	r.w.HoldSkill(toggle, time.Time{})
	if _, ok := r.c.ToggleCast(toggles, true, now.Add(time.Second)); ok {
		t.Error("a second cast within the settle window")
	}
	r.w.Buffs = botclient.Buffs{toggle: {}}
	if _, ok := r.c.ToggleCast(toggles, true, now.Add(time.Minute)); ok {
		t.Error("a toggle that is on and armed is cast again")
	}
	if a, ok := r.c.ToggleCast(toggles, false, now.Add(time.Minute)); !ok || a.Skill() != toggle {
		t.Error("a toggle that is on is not cast off out of the fight")
	}
	r.w.Self.MP = 10
	if a := r.c.SitDown(now.Add(time.Minute)); a.Kind() != botclient.ActCast {
		t.Errorf("SitDown with a toggle on = %v, want the toggle cast off first", a.Kind())
	}
	r.w.Buffs = nil
	if a := r.c.SitDown(now.Add(time.Minute)); a.Kind() != botclient.ActSitStand {
		t.Errorf("SitDown = %v, want the plain sit", a.Kind())
	}
}

// TestRelax: the kit's Relax in place of a plain sit, with MP not under SitMP.
func TestRelax(t *testing.T) {
	const relax = plainSkill
	r := fought(t, Hooks{}, relax)
	r.build = kitWith(botclient.ClassKit{Relax: relax})
	r.build.Thresholds.SitMP = 20
	now := at(time.Second)
	a, ok := r.c.Relax(now)
	if !ok || a.Skill() != relax {
		t.Fatalf("Relax = %v %v, want the cast", a.Kind(), ok)
	}
	r.send(a, now)
	if a, ok := r.c.Relax(now.Add(time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Errorf("Relax settling = %v %v, want a hold", a.Kind(), ok)
	}
	r.w.Self.MP = 10
	if _, ok := r.c.Relax(now.Add(time.Minute)); ok {
		t.Error("Relax with MP under SitMP")
	}
}

// TestSustain: a heal or drain step the critical rule tries before its potions:
// on the bot, or on the target while it may be fought, and the long-cast rule
// holds it.
func TestSustain(t *testing.T) {
	rot := []botclient.Step{{Skill: botclient.SkillSelfHeal, Target: botclient.TargetSelf, SelfHPBelow: 70}}
	held := false
	r := fought(t, Hooks{LongCastHeld: func(int32, time.Time) bool { return held }}, botclient.SkillSelfHeal)
	r.build = kitWith(botclient.ClassKit{Rotation: rot})
	r.w.Self.HP = 30
	now := at(time.Second)
	a, ok := r.c.Sustain(now)
	if !ok || a.Skill() != botclient.SkillSelfHeal || a.Object() != selfID {
		t.Fatalf("Sustain = %v %d %v, want the heal on the bot", a.Kind(), a.Skill(), ok)
	}
	held = true
	if _, ok := r.c.Sustain(now); ok {
		t.Error("the long-cast rule does not hold the heal")
	}
	held = false
	r.send(a, now)
	if _, ok := r.c.Sustain(now.Add(time.Second)); ok {
		t.Error("a second heal while one is in flight")
	}
	if !r.c.Sustaining(now.Add(time.Second)) {
		t.Error("the heal in flight is not sustaining")
	}
}

// TestIdleStep: the first Idle self step whose gates pass.
func TestIdleStep(t *testing.T) {
	r := fought(t, Hooks{}, plainSkill)
	rot := []botclient.Step{{Skill: plainSkill, Target: botclient.TargetSelf, Idle: true}}
	if a, ok := r.c.IdleStep(rot, at(time.Second)); !ok || a.Skill() != plainSkill {
		t.Errorf("IdleStep = %v %v, want the idle step", a.Kind(), ok)
	}
	r.w.Self.InCombat = true
	if _, ok := r.c.IdleStep(rot, at(time.Second)); ok {
		t.Error("an idle step goes in combat")
	}
	if _, ok := r.c.IdleStep([]botclient.Step{{Skill: plainSkill, Target: botclient.TargetSelf}}, t0); ok {
		t.Error("a step that is no idle step is cast as one")
	}
}
