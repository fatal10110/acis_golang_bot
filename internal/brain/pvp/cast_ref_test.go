package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The skills of the reference-opponent cases: a stun landing at effect power 10
// and one at 90, a nuke and a nuke whose damage dwarfs the pool, a sleep of hit
// time 4 s, and a fast nuke of a template time of 4 s.
const (
	lowStun  = int32(9401)
	highStun = int32(9402)
	smallNuk = int32(9403)
	bigNuke  = int32(9404)
	sleepHit = int32(9405)
	physHit  = int32(9406)
	selfHeal = int32(9407)
)

func refSkills() map[datapack.SkillRef]datapack.Skill {
	stun := func(power float64) []datapack.Effect {
		return []datapack.Effect{{Name: "Stun", Time: 9, EffectPower: -1}}
	}
	return map[datapack.SkillRef]datapack.Skill{
		{ID: lowStun, Level: 1}:  {ID: lowStun, Type: "STUN", Target: "ONE", CastRange: 600, Offensive: true, HitTime: time.Second, EffectPower: 10, Effects: stun(10)},
		{ID: highStun, Level: 1}: {ID: highStun, Type: "STUN", Target: "ONE", CastRange: 600, Offensive: true, HitTime: time.Second, EffectPower: 90, Effects: stun(90)},
		{ID: smallNuk, Level: 1}: {ID: smallNuk, Type: "MDAM", Target: "ONE", CastRange: 600, Magic: true, Offensive: true, HitTime: time.Second, Power: 1},
		{ID: bigNuke, Level: 1}:  {ID: bigNuke, Type: "MDAM", Target: "ONE", CastRange: 600, Magic: true, Offensive: true, HitTime: time.Second, Power: 1e4},
		{ID: sleepHit, Level: 1}: {ID: sleepHit, Type: "SLEEP", Target: "ONE", CastRange: 600, Magic: true, Offensive: true, HitTime: 4 * time.Second, EffectPower: 90, Effects: []datapack.Effect{{Name: "Sleep", Time: 30, EffectPower: -1}}},
		{ID: physHit, Level: 1}:  {ID: physHit, Type: "PDAM", Target: "ONE", CastRange: 40, HitTime: 1500 * time.Millisecond, Power: 1},
		{ID: selfHeal, Level: 1}: {ID: selfHeal, Type: "HEAL", Target: "SELF", CastRange: -1, Magic: true, HitTime: 5 * time.Second, Power: 100},
	}
}

// refRig is a level 20 bot of 1000 HP with P. Atk and M. Atk 100 running at 120,
// attack and cast speed 333, standing at the origin, against a flagged player
// of the class the rig has a template for (class 0), dist away on the x axis
// and its target, with the skills above known.
func refRig(t *testing.T, dist int32) *rig {
	t.Helper()
	class := datapack.Class{
		ID: 0, Parent: -1, STR: 40, CON: 40, DEX: 30, INT: 20, WIT: 20, MEN: 39,
		PAtk: 4, PDef: 80, MAtk: 6, MDef: 47, RunSpeed: 120,
		HPTable: []float64{100}, MPTable: []float64{50}, CPTable: []float64{50},
	}
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{skills: refSkills(), classes: map[int32]datapack.Class{0: class}}, Hooks{})
	r.p.Wire()
	s := &r.w.Self
	s.Level, s.HP, s.MaxHP, s.MP, s.MaxMP, s.PAtk, s.MAtk, s.RunSpeed = 20, 1000, 1000, 1000, 1000, 100, 100, 120
	s.PAtkSpd, s.CastSpd, s.CollisionRadius = 333, 333, 9
	for ref := range refSkills() {
		r.w.Skills[ref.ID] = botclient.KnownSkill{ID: ref.ID, Level: 1}
	}
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Pos: Point{X: dist}, RunSpeed: 124, Running: true, PvPFlag: 1, CollisionRadius: 9}, t0)
	r.w.Target = foeID
	return r
}

func enemy(skill int32) botclient.Step {
	return botclient.Step{Skill: skill, Target: botclient.TargetEnemy}
}

// TestFightersReference: the bot and the reference opponent of a player's row,
// at the bot's level, when the opponent's class has a template; none for a
// class with none.
func TestFightersReference(t *testing.T) {
	r := refRig(t, 300)
	bot, opp, ok := r.p.Fighters(foeID)
	if !ok {
		t.Fatal("no fighters with the bot's stats and the class template")
	}
	if bot.Level != 20 || opp.Level != 20 {
		t.Errorf("fighters at levels %d and %d, want the bot's 20 for both", bot.Level, opp.Level)
	}
	if opp.MEN != 39 {
		t.Errorf("the opponent's MEN is %d, want the template's 39", opp.MEN)
	}
	r.feed(botclient.CharInfo{ObjectID: thirdID, Name: "other", ClassID: 77, Pos: Point{X: 300}, PvPFlag: 1, CollisionRadius: 9}, t0)
	if _, _, ok := r.p.Fighters(thirdID); ok {
		t.Error("fighters for a class with no template")
	}
}

