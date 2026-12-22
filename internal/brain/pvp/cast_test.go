package pvp

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// castRig is guardRig with the skills the order plays known and the foe the bot's
// target, 30 away.
func castRig(t *testing.T) *rig {
	t.Helper()
	r := guardRig(t, zones{})
	for _, id := range []int32{stunSkill, rootSkill, dotSkill} {
		r.w.Skills[id] = botclient.KnownSkill{ID: id, Level: 1}
	}
	r.w.Target = foeID
	return r
}

// castOf is the skill of a cast action, 0 for any other.
func castOf(a Action) int32 {
	if a.Kind() != botclient.ActCast {
		return 0
	}
	return a.Skill()
}

// TestPvPSteps: a row's PvP steps come first, then the rotation's steps of the
// skills the PvP row does not name and its side casts, but none of its
// undead-only steps.
func TestPvPSteps(t *testing.T) {
	step := func(skill int32) botclient.Step { return botclient.Step{Skill: skill, Target: botclient.TargetEnemy} }
	side := botclient.Step{Skill: 5, Target: botclient.TargetOtherAttacker}
	undead := botclient.Step{Skill: 6, Target: botclient.TargetEnemy, Undead: true}
	got := pvpSteps([]botclient.Step{step(1), step(2)}, []botclient.Step{step(2), step(3), side, undead, {Skill: 1, Target: botclient.TargetOtherAttacker}})
	var skills []int32
	for _, s := range got {
		skills = append(skills, s.Skill)
	}
	if want := []int32{1, 2, 3, 5, 1}; !slices.Equal(skills, want) {
		t.Errorf("steps %v, want %v", skills, want)
	}
}

// TestPvPCastOrder: control goes before damage while it does not hold, a DOT
// waits for its own to wear off, and the opener goes first among attacks.
func TestPvPCastOrder(t *testing.T) {
	r := castRig(t)
	enemy := func(skill int32) botclient.Step { return botclient.Step{Skill: skill, Target: botclient.TargetEnemy} }
	rot := []botclient.Step{enemy(windStrike), enemy(stunSkill), enemy(dotSkill)}

	a, ok := r.p.PvPCast(foeID, rot, false, t0)
	if !ok || castOf(a) != stunSkill {
		t.Fatalf("the first step is %v %d, want the stun", a.Kind(), castOf(a))
	}
	// The stun lands: the next is the first attack.
	r.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: foeID, SkillID: stunSkill, Level: 1, HitTime: 500 * time.Millisecond}, t0)
	a, ok = r.p.PvPCast(foeID, rot, false, at(time.Second))
	if !ok || castOf(a) != windStrike {
		t.Fatalf("with the stun holding the step is %v %d, want the damage", a.Kind(), castOf(a))
	}
	// An opener is the first attack even when listed later.
	open := botclient.Step{Skill: dotSkill, Target: botclient.TargetEnemy, Opener: true}
	a, ok = r.p.PvPCast(foeID, []botclient.Step{enemy(windStrike), open}, false, at(time.Second))
	if !ok || castOf(a) != dotSkill {
		t.Errorf("the opener is %v %d, want the DOT", a.Kind(), castOf(a))
	}
	// The DOT it landed ticks: it waits, the damage goes.
	r.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: foeID, SkillID: dotSkill, Level: 1, HitTime: 500 * time.Millisecond}, at(2*time.Second))
	if !r.p.dotHolds(foeID, dotSkill, at(3*time.Second)) || r.p.dotHolds(foeID, dotSkill, at(20*time.Second)) {
		t.Error("the DOT does not hold while it ticks, or holds after")
	}
	a, ok = r.p.PvPCast(foeID, []botclient.Step{open, enemy(windStrike)}, false, at(3*time.Second))
	if !ok || castOf(a) != windStrike {
		t.Errorf("with the DOT ticking the step is %v %d, want the damage", a.Kind(), castOf(a))
	}
	if _, ok := r.p.PvPCast(foeID, nil, false, t0); ok {
		t.Error("an empty row casts")
	}
}

// TestControlDue: a control step waits while its effect holds, is dropped after
// two resists, and a sleep waits for a DOT to end.
func TestControlDue(t *testing.T) {
	r := castRig(t)
	var bot, opp charmodel.Fighter
	if !r.p.controlDue(foeID, stunSkill, bot, opp, false, t0) {
		t.Fatal("a fresh opponent's stun is not due")
	}
	rec := r.p.Opponent(foeID)
	rec.fight.landed = map[int32]landing{stunSkill: {at: t0, until: at(9 * time.Second), bits: 0x40}}
	if r.p.controlDue(foeID, stunSkill, bot, opp, false, at(time.Second)) {
		t.Error("a stun is due while it holds")
	}
	if !r.p.controlDue(foeID, stunSkill, bot, opp, false, at(10*time.Second)) {
		t.Error("a stun is not due after it wore off")
	}
	rec.fight.landed = nil
	if !r.p.sleepHolds(foeID, t0) {
		t.Error("a sleep does not hold on an opponent with no DOT")
	}
	rec.Abnormal = 0x1
	if r.p.sleepHolds(foeID, t0) {
		t.Error("a sleep holds on a bleeding opponent")
	}
	rec.Abnormal = 0
	rec.fight.landed = map[int32]landing{dotSkill: {at: t0, until: at(15 * time.Second), dot: true}}
	if r.p.sleepHolds(foeID, at(time.Second)) {
		t.Error("a sleep holds while the bot's own DOT ticks")
	}
}

