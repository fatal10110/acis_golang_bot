package servitor

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// summoner is a rig of the summoner row knowing every skill of it, out of
// combat at full MP, carrying items, the gate run.
func summoner(t *testing.T, known []int32, items ...botclient.Item) *rig {
	t.Helper()
	r := newRig(t, summonerKit, true, known...)
	r.carry(items...)
	r.s.Gate(t0)
	return r
}

// serverTick is the server's lifetime tick (summon/lifetime.go Tick), copied as
// the reference the prediction is checked against: remaining loses cost,
// expired below 0, and an upkeep is due when the tick takes remaining from
// above next to at or below it, next then moving one step down.
func serverTick(remaining, next, total, steps, cost int64) (int64, int64, bool, bool) {
	old := remaining
	remaining -= cost
	if remaining < 0 {
		return remaining, next, true, false
	}
	if remaining <= next && old > next {
		return remaining, next - total/(steps+1), false, true
	}
	return remaining, next, false, false
}

// TestUpkeepNext checks the predicted next checkpoint against fixed vectors and
// against the server's tick over full lives: steps+1 payments, the last at
// remaining 0 (docs/servitors.md section 3).
func TestUpkeepNext(t *testing.T) {
	for _, tt := range []struct {
		remaining, total int64
		steps            int32
		want             int64
		ok               bool
	}{
		{1200000, 1200000, 14, 1120000, true}, // InitialNextConsumeTime
		{1120001, 1200000, 14, 1120000, true},
		{1120000, 1200000, 14, 1040000, true}, // paid on the tick that reached it
		{80000, 1200000, 14, 0, true},         // the last step
		{1, 1200000, 14, 0, true},
		{0, 1200000, 14, 0, false}, // past the last payment
		{10000, 10000, 1, 5000, true},
		{5000, 10000, 1, 0, true},
		{1200000, 1200000, 0, 0, false}, // no steps (Kat the Cat levels 1 and 2)
		{1200000, 1200000, 6, 1028572, true},
		{171432, 1200000, 6, 4, true}, // 7 does not divide the total: the last at 4
	} {
		got, ok := upkeepNext(tt.remaining, tt.total, tt.steps)
		if got != tt.want || ok != tt.ok {
			t.Errorf("upkeepNext(%d, %d, %d) = %d, %v; want %d, %v", tt.remaining, tt.total, tt.steps, got, ok, tt.want, tt.ok)
		}
	}
	for _, tt := range []struct {
		name                string
		total, steps, cost  int64
		payments, lastAtRem int64
	}{
		{"Kai at combat cost", 1200000, 14, 1000, 15, 0},
		{"Kai idle", 1200000, 14, 500, 15, 0},
		{"server test vector", 10000, 1, 2000, 2, 0},
		{"Dark Panther", 1200000, 4, 1000, 5, 0},
		{"seven checkpoints", 1200000, 6, 1000, 7, 4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			remaining, next := tt.total, tt.total-tt.total/(tt.steps+1) // InitialNextConsumeTime
			payments, last := int64(0), int64(-1)
			for {
				if want, ok := upkeepNext(remaining, tt.total, int32(tt.steps)); ok && want != next {
					t.Fatalf("at %d: upkeepNext %d, the server's next %d", remaining, want, next)
				}
				var expired, due bool
				remaining, next, expired, due = serverTick(remaining, next, tt.total, tt.steps, tt.cost)
				if expired {
					break
				}
				if due {
					payments++
					last = remaining
				}
			}
			if payments != tt.payments || last > tt.lastAtRem {
				t.Errorf("%d payments, the last at %d; want %d, the last at %d", payments, last, tt.payments, tt.lastAtRem)
			}
		})
	}
}

