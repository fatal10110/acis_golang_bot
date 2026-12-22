package corpse

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

type Pt = botclient.Point

// TestWindow checks the corpse window per template corpse time: a corpse at
// the bot's feet takes the summon until half its corpse time less margin and
// frameDelay, then it is out of reach, and gone once half its corpse time has
// passed.
func TestWindow(t *testing.T) {
	for _, tt := range []struct {
		name string
		ct   time.Duration
		half time.Duration
	}{
		{"default 7 s", 0, 3500 * time.Millisecond},
		{"template 20 s", 20 * time.Second, 10 * time.Second},
		{"template 4 s", 4 * time.Second, 2 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, necromancer, tt.ct, allCorpse...)
			dead := at(time.Second)
			r.kill(mobA, Pt{X: 30}, dead)
			last := tt.half - margin - frameDelay
			if s, id := r.cast(dead.Add(last - time.Millisecond)); s != skillSummonCursedMan || id != mobA {
				t.Fatalf("just inside the window: cast %d on %#x, want the summon on the corpse", s, id)
			}
			if s, id := r.cast(dead.Add(last)); id != 0 {
				t.Fatalf("at the margin: cast %d on %#x, want none", s, id)
			}
			r.k.prune(dead.Add(tt.half))
			if len(r.k.corpses) != 0 {
				t.Fatalf("corpses %v after half the corpse time, want none", r.k.corpses)
			}
		})
	}
}