// TestInterrupt: a heal the opponent starts is answered by the first Interrupt
// step that lands before it, once, and the answer is counted until its outcome.
func TestInterrupt(t *testing.T) {
	r := castRig(t)
	count := metered(r)
	rot := []botclient.Step{{Skill: windStrike, Target: botclient.TargetEnemy}, {Skill: stunSkill, Target: botclient.TargetEnemy, Interrupt: true}}
	r.feed(botclient.MagicSkillUse{CasterID: foeID, TargetID: foeID, SkillID: healSkill, Level: 1, HitTime: 1500 * time.Millisecond}, t0)
	a, ok := r.p.PvPCast(foeID, rot, false, at(100*time.Millisecond))
	if !ok || castOf(a) != stunSkill || !a.Interrupts() {
		t.Fatalf("the answer is %v %d interrupts %v, want the stun as an interrupt", a.Kind(), castOf(a), a.Interrupts())
	}
	r.p.InterruptSent(a, at(100*time.Millisecond))
	rec := r.p.Opponent(foeID)
	if !rec.fight.interrupting.Equal(rec.LastCast.Lands) {
		t.Errorf("waiting for %v, want the cast's landing %v", rec.fight.interrupting, rec.LastCast.Lands)
	}
	if a, _ := r.p.PvPCast(foeID, rot, false, at(200*time.Millisecond)); a.Interrupts() {
		t.Error("the same cast is answered twice")
	}
	// The cancel before the landing ends the wait: the interrupt landed.
	r.feed(botclient.MagicSkillCanceled{CasterID: foeID}, at(900*time.Millisecond))
	if got := count().PvPInterrupts; !rec.fight.interrupting.IsZero() || got[botmetrics.InterruptCast] != 1 || got[botmetrics.InterruptLanded] != 1 {
		t.Errorf("after the cancel: waiting %v, counted %v, want one cast and one landed", rec.fight.interrupting, got)
	}
	// An interrupt that is never answered counts too late at its landing.
	r.feed(botclient.MagicSkillUse{CasterID: foeID, TargetID: foeID, SkillID: healSkill, Level: 1, HitTime: 1500 * time.Millisecond}, at(5*time.Second))
	rec.fight.interrupting = rec.LastCast.Lands
	r.p.InterruptsDue(at(7 * time.Second))
	if got := count().PvPInterrupts; !rec.fight.interrupting.IsZero() || got[botmetrics.InterruptTooLate] != 1 {
		t.Errorf("an interrupt past its landing: waiting %v, counted %v, want one too late", rec.fight.interrupting, got)
	}
	// A cast not worth one, or one that lands before the answer can, is not.
	r.feed(botclient.MagicSkillUse{CasterID: foeID, TargetID: selfID, SkillID: windStrike, Level: 1, HitTime: 500 * time.Millisecond}, at(10*time.Second))
	if a, _ := r.p.PvPCast(foeID, rot, false, at(10*time.Second)); a.Interrupts() {
		t.Error("a short MDAM is answered")
	}
}

// TestKite: a caster whose root holds a melee opponent that came closer than its
// range less the slack walks out to the range, and casts where it stands when the
// opponent is far or the root is gone.
func TestKite(t *testing.T) {
	tests := []struct {
		name  string
		foeAt int32
		root  bool
		walk  bool
	}{
		{"the opponent closed in", 300, true, true},
		{"the opponent is far", 450, true, false},
		{"no root holds it", 300, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := castRig(t)
			r.player(foeID, foeName, Point{X: tt.foeAt}, 1, 0)
			r.p.Opponent(foeID).Archetype = charmodel.Melee
			if tt.root {
				r.p.Opponent(foeID).fight.landed = map[int32]landing{rootSkill: {at: t0, until: at(10 * time.Second), bits: rootAbnormal, kites: true}}
				r.p.Opponent(foeID).Abnormal = rootAbnormal
			}
			a, ok := r.p.kiteWalk(foeID, at(time.Second))
			if ok != tt.walk {
				t.Fatalf("kiteWalk = %v, want %v", ok, tt.walk)
			}
			if ok && (a.Kind() != botclient.ActMove || r.p.kite == (Point{})) {
				t.Errorf("the kite is %v to %v, want a move to a stand point", a.Kind(), r.p.kite)
			}
		})
	}
}

// TestFighters: the bot and the reference opponent of a player's row, none without
// the bot's stats.
func TestFighters(t *testing.T) {
	r := castRig(t)
	if _, _, ok := r.p.Fighters(foeID); ok {
		t.Error("fighters without the bot's attack speed")
	}
	if _, _, ok := r.p.Fighters(0); ok {
		t.Error("fighters for nobody")
	}
}