// TestPvPCastFinisher: finishers go in row order while the pool estimate is
// unknown or above every step's expected damage, and the step whose expected
// damage covers the pool goes first once it is under (docs/pvp/layer.md "PvP
// order").
func TestPvPCastFinisher(t *testing.T) {
	r := refRig(t, 300)
	rot := []botclient.Step{enemy(smallNuk), enemy(bigNuke)}
	cast := func() int32 {
		a, _ := r.p.PvPCast(foeID, rot, false, at(time.Second))
		return castOf(a)
	}
	if got := cast(); got != smallNuk {
		t.Fatalf("cast %d with the pool unknown, want the first step %d", got, smallNuk)
	}
	bot, opp, _ := r.p.Fighters(foeID)
	big, _ := r.p.skillData(bigNuke)
	dmg := charmodel.SkillDamage(bot, big, opp)
	if dmg < 2000 {
		t.Fatalf("the big nuke deals %.0f, the case needs it over the pool", dmg)
	}
	rec := r.p.Opponent(foeID)
	rec.HP, rec.MaxHP, rec.CP = 1e9, 1e9, 0
	if got := cast(); got != smallNuk {
		t.Fatalf("cast %d with the pool above every step, want %d", got, smallNuk)
	}
	rec.HP, rec.CP = int32(dmg)/2, int32(dmg)/4
	if got := cast(); got != bigNuke {
		t.Fatalf("cast %d with the pool under the big nuke, want the finisher %d", got, bigNuke)
	}
}

// TestPvPCastLandRate: a control step whose land rate on the reference opponent
// is under MinLand is not cast, one at MinLand or more is (docs/pvp/layer.md "PvP
// order").
func TestPvPCastLandRate(t *testing.T) {
	for _, tt := range []struct {
		skill int32
		want  bool
	}{{lowStun, false}, {highStun, true}} {
		r := refRig(t, 300)
		bot, opp, ok := r.p.Fighters(foeID)
		if !ok {
			t.Fatal("no fighters")
		}
		sk, _ := r.p.skillData(tt.skill)
		rate := charmodel.LandRate(sk, bot, opp)
		if (rate >= MinLand) != tt.want {
			t.Fatalf("skill %d lands at %.1f %%, the case needs the other side of %d", tt.skill, rate, MinLand)
		}
		a, ok := r.p.PvPCast(foeID, []botclient.Step{enemy(tt.skill)}, false, at(time.Second))
		if got := ok && castOf(a) == tt.skill; got != tt.want {
			t.Errorf("skill %d (%.1f %%): cast %v, want %v", tt.skill, rate, got, tt.want)
		}
	}
}

// TestPvPCastLongCastGate: the bot's long self heal waits while a melee opponent
// stands in reach unless its mask shows a stun or a root, and goes when it is out
// of reach (docs/pvp/layer.md "PvP order").
func TestPvPCastLongCastGate(t *testing.T) {
	tests := []struct {
		name     string
		dist     int32
		abnormal int32
		want     bool
	}{
		{"melee opponent in reach", 100, 0, false},
		{"melee opponent stunned", 100, 0x40, true},
		{"melee opponent rooted", 100, rootAbnormal, true},
		{"melee opponent out of reach", 300, 0, true},
	}
	heal := botclient.Step{Skill: selfHeal, Target: botclient.TargetSelf, SelfHPBelow: 50}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := refRig(t, tt.dist)
			r.w.Self.HP = 400
			r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Pos: Point{X: tt.dist}, RunSpeed: 124, Running: true, PvPFlag: 1, Abnormal: tt.abnormal, CollisionRadius: 9}, at(time.Second))
			r.p.Opponent(foeID).Archetype = charmodel.Melee
			a, _ := r.p.PvPCast(foeID, []botclient.Step{heal}, false, at(time.Second))
			if got := castOf(a) == selfHeal; got != tt.want {
				t.Errorf("heal cast %v, want %v", got, tt.want)
			}
		})
	}
}