// TestReach checks the reach arithmetic: distance - cast range - both collision
// radii against the run speed times what is left of the window, at the death
// and later; the drain's 400 range reaches farther than the summon's 40.
func TestReach(t *testing.T) {
	// The window less the margins at the death: 3.5 - 0.5 - 0.25 = 2.75 s, 550
	// units at 200 a second.
	for _, tt := range []struct {
		name   string
		x      int32
		radius float64
		after  time.Duration
		skill  int32
		want   bool
	}{
		{"summon at 590", 590, 0, 0, skillSummonCursedMan, true},
		{"summon at 591", 591, 0, 0, skillSummonCursedMan, false},
		{"collision radii count", 609, 10, 0, skillSummonCursedMan, true},
		{"collision radii count, one past", 610, 10, 0, skillSummonCursedMan, false},
		{"a second later: 350 units", 390, 0, time.Second, skillSummonCursedMan, true},
		{"a second later, one past", 391, 0, time.Second, skillSummonCursedMan, false},
		{"drain at 950", 950, 0, 0, skillCorpseLifeDrain, true},
		{"drain at 951", 951, 0, 0, skillCorpseLifeDrain, false},
		{"inside cast range past the window's margins", 20, 0, 2750 * time.Millisecond, skillCorpseLifeDrain, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, necromancer, 0, allCorpse...)
			dead := at(time.Second)
			r.feed(botclient.NPCInfo{ObjectID: mobA, NPCID: npcID, Attackable: true, Pos: Pt{X: tt.x}, CollisionRadius: tt.radius}, t0)
			if tt.radius > 0 {
				r.w.Self.CollisionRadius = 9
			}
			r.die(botclient.Die{ObjectID: mobA}, dead)
			c, ok := r.k.corpses[mobA]
			if !ok {
				t.Fatal("corpse not tracked")
			}
			if got := r.k.reaches(mobA, c, tt.skill, dead.Add(tt.after)); got != tt.want {
				t.Errorf("reaches = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPriority checks summon before drain before burst: the summon while no
// servitor stands and the crystals are carried, Summon Cursed Man before Summon
// Reanimated Man; the drain under the 70 % sustain bound; Corpse Burst with two
// attackers around the corpse and no other monster.
func TestPriority(t *testing.T) {
	const kai = int32(0x10000888)
	servitor := botclient.PetInfo{
		SummonType: botclient.SummonServitor, ObjectID: kai, TemplateID: 14207, Level: 42,
		Pos: Pt{X: 50, Y: 50}, CurHP: 1000, MaxHP: 1000, CurMP: 300, MaxMP: 300,
	}
	burstScene := func(r *rig) {
		r.mob(mobA, Pt{X: 30})
		r.mob(mobC, Pt{X: -30})
		r.hitByTwo(mobA, mobC)
		r.w.Self.HP = 90
	}
	for _, tt := range []struct {
		name   string
		skills []int32
		setup  func(r *rig, now time.Time)
		want   int32
	}{
		{name: "summon: cursed man first", skills: allCorpse, want: skillSummonCursedMan},
		{name: "summon: reanimated man before 56", skills: []int32{skillSummonReanimatedMan, skillCorpseLifeDrain}, want: skillSummonReanimatedMan},
		{name: "summon while hurt", skills: allCorpse, setup: func(r *rig, _ time.Time) { r.w.Self.HP = 30 }, want: skillSummonCursedMan},
		{name: "servitor out: drain under 70 %", skills: allCorpse, setup: func(r *rig, _ time.Time) {
			r.w.Apply(servitor, t0)
			r.w.Self.HP = 65
		}, want: skillCorpseLifeDrain},
		{name: "dead servitor before its PetDelete: no summon", skills: allCorpse, setup: func(r *rig, _ time.Time) {
			r.w.Apply(servitor, t0)
			r.w.Servitor.Dead = true
			r.w.Self.HP = 65
		}, want: skillCorpseLifeDrain},
		{name: "no crystals: drain", skills: allCorpse, setup: func(r *rig, _ time.Time) {
			r.carry()
			r.w.Self.HP = 65
		}, want: skillCorpseLifeDrain},
		{name: "summons cool: drain", skills: allCorpse, setup: func(r *rig, now time.Time) {
			r.w.HoldSkill(skillSummonCursedMan, now.Add(time.Minute))
			r.w.HoldSkill(skillSummonReanimatedMan, now.Add(time.Minute))
			r.w.Self.HP = 65
		}, want: skillCorpseLifeDrain},
		{name: "summon MP short: drain", skills: allCorpse, setup: func(r *rig, _ time.Time) {
			r.w.Self.MP = 20
			r.w.Self.HP = 65
		}, want: skillCorpseLifeDrain},
		{name: "at 70 %: no drain", skills: allCorpse, setup: func(r *rig, _ time.Time) {
			r.w.Apply(servitor, t0)
			r.w.Self.HP = 70
		}},
		{name: "two attackers: burst", skills: allCorpse, setup: func(r *rig, _ time.Time) {
			r.w.Apply(servitor, t0)
			burstScene(r)
		}, want: skillCorpseBurst},
		{name: "one attacker: no burst", skills: allCorpse, setup: func(r *rig, _ time.Time) {
			r.w.Apply(servitor, t0)
			r.mob(mobA, Pt{X: 30})
			r.w.Self.HP = 90
			r.w.Apply(botclient.Attack{AttackerID: mobA, Pos: Pt{X: 30}, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 10}}}, t0)
		}},
		{name: "another monster in the burst: none", skills: allCorpse, setup: func(r *rig, _ time.Time) {
			r.w.Apply(servitor, t0)
			burstScene(r)
			r.mob(0x20000099, Pt{X: 100})
		}},
		{name: "a player in the burst: none", skills: allCorpse, setup: func(r *rig, _ time.Time) {
			r.w.Apply(servitor, t0)
			burstScene(r)
			r.feed(botclient.CharInfo{ObjectID: 0x30000001, Name: "foe", Pos: Pt{X: 100}, PvPFlag: 1, CollisionRadius: 9}, t0)
		}},
		{name: "no corpse skills known: none", skills: nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, necromancer, 0, tt.skills...)
			now := at(time.Second)
			// The corpse lies 60 off the bot, between mobA (30) and mobC (-30)
			// of the burst scene.
			r.kill(mobB, Pt{Y: 60}, now)
			if tt.setup != nil {
				tt.setup(r, now)
			}
			s, id := r.cast(now)
			if s != tt.want || (tt.want != 0) != (id == mobB) {
				t.Errorf("cast %d on %#x, want %d on the corpse", s, id, tt.want)
			}
		})
	}
}

// TestNearest checks the rule takes the nearest corpse in reach.
func TestNearest(t *testing.T) {
	r := newRig(t, necromancer, 0, allCorpse...)
	now := at(time.Second)
	r.kill(mobB, Pt{X: 200}, now)
	r.kill(mobC, Pt{X: -100}, now)
	if s, id := r.cast(now); s != skillSummonCursedMan || id != mobC {
		t.Fatalf("cast %d on %#x, want the summon on the nearer corpse %#x", s, id, mobC)
	}
}

