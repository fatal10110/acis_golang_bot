package death

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestTrail holds the samples: the HP when it changed, the last five of them,
// each as hp@-ago; none for a dead bot, which starts no new life's trail.
func TestTrail(t *testing.T) {
	r := newRig(t)
	for i, hp := range []int32{100, 100, 90, 80, 70, 60, 50, 50} {
		r.w.Self.HP = hp
		r.d.Observe(at(time.Duration(i) * time.Second))
	}
	if got, want := r.d.trail.hpTrail(at(8*time.Second)), "90@-6s,80@-5s,70@-4s,60@-3s,50@-2s"; got != want {
		t.Errorf("hpTrail = %q, want %q", got, want)
	}
	r.w.Apply(botclient.Die{ObjectID: selfID}, at(9*time.Second))
	r.d.Observe(at(9 * time.Second))
	if got := r.d.trail.hpN; got != 6 {
		t.Errorf("%d HP samples, want the dead bot's none added", got)
	}
}

// TestTrailZDrop holds the fall: the highest Z sampled within zDropWindow over
// where the bot stands, sampled at most every zSampleEvery.
func TestTrailZDrop(t *testing.T) {
	r := newRig(t)
	for i, z := range []int32{1000, 900, 700} {
		r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true, Pos: botclient.Point{Z: z}}, at(time.Duration(i)*time.Second))
		r.d.Observe(at(time.Duration(i) * time.Second))
	}
	if got := r.d.trail.zDrop(700, at(3*time.Second)); got != 300 {
		t.Errorf("zDrop = %d, want 300", got)
	}
	if got := r.d.trail.zDrop(700, at(10*time.Second)); got != 0 {
		t.Errorf("zDrop after the window = %d, want 0", got)
	}
	n := r.d.trail.zN
	r.d.Observe(at(2*time.Second + time.Millisecond))
	if r.d.trail.zN != n {
		t.Error("Z sampled twice inside zSampleEvery")
	}
}

// TestRuled holds the last rule of the trail, which a decision with none leaves
// and a death keeps for the next life.
func TestRuled(t *testing.T) {
	r := newRig(t)
	if r.d.trail.lastRuleAgo(t0) != "" {
		t.Error("a rule ago with no rule")
	}
	r.d.Ruled("farm", t0)
	r.d.Ruled("", at(time.Second))
	if got := r.d.trail.lastRuleAgo(at(3 * time.Second)); r.d.trail.rule != "farm" || got != "3s" {
		t.Errorf("rule %q %q ago, want farm 3s", r.d.trail.rule, got)
	}
	r.d.trail.reset()
	if r.d.trail.rule != "farm" || r.d.trail.hpN != 0 {
		t.Error("the trail forgot the rule, or kept the life it ended")
	}
}

// TestStandDie holds the stand-and-die line: standDieTicks decisions in a row
// that send nothing in combat with the HP falling write one line, and a line at
// most every standDieEvery; a bot out of combat, a rule that sends or an
// attacker the bot holds against starts the count again.
func TestStandDie(t *testing.T) {
	hold := Action{}
	// ticks are n decisions of rule name's action a, one a second from *at,
	// the HP falling by one each from hp.
	ticks := func(r *rig, at *time.Time, a Action, hp int32, n int) {
		for i := range n {
			r.w.Self.HP = hp - int32(i)
			r.d.StandDie("attacked", a, *at)
			*at = at.Add(time.Second)
		}
	}
	r := newRig(t)
	r.w.Self.InCombat, r.w.Self.MaxHP = true, 100
	now := t0
	ticks(r, &now, hold, 90, standDieTicks-1)
	if got := r.records("bot: standing in combat"); len(got) != 0 {
		t.Fatalf("a line before %d ticks: %v", standDieTicks, got)
	}
	ticks(r, &now, hold, 86, 1)
	rec := r.one("bot: standing in combat")
	if rec["ticks"] != float64(standDieTicks) || rec["rule"] != "attacked" || rec["hp_from"] != 90.0 || rec["hp"] != 86.0 {
		t.Errorf("line %v, want %d ticks of rule attacked from 90 to 86", rec, standDieTicks)
	}
	ticks(r, &now, hold, 80, 3*standDieTicks)
	if got := r.records("bot: standing in combat"); len(got) != 1 {
		t.Errorf("%d lines inside standDieEvery, want one", len(got))
	}
	now = now.Add(standDieEvery)
	ticks(r, &now, hold, 60, standDieTicks)
	if got := r.records("bot: standing in combat"); len(got) != 2 {
		t.Errorf("%d lines a standDieEvery later, want two", len(got))
	}

	for _, tt := range []struct {
		name string
		set  func(r *rig)
		act  Action
	}{
		{"out of combat", func(r *rig) { r.w.Self.InCombat = false }, hold},
		{"a rule that sends", func(*rig) {}, escapeAction()},
		{"an attacker held against", func(r *rig) { r.monster(wolfID, wolfNPC, 1, t0) }, hold},
	} {
		r := newRig(t)
		r.w.Self.InCombat, r.w.Self.MaxHP = true, 100
		tt.set(r)
		now := t0
		ticks(r, &now, tt.act, 90, 3*standDieTicks)
		if got := r.records("bot: standing in combat"); len(got) != 0 {
			t.Errorf("%s: %d lines, want none", tt.name, len(got))
		}
	}
}
