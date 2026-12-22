package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// ownCast is the bot's cast of skill at target, landing hit later.
func ownCast(skill, target int32, hit time.Duration) botclient.MagicSkillUse {
	return botclient.MagicSkillUse{CasterID: selfID, TargetID: target, SkillID: skill, Level: 1, HitTime: hit}
}

// TestLayerCast: the bot's own cast on a player is its record's landing for as
// long as the skill's effects last, with the bits they show; a cast that is
// canceled before its hit takes it back, a 139 takes it back and counts a
// resist.
func TestLayerCast(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)

	if due := r.feed(ownCast(stunSkill, foeID, time.Second), t0); !due.IsZero() {
		t.Errorf("the bot's own cast woke the bot at %v", due)
	}
	rec := r.p.Opponent(foeID)
	l, ok := rec.fight.landed[stunSkill]
	if !ok || !l.at.Equal(at(time.Second)) || !l.until.Equal(at(10*time.Second)) || l.bits != 0x40 || l.dot || l.kites {
		t.Fatalf("landing %+v %v, want a stun landing at 1 s until 10 s showing 0x40", l, ok)
	}
	if !l.holds(0x40, at(5*time.Second)) || l.holds(0, at(5*time.Second)) || !l.holds(0, at(2500*time.Millisecond)) || l.holds(0x40, at(10*time.Second)) {
		t.Error("a landing holds past its end, or without its bit past the slack")
	}

	// A cancel before the hit takes the landing back, one after keeps it.
	r.feed(botclient.MagicSkillCanceled{CasterID: selfID}, at(500*time.Millisecond))
	if _, ok := rec.fight.landed[stunSkill]; ok {
		t.Error("a canceled cast's landing is kept")
	}
	r.feed(ownCast(stunSkill, foeID, time.Second), at(20*time.Second))
	r.feed(botclient.MagicSkillCanceled{CasterID: selfID}, at(21*time.Second))
	if _, ok := rec.fight.landed[stunSkill]; !ok {
		t.Error("a cancel at the hit took the landing back")
	}

	// A canceled recast puts the earlier landing back.
	r.feed(ownCast(stunSkill, foeID, time.Second), at(30*time.Second))
	first := rec.fight.landed[stunSkill]
	r.feed(ownCast(stunSkill, foeID, time.Second), at(31*time.Second))
	r.feed(botclient.MagicSkillCanceled{CasterID: selfID}, at(31*time.Second+100*time.Millisecond))
	if got := rec.fight.landed[stunSkill]; got != first {
		t.Errorf("landing %+v after a canceled recast, want the earlier %+v", got, first)
	}

	// A 139 says the effect did not land: no landing, one more resist.
	r.feed(ownCast(rootSkill, foeID, time.Second), at(40*time.Second))
	if rl := rec.fight.landed[rootSkill]; !rl.kites || rl.bits != rootAbnormal || !rl.until.Equal(at(51*time.Second)) {
		t.Errorf("root landing %+v, want a root that kites showing the root bit until 51 s", rl)
	}
	var resisted int
	r.p.Hooks().RootResisted = func() { resisted++ }
	r.feed(botclient.SystemMessage{ID: msgResisted}, at(41*time.Second))
	if _, ok := rec.fight.landed[rootSkill]; ok || rec.fight.resists[rootSkill] != 1 || resisted != 1 {
		t.Errorf("after a 139: landing kept %v, resists %d, root told %d", ok, rec.fight.resists[rootSkill], resisted)
	}
	r.feed(botclient.SystemMessage{ID: msgResisted}, at(42*time.Second))
	if rec.fight.resists[rootSkill] != 1 {
		t.Error("a second 139 counted against a cast that was already settled")
	}

	// A DOT shows no bit, ticks.
	r.feed(ownCast(dotSkill, foeID, time.Second), at(50*time.Second))
	if dl := rec.fight.landed[dotSkill]; !dl.dot || dl.bits != 0 || !dl.until.Equal(at(66*time.Second)) {
		t.Errorf("dot landing %+v, want a DOT until 66 s", dl)
	}
	// A skill with no effects and a cast at a creature with no record leave
	// nothing.
	r.feed(ownCast(windStrike, foeID, time.Second), at(60*time.Second))
	if _, ok := rec.fight.landed[windStrike]; ok {
		t.Error("a skill with no lasting effect has a landing")
	}
	r.mob(mobID, Point{X: 30})
	r.feed(ownCast(stunSkill, mobID, time.Second), at(61*time.Second))
	if r.p.last != (ownLast{}) {
		t.Errorf("last %+v after a cast at a monster, want none", r.p.last)
	}
}