// TestSpoiledExcluded checks the rule never takes a corpse the bot spoiled
// (swept or not: the sweep comes first) or anyone spoiled (Die.Sweepable: a
// party member's sweep comes first), and takes one whose Spoil the bot saw
// resisted.
func TestSpoiledExcluded(t *testing.T) {
	const (
		resisted, success, taken = 139, 612, 357
	)
	for _, tt := range []struct {
		name      string
		mark      int32
		sweepable bool
		want      bool
	}{
		{name: "spoiled by the bot", mark: success, sweepable: true},
		{name: "spoiled by the bot, nothing to sweep", mark: success},
		{name: "spoiled by another", mark: taken},
		{name: "spoiled by a party member", sweepable: true},
		{name: "spoil resisted", mark: resisted, want: true},
		{name: "not spoiled", want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, necromancer, 0, allCorpse...)
			r.mob(mobA, Pt{X: 30})
			if tt.mark != 0 {
				r.spoilMark(mobA, tt.mark, t0)
			}
			now := at(time.Second)
			r.die(botclient.Die{ObjectID: mobA, Sweepable: tt.sweepable}, now)
			if _, got := r.k.corpses[mobA]; got != tt.want {
				t.Fatalf("corpse tracked %v, want %v", got, tt.want)
			}
			if _, id := r.cast(now); (id == mobA) != tt.want {
				t.Fatalf("cast on %#x, want a cast on the corpse %v", id, tt.want)
			}
		})
	}
}

// TestUntracked checks what a Die leaves untracked: a monster of a template
// with no corpse time, a summon, a player, and any monster of a row with no
// corpse casts.
func TestUntracked(t *testing.T) {
	now := at(time.Second)
	t.Run("no corpse time", func(t *testing.T) {
		r := newRig(t, necromancer, 0, allCorpse...)
		r.feed(botclient.NPCInfo{ObjectID: mobA, NPCID: npcNoCorpseTime, Attackable: true, Pos: Pt{X: 30}}, t0)
		r.die(botclient.Die{ObjectID: mobA}, now)
		if len(r.k.corpses) != 0 {
			t.Fatalf("corpses %v, want none", r.k.corpses)
		}
	})
	t.Run("unknown template: the default window", func(t *testing.T) {
		r := newRig(t, necromancer, 0, allCorpse...)
		r.feed(botclient.NPCInfo{ObjectID: mobA, NPCID: 99, Attackable: true, Pos: Pt{X: 30}}, t0)
		// Template 99 is unknown to the travel map: the 7 s default, tracked.
		r.die(botclient.Die{ObjectID: mobA}, now)
		if len(r.k.corpses) != 1 {
			t.Fatalf("corpses %v, want the default window", r.k.corpses)
		}
	})
	t.Run("summon", func(t *testing.T) {
		r := newRig(t, necromancer, 0, allCorpse...)
		r.feed(botclient.NPCInfo{ObjectID: mobA, NPCID: npcID, Attackable: true, Summon: true, Pos: Pt{X: 30}}, t0)
		r.die(botclient.Die{ObjectID: mobA}, now)
		if len(r.k.corpses) != 0 {
			t.Fatalf("corpses %v, want none", r.k.corpses)
		}
	})
	t.Run("not attackable", func(t *testing.T) {
		r := newRig(t, necromancer, 0, allCorpse...)
		r.feed(botclient.NPCInfo{ObjectID: mobA, NPCID: npcID, Pos: Pt{X: 30}}, t0)
		r.die(botclient.Die{ObjectID: mobA}, now)
		if len(r.k.corpses) != 0 {
			t.Fatalf("corpses %v, want none", r.k.corpses)
		}
	})
	t.Run("player", func(t *testing.T) {
		r := newRig(t, necromancer, 0, allCorpse...)
		r.feed(botclient.CharInfo{ObjectID: 0x30000001, Name: "foe", Pos: Pt{X: 30}}, t0)
		r.die(botclient.Die{ObjectID: 0x30000001}, now)
		if len(r.k.corpses) != 0 {
			t.Fatalf("corpses %v, want none", r.k.corpses)
		}
	})
	t.Run("a row with no corpse casts", func(t *testing.T) {
		r := newRig(t, botclient.ClassKit{}, 0, skillBlaze)
		r.kill(mobA, Pt{X: 30}, now)
		if len(r.k.corpses) != 0 {
			t.Fatalf("corpses %v, want none", r.k.corpses)
		}
		if _, ok := r.k.Rule(now); ok {
			t.Fatal("corpse rule took the turn")
		}
	})
}