// TestBreakCastGate: a Break step of hit time 4 s or more goes only on an
// opponent stunned, asleep or rooted, a melee one that cannot reach the bot
// before it lands, or one whose hits break it under breakOdds; else the bot
// flees at once (docs/pvp/layer.md).
func TestBreakCastGate(t *testing.T) {
	tests := []struct {
		name     string
		skill    int32
		dist     int32
		abnormal int32
		castSpd  int32
		want     bool
	}{
		{"a melee opponent next to it", sleepHit, 300, 0, 333, false},
		{"the opponent stunned", sleepHit, 300, 0x40, 333, true},
		{"the opponent rooted", sleepHit, 300, rootAbnormal, 333, true},
		{"a melee opponent 600 away", sleepHit, 600, 0, 333, true},
		{"a fast cast, under 4 s", sleepHit, 300, 0, 400, true},
		{"a physical skill breaks by no hit", physHit, 300, 0, 333, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := refRig(t, tt.dist)
			r.w.Self.CastSpd = tt.castSpd
			r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, Pos: Point{X: tt.dist}, RunSpeed: 124, Running: true, PvPFlag: 1, Abnormal: tt.abnormal, CollisionRadius: 9}, at(time.Second))
			r.p.Opponent(foeID).Archetype = charmodel.Melee
			bot, opp, _ := r.p.Fighters(foeID)
			s, _ := r.p.skillData(tt.skill)
			if got := r.p.breakCastOK(foeID, s, tt.skill, bot, opp, true, at(10*time.Second)); got != tt.want {
				t.Errorf("breakCastOK = %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("the odds decide a caster in reach", func(t *testing.T) {
		r := refRig(t, 300)
		r.p.Opponent(foeID).Archetype = charmodel.Caster
		bot, opp, _ := r.p.Fighters(foeID)
		s, _ := r.p.skillData(sleepHit)
		window := r.p.hitTime(sleepHit) - escLead
		if odds := charmodel.CastBreakOdds(opp, bot, window); odds < breakOdds {
			t.Fatalf("the break odds are %.1f, the case needs them at %d or more", odds, breakOdds)
		}
		if r.p.breakCastOK(foeID, s, sleepHit, bot, opp, true, at(10*time.Second)) {
			t.Error("the gate passes with odds a hit breaks the cast")
		}
		bot.MEN = 99
		if odds := charmodel.CastBreakOdds(opp, bot, window); odds >= breakOdds {
			t.Fatalf("the break odds are %.1f at MEN 99, the case needs them under %d", odds, breakOdds)
		}
		if !r.p.breakCastOK(foeID, s, sleepHit, bot, opp, true, at(10*time.Second)) {
			t.Error("a MEN no hit breaks through does not pass the gate")
		}
	})
}

// TestHitTime: the hit-time predictor (docs/pvp/layer.md "Interrupts"): the
// template time scaled by cast or attack speed, truncated, x 0.70 with a
// spiritshot expected charged, floored at 500 ms for a template time of 500 or
// more.
func TestHitTime(t *testing.T) {
	tests := []struct {
		name           string
		skill          int32
		castSpd, atkSp int32
		shot           bool
		want           time.Duration
	}{
		{"magic at cast speed 333", sleepHit, 333, 300, false, 4000 * time.Millisecond},
		{"magic at cast speed 500, truncated", sleepHit, 500, 300, false, 2664 * time.Millisecond},
		{"physical at attack speed 666", physHit, 333, 666, false, 750 * time.Millisecond},
		{"physical takes no spiritshot", physHit, 333, 666, true, 750 * time.Millisecond},
		{"unknown skill", 4242, 333, 333, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := refRig(t, 300)
			r.w.Self.CastSpd, r.w.Self.PAtkSpd = tt.castSpd, tt.atkSp
			if tt.shot {
				carry(r, 5, 3947, 100)
				r.w.Apply(botclient.ExAutoSoulShot{TemplateID: 3947, Enabled: true}, t0)
			}
			if got := r.p.hitTime(tt.skill); got != tt.want {
				t.Errorf("hit time %v, want %v", got, tt.want)
			}
		})
	}
}

// TestWalkTime: how long the bot runs before its cast reaches player id: none in
// range or for a skill cast with no approach, else the gap over its run speed,
// and unknown without a run speed.
func TestWalkTime(t *testing.T) {
	tests := []struct {
		name  string
		skill int32
		dist  int32
		run   int32
		want  time.Duration
		ok    bool
	}{
		{"in range", windStrike, 500, 100, 0, true},
		{"out of range: the gap over the run speed", windStrike, 1000, 100, 3820 * time.Millisecond, true},
		{"a skill cast with no approach", deflect, 5000, 100, 0, true},
		{"no run speed known", windStrike, 1000, 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := refRig(t, tt.dist)
			r.w.Self.RunSpeed = tt.run
			got, ok := r.p.walkTime(foeID, tt.skill, t0)
			if ok != tt.ok || got != tt.want {
				t.Errorf("walkTime = %v %v, want %v %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}