// TestOwnCastTarget: a cast of an offensive aura skill names the bot itself,
// so its landing is the bot's selected target's; the guards' hook hears the
// target the cast was at.
func TestOwnCastTarget(t *testing.T) {
	var rooted []int32
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{RootCast: func(e botclient.MagicSkillUse, _ time.Time) { rooted = append(rooted, e.TargetID) }})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)
	r.w.Target = foeID
	r.feed(ownCast(sealSkill, selfID, time.Second), t0)
	r.feed(ownCast(rootSkill, foeID, time.Second), t0)
	r.feed(ownCast(deflect, selfID, time.Second), t0)
	if len(rooted) != 3 || rooted[0] != foeID || rooted[1] != foeID || rooted[2] != selfID {
		t.Errorf("the guards heard the targets %v, want the selected target for the aura skill and for a self cast, none else", rooted)
	}
}

// TestDuelFightRestartsTheRecord: a new duel with a player does not count the
// resists and landings of an earlier fight with it.
func TestDuelFightRestartsTheRecord(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)
	r.feed(ownCast(stunSkill, foeID, time.Second), t0)
	if len(r.p.Opponent(foeID).fight.landed) != 1 {
		t.Fatal("no landing to forget")
	}
	r.duelFighting()
	if len(r.p.Opponent(foeID).fight.landed) != 0 {
		t.Error("a duel's first window left the earlier fight's landings")
	}
}

// TestInterruptEnded: a cancel of an opponent's cast ends the interrupt that
// answered it and clears its last cast.
func TestInterruptEnded(t *testing.T) {
	var ended []*Opponent
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{InterruptEnded: func(rec *Opponent, _ time.Time) { ended = append(ended, rec) }})
	r.player(foeID, foeName, Point{X: 30}, 1, 0)
	r.w.Target = foeID
	r.feed(botclient.MagicSkillUse{CasterID: foeID, TargetID: selfID, SkillID: healSkill, Level: 1, HitTime: 3 * time.Second}, t0)
	if r.p.Opponent(foeID).LastCast.Skill != healSkill {
		t.Fatal("no last cast")
	}
	due := r.feed(botclient.MagicSkillCanceled{CasterID: foeID}, at(time.Second))
	if len(ended) != 1 || ended[0] != r.p.Opponent(foeID) || r.p.Opponent(foeID).LastCast != (CastSeen{}) || !inReaction(due, at(time.Second)) {
		t.Errorf("ended %v, last cast %+v, reaction %v", ended, r.p.Opponent(foeID).LastCast, due)
	}
	r.player(thirdID, "third", Point{X: 30}, 0, 0)
	if due := r.feed(botclient.MagicSkillCanceled{CasterID: thirdID}, at(2*time.Second)); !due.IsZero() {
		t.Errorf("a cancel of a player the bot does not fight woke it at %v", due)
	}
	if due := r.feed(botclient.MagicSkillCanceled{CasterID: selfID}, at(3*time.Second)); !inReaction(due, at(3*time.Second)) {
		t.Errorf("a cancel of the bot's own cast woke it at %v", due)
	}
}

// TestLongCastHeld: a heal of hit time 4 s or more waits while a melee player
// the bot fights, not stunned, asleep or rooted, stands within a pole's reach
// and 150.
func TestLongCastHeld(t *testing.T) {
	const human, mage = 0, 10
	for _, tt := range []struct {
		name  string
		class int32
		mask  int32
		x     int32
		flag  int32
		skill int32
		want  bool
	}{
		{"a melee opponent close", human, 0, 100, 1, longHeal, true},
		{"a short heal", human, 0, 100, 1, healSkill, false},
		{"a melee opponent out of reach", human, 0, 400, 1, longHeal, false},
		{"a melee opponent just in reach", human, 0, 220, 1, longHeal, true},
		{"a stunned opponent", human, 0x40, 100, 1, longHeal, false},
		{"an asleep opponent", human, 0x80, 100, 1, longHeal, false},
		{"a rooted opponent", human, rootAbnormal, 100, 1, longHeal, false},
		{"a caster", mage, 0, 100, 1, longHeal, false},
		{"a melee player the bot does not fight", human, 0, 100, 0, longHeal, false},
		{"a skill that is no heal", human, 0, 100, 1, windStrike, false},
		{"a skill the map lacks", human, 0, 100, 1, 9999, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
			r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, ClassID: tt.class, Abnormal: tt.mask, PvPFlag: tt.flag, Pos: Point{X: tt.x}, CollisionRadius: 9}, t0)
			r.w.Target = foeID
			if got := r.p.LongCastHeld(tt.skill, t0); got != tt.want {
				t.Errorf("LongCastHeld = %v, want %v", got, tt.want)
			}
		})
	}
}