// TestRefusedDrop checks the server's refusal of a corpse cast in flight: 1247
// (too old) and 109 (no corpse) drop the corpse, and 1247 ends the cast in
// flight and lifts the send's hold so the next corpse is tried at once; the same
// message with no corpse cast in flight drops nothing.
func TestRefusedDrop(t *testing.T) {
	const notEnoughMP = 24
	for _, tt := range []struct {
		name    string
		msg     int32
		pending bool
		drop    bool
	}{
		{"too old in flight", msgCorpseTooOld, true, true},
		{"no corpse in flight", msgInvalidTarget, true, true},
		{"too old, nothing in flight", msgCorpseTooOld, false, false},
		{"another refusal", notEnoughMP, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, necromancer, 0, allCorpse...)
			now := at(time.Second)
			r.kill(mobA, Pt{X: 30}, now)
			r.kill(mobB, Pt{X: -40}, now)
			r.w.Target = mobA
			a, ok := r.k.Rule(now)
			if !ok || a.Kind() != botclient.ActCast || a.Skill() != skillSummonCursedMan || a.Object() != mobA {
				t.Fatalf("Rule = kind %d skill %d object %#x ok %v, want the summon on the nearer corpse", a.Kind(), a.Skill(), a.Object(), ok)
			}
			r.send(a, now)
			refused := now.Add(100 * time.Millisecond)
			if !tt.pending {
				refused = now.Add(castTimeout + time.Millisecond)
			}
			r.k.Message(botclient.SystemMessage{ID: tt.msg}, refused)
			if _, kept := r.k.corpses[mobA]; kept == tt.drop {
				t.Fatalf("corpse kept %v, want dropped %v", kept, tt.drop)
			}
			if tt.msg != msgCorpseTooOld || !tt.pending {
				return
			}
			if r.c.CastPending(refused) {
				t.Fatal("cast still in flight after 1247")
			}
			if !r.w.SkillReady(skillSummonCursedMan, refused) {
				t.Fatal("the send's hold of the summon stays after 1247")
			}
			a, _ = r.k.Rule(refused)
			if a.Kind() != botclient.ActSelect || a.Object() != mobB {
				t.Fatalf("after 1247: kind %d object %#x, want the next corpse selected", a.Kind(), a.Object())
			}
		})
	}
}

// TestRefusedKeepsTheSkillsReuse checks 1247 lifts only the send's own hold: a
// longer hold of the skill (its reuse, set elsewhere) stays.
func TestRefusedKeepsTheSkillsReuse(t *testing.T) {
	r := newRig(t, necromancer, 0, allCorpse...)
	now := at(time.Second)
	r.kill(mobA, Pt{X: 30}, now)
	r.w.Target = mobA
	a, _ := r.k.Rule(now)
	r.send(a, now)
	r.w.HoldSkill(skillSummonCursedMan, now.Add(20*time.Second))
	r.k.Message(botclient.SystemMessage{ID: msgCorpseTooOld}, now.Add(100*time.Millisecond))
	if r.w.SkillReady(skillSummonCursedMan, now.Add(time.Second)) {
		t.Error("1247 lifted a hold that was not the send's own")
	}
}

// TestDropped checks a corpse is forgotten on its DeleteObject and on the bot's
// own corpse cast at it (the skill consumes it), and that a corpse cast at another
// object and the bot's other casts keep it.
func TestDropped(t *testing.T) {
	for _, tt := range []struct {
		name string
		do   func(r *rig)
		drop bool
	}{
		{"delete object", func(r *rig) { r.k.Forget(mobA) }, true},
		{"own corpse cast", func(r *rig) { r.answer(skillCorpseLifeDrain, mobA) }, true},
		{"own cast of the kit's corpse summon", func(r *rig) { r.answer(skillSummonReanimatedMan, mobA) }, true},
		{"own other cast", func(r *rig) { r.answer(skillBlaze, mobA) }, false},
		{"corpse cast at another object", func(r *rig) { r.answer(skillCorpseLifeDrain, mobB) }, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, necromancer, 0, allCorpse...)
			now := at(time.Second)
			r.kill(mobA, Pt{X: 30}, now)
			tt.do(r)
			if _, kept := r.k.corpses[mobA]; kept == tt.drop {
				t.Fatalf("corpse kept %v, want dropped %v", kept, tt.drop)
			}
		})
	}
}