// TestGate checks the summon the gate opens: the kit's first summon the bot
// knows whose crystals for the cast plus one upkeep step it carries, the
// Crystal D fallback with Crystal D only, never one of an XP penalty of 0.5 or
// more, none for a kit without Summons.
func TestGate(t *testing.T) {
	kai, kat := datapack.SkillRef{ID: skillSummonKai, Level: 1}, datapack.SkillRef{ID: skillSummonKat, Level: 1}
	for _, tt := range []struct {
		name   string
		kit    botclient.ClassKit
		skills []int32
		items  []botclient.Item
		want   datapack.SkillRef
	}{
		{"cast plus one step", summonerKit, allSkills, []botclient.Item{stack(crystalC, 2)}, kai},
		{"the cast only", summonerKit, allSkills, []botclient.Item{stack(crystalC, 1)}, datapack.SkillRef{}},
		{"Crystal D fallback", summonerKit, allSkills, []botclient.Item{stack(crystalD, 6)}, kat},
		{"own summon first", summonerKit, allSkills, []botclient.Item{stack(crystalC, 2), stack(crystalD, 6)}, kai},
		{"too few Crystal D, never Mew", summonerKit, allSkills, []botclient.Item{stack(crystalD, 5)}, datapack.SkillRef{}},
		{"unknown summon", summonerKit, []int32{skillSummonKat}, []botclient.Item{stack(crystalC, 9)}, datapack.SkillRef{}},
		{"no Summons in the kit", botclient.ClassKit{}, allSkills, []botclient.Item{stack(crystalC, 9), stack(crystalD, 9)}, datapack.SkillRef{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.kit, true, tt.skills...)
			r.carry(tt.items...)
			if r.s.Ready() != (datapack.SkillRef{}) {
				t.Fatal("ready before the gate ran")
			}
			r.s.Gate(t0)
			if got := r.s.Ready(); got != tt.want {
				t.Errorf("Ready = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestRuleSummon checks when the summon rule casts the summon: no servitor out
// (a dead one stays until its PetDelete), out of combat and unattacked, with
// the MP of the cast, one cast per summonRetry.
func TestRuleSummon(t *testing.T) {
	for _, tt := range []struct {
		name  string
		setup func(r *rig)
		at    time.Duration
		want  bool
	}{
		{name: "nothing out", want: true},
		{name: "servitor out", setup: func(r *rig) { r.out(kaiInfo(1000)) }},
		{name: "dead servitor before its PetDelete", setup: func(r *rig) {
			r.out(kaiInfo(1000))
			r.w.Apply(botclient.Die{ObjectID: kaiServitor}, t0)
		}},
		{name: "after its PetDelete", want: true, setup: func(r *rig) {
			r.out(kaiInfo(1000))
			r.w.Apply(botclient.Die{ObjectID: kaiServitor}, t0)
			r.w.Apply(botclient.PetDelete{SummonType: botclient.SummonServitor, ObjectID: kaiServitor}, t0)
		}},
		{name: "in combat", setup: func(r *rig) { r.w.Self.InCombat = true }},
		{name: "attacked", setup: func(r *rig) {
			r.w.Apply(botclient.Attack{AttackerID: npcID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, t0)
		}},
		{name: "short of MP", setup: func(r *rig) { r.w.Self.MP = 60 }},
		{name: "no crystals", setup: func(r *rig) {
			r.carry()
			r.s.Gate(t0)
		}},
		{name: "skill held", setup: func(r *rig) { r.w.HoldSkill(skillSummonKai, at(time.Minute)) }},
		{name: "within summonRetry", setup: func(r *rig) { r.s.upkeep.summonAt = t0 }, at: summonRetry - time.Second},
		{name: "after summonRetry", setup: func(r *rig) { r.s.upkeep.summonAt = t0 }, at: summonRetry, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := summoner(t, allSkills, stack(crystalC, 2))
			if tt.setup != nil {
				tt.setup(r)
			}
			a, ok := r.s.RuleSummon(at(tt.at))
			if got := is(a, ok, castFrame(skillSummonKai)); got != tt.want {
				t.Fatalf("RuleSummon = %v (%v), want the summon cast %v", ok, a.Kind(), tt.want)
			}
		})
	}
}

// TestRuleSummonCombatOff: with combat off no cast is ready, so the rule never
// matches (a match with no frame would hold the turn).
func TestRuleSummonCombatOff(t *testing.T) {
	r := newRig(t, summonerKit, false, allSkills...)
	r.carry(stack(crystalC, 2))
	r.s.Gate(t0)
	if r.s.Ready() == (datapack.SkillRef{}) {
		t.Fatal("the gate is shut")
	}
	if a, ok := r.s.RuleSummon(at(time.Second)); ok {
		t.Fatalf("RuleSummon %v with combat off", a.Kind())
	}
}

// TestSummonFlow plays a servitor's death: the bot summons, records the cast,
// sends no second summon while the dead servitor's corpse stands, and summons
// again after its PetDelete and summonRetry.
func TestSummonFlow(t *testing.T) {
	r := summoner(t, allSkills, stack(crystalC, 4))
	a, ok := r.s.RuleSummon(at(time.Second))
	if !is(a, ok, castFrame(skillSummonKai)) || a.Object() != selfID {
		t.Fatalf("RuleSummon = %v % x on %d, want the summon on itself", ok, a.Payload(), a.Object())
	}
	r.send(a, at(time.Second))
	r.c.CastAnswered()
	r.w.HoldSkill(skillSummonKai, time.Time{})
	r.w.Apply(kaiInfo(1000), at(17*time.Second))
	r.w.Apply(botclient.Die{ObjectID: kaiServitor}, at(60*time.Second))
	if a, ok := r.s.RuleSummon(at(61 * time.Second)); ok {
		t.Fatalf("summoned %v over the dead servitor's corpse", a.Kind())
	}
	r.w.Apply(botclient.PetDelete{SummonType: botclient.SummonServitor, ObjectID: kaiServitor}, at(67*time.Second))
	if a, ok := r.s.RuleSummon(at(68 * time.Second)); !is(a, ok, castFrame(skillSummonKai)) {
		t.Fatalf("RuleSummon after PetDelete = %v, want the summon", ok)
	}
}

// TestHeal checks Servitor Heal: under ServitorHealHP out of combat, in combat
// only under half of it, in its range, known.
func TestHeal(t *testing.T) {
	for _, tt := range []struct {
		name   string
		hp     int32
		combat bool
		setup  func(r *rig)
		want   bool
	}{
		{name: "under half, out of combat", hp: 400, want: true},
		{name: "above half", hp: 600},
		{name: "under half in combat", hp: 400, combat: true},
		{name: "under a quarter in combat", hp: 200, combat: true, want: true},
		{name: "out of range", hp: 200, setup: func(r *rig) { r.w.Servitor.Pos = botclient.Point{X: 700} }},
		{name: "heal unknown", hp: 200, setup: func(r *rig) { delete(r.w.Skills, skillServitorHeal) }},
		{name: "no heal in the kit", hp: 200, setup: func(r *rig) { r.kit.ServitorHeal = 0 }},
		{name: "dead servitor", hp: 200, setup: func(r *rig) { r.w.Apply(botclient.Die{ObjectID: kaiServitor}, t0) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := summoner(t, allSkills)
			r.out(kaiInfo(tt.hp))
			r.w.Self.InCombat = tt.combat
			if tt.setup != nil {
				tt.setup(r)
			}
			a, ok := r.s.RuleServitor(at(time.Second))
			if got := is(a, ok, castFrame(skillServitorHeal)); got != tt.want {
				t.Fatalf("RuleServitor = %v (%v), want Servitor Heal %v", ok, a.Kind(), tt.want)
			}
			if tt.want && a.Object() != kaiServitor {
				t.Errorf("the heal goes on %d, want the servitor", a.Object())
			}
		})
	}
}

// TestBuffs checks the servitor buffs: each goes on a new servitor, once per
// buffRetry while its cast never started, again once its 1200 s from its cast's
// start run out within RebuffBefore, and afresh on the next servitor.
func TestBuffs(t *testing.T) {
	pdef, haste := castFrame(skillServitorPDef), castFrame(skillServitorHast)
	r := summoner(t, allSkills)
	r.out(kaiInfo(1000))
	rebuff := func(d time.Duration) []byte {
		t.Helper()
		a, ok := r.s.Buff(at(d))
		if !ok {
			return nil
		}
		return a.Payload()
	}
	cast := func(d time.Duration, skill int32, started bool) {
		t.Helper()
		a := castOf(skill, kaiServitor)
		r.send(a, at(d))
		r.c.CastAnswered()
		r.w.HoldSkill(skill, time.Time{})
		if started {
			r.s.BuffStarted(facts.OwnCastAnswered{Use: botclient.MagicSkillUse{CasterID: selfID, TargetID: kaiServitor, SkillID: skill, Level: 1, HitTime: 4 * time.Second}}, at(d))
		}
	}
	if got := rebuff(time.Second); !slices.Equal(got, pdef) {
		t.Fatalf("first buff % x, want Servitor Physical Shield", got)
	}
	cast(time.Second, skillServitorPDef, true)
	if got := rebuff(10 * time.Second); !slices.Equal(got, haste) {
		t.Fatalf("second buff % x, want Servitor Haste", got)
	}
	cast(10*time.Second, skillServitorHast, false) // refused: its cast never started
	if got := rebuff(20 * time.Second); got != nil {
		t.Fatalf("within buffRetry: % x, want none", got)
	}
	if got := rebuff(10*time.Second + buffRetry); !slices.Equal(got, haste) {
		t.Fatalf("after buffRetry % x, want Servitor Haste again", got)
	}
	cast(10*time.Second+buffRetry, skillServitorHast, true)
	expiry := time.Second + defaultBuffTime - r.p.RebuffBefore
	if got := rebuff(expiry - time.Second); got != nil {
		t.Fatalf("before expiry: % x, want none", got)
	}
	if got := rebuff(expiry); !slices.Equal(got, pdef) {
		t.Fatalf("at expiry % x, want Servitor Physical Shield again", got)
	}
	// A new servitor has none of the buffs.
	r.w.Apply(botclient.PetDelete{SummonType: botclient.SummonServitor, ObjectID: kaiServitor}, at(time.Minute))
	next := kaiInfo(1000)
	next.ObjectID = kaiServitor + 1
	r.w.Apply(next, at(2*time.Minute))
	if got := rebuff(2*time.Minute + time.Second); !slices.Equal(got, pdef) {
		t.Fatalf("new servitor % x, want Servitor Physical Shield", got)
	}
}

// TestBuffCanceled checks a servitor buff cast canceled before it hits (the
// bot's own MagicSkillCanceled) is due again after buffRetry, while a cancel
// after the buff's hit time, or another caster's, leaves the buff counted.
func TestBuffCanceled(t *testing.T) {
	pdef := castFrame(skillServitorPDef)
	for _, tt := range []struct {
		name     string
		caster   int32
		cancelAt time.Duration
		due      bool
	}{
		{name: "canceled in flight", caster: selfID, cancelAt: 2 * time.Second, due: true},
		{name: "canceled after its hit time", caster: selfID, cancelAt: 6 * time.Second},
		{name: "another caster's cancel", caster: npcID, cancelAt: 2 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := summoner(t, allSkills)
			r.out(kaiInfo(1000))
			r.send(castOf(skillServitorPDef, kaiServitor), at(time.Second))
			r.c.CastAnswered()
			r.w.HoldSkill(skillServitorPDef, time.Time{})
			r.s.BuffStarted(facts.OwnCastAnswered{Use: botclient.MagicSkillUse{
				CasterID: selfID, TargetID: kaiServitor, SkillID: skillServitorPDef, Level: 1, HitTime: 4 * time.Second,
			}}, at(time.Second))
			r.s.BuffCanceled(botclient.MagicSkillCanceled{CasterID: tt.caster}, at(tt.cancelAt))
			a, ok := r.s.Buff(at(time.Second + buffRetry))
			if got := is(a, ok, pdef); got != tt.due {
				t.Fatalf("Servitor Physical Shield due after buffRetry = %v, want %v", got, tt.due)
			}
		})
	}
}

// TestUpkeepBlocks checks the pull gate: no new pull while the servitor's next
// checkpoint is due within upkeepHorizon and the bot cannot pay it.
func TestUpkeepBlocks(t *testing.T) {
	const total = 1200 * time.Second
	for _, tt := range []struct {
		name      string
		remaining time.Duration
		crystals  int32
		lifetime  bool
		want      bool
	}{
		{name: "due, unpaid", remaining: 1120*time.Second + upkeepHorizon, lifetime: true, want: true},
		{name: "due, paid", remaining: 1120*time.Second + upkeepHorizon, crystals: 1, lifetime: true},
		{name: "not due", remaining: 1120*time.Second + upkeepHorizon + time.Second, lifetime: true},
		{name: "last step due", remaining: 10 * time.Second, lifetime: true, want: true},
		{name: "checkpoint just paid", remaining: 1120 * time.Second, lifetime: true},
		{name: "before the first lifetime bar"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var items []botclient.Item
			if tt.crystals > 0 {
				items = append(items, stack(crystalC, tt.crystals))
			}
			r := summoner(t, allSkills, items...)
			r.out(kaiInfo(1000))
			if tt.lifetime {
				r.w.Apply(botclient.SetSummonRemainTime{Total: total, Remaining: tt.remaining}, t0)
			}
			if got := r.s.UpkeepBlocks(); got != tt.want {
				t.Fatalf("UpkeepBlocks = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestFreshPull checks a target is fresh while nobody on the bot's side has
// engaged it: it hits neither the bot nor the servitor, the bot opened on it
// not, the servitor fights it not.
func TestFreshPull(t *testing.T) {
	hitBot := botclient.Attack{AttackerID: npcID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}
	hitServitor := botclient.Attack{AttackerID: npcID, Hits: []botclient.AttackHit{{TargetID: kaiServitor, Damage: 5}}}
	for _, tt := range []struct {
		name  string
		setup func(r *rig, now time.Time)
		want  bool
	}{
		{name: "fresh monster", want: true},
		{name: "attacker", setup: func(r *rig, now time.Time) { r.w.Apply(hitBot, now) }},
		{name: "hits the servitor", setup: func(r *rig, now time.Time) { r.w.Apply(hitServitor, now) }},
		{name: "the servitor fights it", setup: func(r *rig, now time.Time) { r.w.Apply(strikeAt(kaiServitor, npcID), now) }},
		{name: "the bot opened on it", setup: func(r *rig, now time.Time) {
			var a Action
			a.SetKind(botclient.ActAttack)
			a.SetObject(npcID)
			r.c.AttackSent(a, now)
		}},
		{name: "it hit the servitor long ago", want: true, setup: func(r *rig, now time.Time) {
			r.w.Apply(hitServitor, now.Add(-botclient.AttackerWindow-time.Second))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := summoner(t, allSkills)
			r.out(kaiInfo(1000))
			now := at(time.Minute)
			if tt.setup != nil {
				tt.setup(r, now)
			}
			if got := r.s.FreshPull(npcID, now); got != tt.want {
				t.Fatalf("FreshPull = %v, want %v", got, tt.want)
			}
		})
	}
}

func strikeAt(who, target int32) botclient.Attack {
	return botclient.Attack{AttackerID: who, Hits: []botclient.AttackHit{{TargetID: target}}}
}

// TestDeathWindow checks two servitor deaths within ServitorDeathWindow at the
// farmed spot mark it too hard, as the bot's own death does; deaths farther
// apart do not, nor one servitor's Die twice, nor a death away from a spot.
func TestDeathWindow(t *testing.T) {
	for _, tt := range []struct {
		name   string
		second time.Duration
		same   bool
		off    bool // no spot farmed
		avoid  int  // SpotPolicy.DeathAvoid
		want   int  // the spots' Died calls
	}{
		{name: "two within the window", second: 9 * time.Minute, avoid: 1, want: 1},
		{name: "two apart", second: 11 * time.Minute, avoid: 1},
		{name: "one servitor's Die twice", second: time.Minute, same: true, avoid: 1},
		{name: "no spot farmed", second: time.Minute, off: true, avoid: 1},
		{name: "no death avoid", second: time.Minute, avoid: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := summoner(t, allSkills)
			r.p.Spots.DeathAvoid = time.Duration(tt.avoid) * time.Hour
			r.farm = spots.Farm{Spot: 2, Held: !tt.off}
			die := func(id int32, d time.Duration) {
				t.Helper()
				info := kaiInfo(1000)
				info.ObjectID = id
				if r.w.Servitor == nil || r.w.Servitor.ObjectID != id {
					r.w.Apply(info, at(d))
				}
				r.s.Died(botclient.Die{ObjectID: id}, at(d))
			}
			die(kaiServitor, 2*time.Second)
			if r.diedN != 0 {
				t.Fatal("one servitor death gave the spot up")
			}
			second := kaiServitor + 1
			if tt.same {
				second = kaiServitor
			}
			die(second, 2*time.Second+tt.second)
			if r.diedN != tt.want {
				t.Fatalf("the spot was given up %d times, want %d", r.diedN, tt.want)
			}
		})
	}
}

// TestDeathAnotherSpot: the second death at another spot starts a count of its
// own.
func TestDeathAnotherSpot(t *testing.T) {
	r := summoner(t, allSkills)
	r.p.Spots.DeathAvoid = time.Hour
	r.farm = spots.Farm{Spot: 1, Beside: true}
	r.out(kaiInfo(1000))
	r.s.Died(botclient.Die{ObjectID: kaiServitor}, at(time.Second))
	r.farm = spots.Farm{Spot: 2, Held: true}
	next := kaiInfo(1000)
	next.ObjectID++
	r.out(next)
	r.s.Died(botclient.Die{ObjectID: next.ObjectID}, at(2*time.Second))
	if r.diedN != 0 {
		t.Fatalf("deaths at two spots gave up %d", r.diedN)
	}
}

// TestLife checks a summon counts one full life, the cast and its steps+1
// checkpoints.
func TestLife(t *testing.T) {
	r := summoner(t, []int32{skillSummonKai, skillSummonMew})
	// Kai level 1: a 1 C cast and 15 steps of 1 C.
	if got, want := r.s.Life(skillSummonKai), []Reagent{{crystalC, 1}, {crystalC, 15}}; !slices.Equal(got, want) {
		t.Errorf("Life(Kai) = %v, want %v", got, want)
	}
	// Mew pays a cast and no upkeep.
	if got, want := r.s.Life(skillSummonMew), []Reagent{{crystalD, 1}}; !slices.Equal(got, want) {
		t.Errorf("Life(Mew) = %v, want %v", got, want)
	}
	if got := r.s.Life(skillSummonKat); got != nil {
		t.Errorf("Life of a skill the bot lacks = %v, want none", got)
	}
}

// TestNoSummonRows checks a row without Summons (every row before #761, D24)
// neither summons nor heals or buffs a servitor, nor gates its pulls, crystals
// and skills carried.
func TestNoSummonRows(t *testing.T) {
	r := newRig(t, botclient.ClassKit{}, true, allSkills...)
	r.carry(stack(crystalC, 9), stack(crystalD, 9))
	r.s.Gate(t0)
	if r.s.Ready() != (datapack.SkillRef{}) {
		t.Fatalf("Ready = %v, want none", r.s.Ready())
	}
	if a, ok := r.s.RuleSummon(at(time.Second)); ok {
		t.Fatalf("RuleSummon = %v, want none", a.Kind())
	}
	r.out(kaiInfo(200))
	r.w.Apply(botclient.SetSummonRemainTime{Total: 1200 * time.Second, Remaining: time.Second}, t0)
	if a, ok := r.s.RuleServitor(at(time.Second)); ok {
		t.Fatalf("RuleServitor = %v, want none", a.Kind())
	}
	if a, ok := r.s.Buff(at(time.Second)); ok {
		t.Fatalf("Buff = %v, want none", a.Kind())
	}
	if r.s.UpkeepBlocks() {
		t.Fatal("UpkeepBlocks without a kit summon")
	}
}

// TestUpkeepSentRecords: a summon cast sent starts summonRetry, a servitor buff
// cast sent starts buffRetry for its servitor only, any other cast nothing.
func TestUpkeepSentRecords(t *testing.T) {
	r := summoner(t, allSkills)
	r.out(kaiInfo(1000))
	r.s.UpkeepSent(castOf(windStrike, npcID), at(time.Second))
	if !r.s.upkeep.summonAt.IsZero() || len(r.s.upkeep.buffSent) != 0 {
		t.Fatal("another skill's cast left a record")
	}
	r.s.UpkeepSent(castOf(skillSummonKai, selfID), at(time.Second))
	if !r.s.upkeep.summonAt.Equal(at(time.Second)) {
		t.Errorf("summonAt = %v", r.s.upkeep.summonAt)
	}
	r.s.UpkeepSent(castOf(skillServitorPDef, kaiServitor), at(2*time.Second))
	if got := r.s.upkeep.buffSent[buffKey{kaiServitor, skillServitorPDef}]; !got.Equal(at(2 * time.Second)) {
		t.Errorf("buffSent = %v", got)
	}
}

// TestPetLogsOnce: a pet that is no servitor is logged once a session.
func TestPetLogsOnce(t *testing.T) {
	r := summoner(t, allSkills)
	r.s.Pet(botclient.PetInfo{SummonType: botclient.SummonServitor})
	if r.s.petLogged {
		t.Fatal("a servitor's window is logged as a pet's")
	}
	r.s.Pet(botclient.PetInfo{SummonType: botclient.SummonServitor + 1})
	if !r.s.petLogged {
		t.Fatal("a pet's window is not logged")
	}
}