// TestRuleSteps checks what the rule does before it casts: it stands a seated
// bot up, holds the turn while a cast is in flight, and selects the corpse when
// it is not the target.
func TestRuleSteps(t *testing.T) {
	for _, tt := range []struct {
		name     string
		setup    func(r *rig, now time.Time)
		wantKind botclient.ActionKind
		object   int32
	}{
		{name: "ready: casts", setup: func(*rig, time.Time) {}, wantKind: botclient.ActCast, object: mobA},
		{name: "seated: stands up", setup: func(r *rig, _ time.Time) { r.w.Self.Sitting = true }, wantKind: botclient.ActSitStand},
		{name: "cast in flight: holds", setup: func(r *rig, now time.Time) {
			r.send(castAction(skillBlaze, mobB), now)
		}, wantKind: botclient.ActHold},
		{name: "corpse not the target: selects it", setup: func(r *rig, _ time.Time) { r.w.Target = 0 }, wantKind: botclient.ActSelect, object: mobA},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, necromancer, 0, allCorpse...)
			now := at(time.Second)
			r.kill(mobA, Pt{X: 30}, now)
			r.w.Target = mobA
			tt.setup(r, now)
			a, ok := r.k.Rule(now)
			if !ok || a.Kind() != tt.wantKind || a.Object() != tt.object {
				t.Errorf("Rule = kind %d object %#x ok %v, want kind %d object %#x", a.Kind(), a.Object(), ok, tt.wantKind, tt.object)
			}
		})
	}
}

// TestRows checks only a row with corpse casts tracks corpses: the Dark Avenger
// drains one under its 60 % sustain bound with Life Scavenge, and a row without
// corpse skills tracks none, so the rule never takes its turn (D24).
func TestRows(t *testing.T) {
	t.Run("dark avenger", func(t *testing.T) {
		k := botclient.ClassKit{
			Corpse:   botclient.CorpseKit{Drain: skillLifeScavenge},
			Rotation: []botclient.Step{{Skill: botclient.SkillLifeLeech, SelfHPBelow: 60}},
		}
		r := newRig(t, k, 0, skillLifeScavenge)
		now := at(time.Second)
		r.kill(mobB, Pt{X: 100}, now)
		r.w.Self.HP = 60
		if s, _ := r.cast(now); s != 0 {
			t.Fatalf("at 60 %%: cast %d, want none", s)
		}
		r.w.Self.HP = 59
		if s, id := r.cast(now); s != skillLifeScavenge || id != mobB {
			t.Fatalf("under 60 %%: cast %d on %#x, want Life Scavenge on the corpse", s, id)
		}
	})
}

// TestOffFeatures checks a corpse over features that are off: with combat off
// the rule never matches, with pvp off Corpse Burst is never cast (it could hit
// a player nothing tells it of), with spoil off no corpse is spoiled.
func TestOffFeatures(t *testing.T) {
	now := at(time.Second)
	t.Run("combat off", func(t *testing.T) {
		r := newRig(t, necromancer, 0, allCorpse...)
		r.kill(mobA, Pt{X: 30}, now)
		r.k.combat = nil
		if _, ok := r.k.Rule(now); ok {
			t.Error("the corpse rule matched with combat off")
		}
	})
	t.Run("pvp off: no burst", func(t *testing.T) {
		r := newRig(t, botclient.ClassKit{Corpse: botclient.CorpseKit{Burst: skillCorpseBurst}}, 0, skillCorpseBurst)
		r.mob(mobA, Pt{X: 30})
		r.mob(mobC, Pt{X: -30})
		r.hitByTwo(mobA, mobC)
		r.kill(mobB, Pt{Y: 60}, now)
		if s, id := r.cast(now); s != skillCorpseBurst || id != mobB {
			t.Fatalf("with pvp: cast %d on %#x, want the burst", s, id)
		}
		r.k.pvp = nil
		if s, id := r.cast(now); s != 0 || id != 0 {
			t.Errorf("without pvp: cast %d on %#x, want none", s, id)
		}
	})
	t.Run("spoil off", func(t *testing.T) {
		r := newRig(t, necromancer, 0, allCorpse...)
		r.k.spoil = nil
		r.kill(mobA, Pt{X: 30}, now)
		if len(r.k.corpses) != 1 {
			t.Errorf("corpses %v, want the corpse tracked", r.k.corpses)
		}
	})
}

// TestNilReceivers calls each exported method on a nil receiver: it answers as a
// corpse that is off.
func TestNilReceivers(t *testing.T) {
	var c *Corpse
	if a, ok := c.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("a nil Corpse cast: %v %t", a.Kind(), ok)
	}
	c.Died(botclient.Die{ObjectID: mobA}, t0)
	c.Message(botclient.SystemMessage{ID: msgCorpseTooOld}, t0)
	c.OwnCast(facts.OwnCastAnswered{})
	c.Forget(mobA)
}
