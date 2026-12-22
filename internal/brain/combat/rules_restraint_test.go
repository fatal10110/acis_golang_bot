package combat

import (
	"fmt"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	leaderID = int32(0x10000077)
	// lowMob and highMob are NPC templates of level 24 and 33: at the bot's
	// level 37 restraint leaves the first alone (24 + restraintGap is below 37),
	// not the second.
	lowMob, highMob = int32(20001), int32(20003)
	// rootSkill is the kit's step on another attacker (Dryad Root's place),
	// selfHeal a heal on the bot.
	rootSkill = shortNuke
	selfHeal  = int32(1011)
)

// healerMember is a rig of a healer member of its bot party (restraint on or
// off by restrain) at level 37 on open ground, in combat at hp percent,
// hitting monsters being added with hitBy: the kit is the build's.
func healerMember(t *testing.T, hp int32, restrain bool, kit botclient.ClassKit, hooks Hooks) *rig {
	t.Helper()
	p := &botclient.Persona{BlacklistFor: time.Minute, FleeDistance: 400, Potions: []int32{potionItem}}
	p.Party.Restrain = restrain
	dp := testDatapack()
	dp.NPCs[lowMob] = datapack.NPC{Type: "Monster", Level: 24}
	dp.NPCs[highMob] = datapack.NPC{Type: "Monster", Level: 33}
	dp.NPCs[20001] = datapack.NPC{Type: "Monster", Level: 24}
	hooks.Slot = func() botclient.Command { return botclient.Command{Kind: botclient.CommandJoin, Arg: "Leader"} }
	hooks.SelfHealer = func() bool { return true }
	r := newRig(t, testNav(t), scenePoint(openGround, 0, 0), p, botclient.NewTravelMap(dp, botclient.SupplyConfig{}), hooks)
	r.build = facts.Build{Build: botclient.Build{Kit: kit, Thresholds: thresholds}}
	r.w.Self.Level, r.w.Self.HP, r.w.Self.InCombat = 37, hp, true
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: 1, Members: []botclient.PartyMember{
		{ObjectID: leaderID, Name: "Leader", Level: 37, HP: 100, MaxHP: 100},
	}}, t0)
	return r
}

// hitBy puts a monster of template npc in sight at pos, hitting the bot for dmg.
func (r *rig) hitBy(id, npc int32, pos Point, dmg int32) {
	r.w.Apply(botclient.NPCInfo{ObjectID: id, NPCID: npc, Attackable: true, Pos: pos}, t0)
	r.w.Objects[id].HP, r.w.Objects[id].MaxHP = 50, 50
	r.hit(id, dmg, t0)
}

// offensive reports whether a selects, casts at or swings at a monster.
func offensive(a Action) bool {
	return a.Kind() == botclient.ActSelect || a.Kind() == botclient.ActAttack || a.Kind() == botclient.ActCast && a.Object() != selfID
}

// TestOutnumberedRootsBeforeFlee: an outnumbered healer under its OutmatchedHP
// selects the second attacker and roots it before it flees, holds while the
// root is cast, and flees once it went out, whatever its MP (the MP reserve does
// not gate the root); one that does not know the skill flees at once (owner
// decision on #975).
func TestOutnumberedRootsBeforeFlee(t *testing.T) {
	now := at(time.Second)
	kit := botclient.ClassKit{Rotation: []botclient.Step{{Skill: rootSkill, Target: botclient.TargetOtherAttacker}}}
	pair := func(t *testing.T, kit botclient.ClassKit, mp int32) *rig {
		r := healerMember(t, 40, false, kit, Hooks{})
		r.hitBy(mobID, lowMob, scenePoint(openGround, 6, 0), 5)
		r.hitBy(mob2ID, lowMob, scenePoint(openGround, 7, 0), 3)
		r.w.Target = mobID
		r.w.Self.MP = mp
		return r
	}
	for _, mp := range []int32{90, 20} {
		t.Run(fmt.Sprintf("mp %d%%", mp), func(t *testing.T) {
			r := pair(t, kit, mp)
			r.know(rootSkill)
			a, ok := r.c.RuleOutnumbered(now)
			if !ok || a.Kind() != botclient.ActSelect || a.Object() != mob2ID {
				t.Fatalf("= %v on %d (%v), want the select of the second attacker", a.Kind(), a.Object(), ok)
			}
			r.w.Target = mob2ID
			a, ok = r.c.RuleOutnumbered(now)
			if !ok || a.Kind() != botclient.ActCast || a.Skill() != rootSkill || a.Object() != mob2ID {
				t.Fatalf("= %v skill %d on %d (%v), want the root on the second attacker", a.Kind(), a.Skill(), a.Object(), ok)
			}
			r.send(a, now)
			// The server's answer: a root cast of 2.5 s.
			e := ownCast(rootSkill, mob2ID, 2500*time.Millisecond)
			r.w.Apply(e, now)
			r.c.CastAnswered()
			if a, ok := r.c.RuleOutnumbered(now.Add(time.Second)); !ok || a.Kind() != botclient.ActHold {
				t.Fatalf("mid-root: = %v (%v), want a hold", a.Kind(), ok)
			}
			if r.c.fleeing.from != 0 {
				t.Fatalf("mid-root: fleeing from %#x, want the cast left to end first", r.c.fleeing.from)
			}
			a, ok = r.c.RuleOutnumbered(now.Add(3 * time.Second))
			if !ok || a.Kind() == botclient.ActCast || a.Kind() == botclient.ActSelect || r.c.fleeing.from != mobID {
				t.Fatalf("rooted: = %v (%v) fleeing from %#x, want the flee from the hardest hitter", a.Kind(), ok, r.c.fleeing.from)
			}
		})
	}
	t.Run("a skill the bot does not know: the flee at once", func(t *testing.T) {
		r := pair(t, kit, 90)
		a, ok := r.c.RuleOutnumbered(now)
		if !ok || a.Kind() == botclient.ActCast || a.Kind() == botclient.ActSelect || r.c.fleeing.from == 0 {
			t.Fatalf("= %v (%v) fleeing from %#x, want the flee", a.Kind(), ok, r.c.fleeing.from)
		}
	})
	t.Run("no step on another attacker: the flee at once", func(t *testing.T) {
		r := pair(t, botclient.ClassKit{}, 90)
		if a, ok := r.c.RuleOutnumbered(now); !ok || offensive(a) || r.c.fleeing.from == 0 {
			t.Fatalf("= %v (%v) fleeing from %#x, want the flee", a.Kind(), ok, r.c.fleeing.from)
		}
	})
}

// TestRestraintOutnumbered: a healer member at level 37 of its bot party hit by
// two monsters (D59, #1057): at level 24 (24 + 5 is below 37) it roots or sleeps
// neither, nukes and swings at neither, and flees, under its OutmatchedHP or
// above it; at level 33 it selects the second attacker for the root under
// OutmatchedHP and fights above it. Restraint off, it fights the level 24 pair
// too.
func TestRestraintOutnumbered(t *testing.T) {
	now := at(time.Second)
	kit := botclient.ClassKit{Rotation: []botclient.Step{
		{Skill: rootSkill, Target: botclient.TargetOtherAttacker},
		{Skill: windStrike, Target: botclient.TargetEnemy},
	}}
	for _, tt := range []struct {
		npc      int32
		hp       int32
		restrain bool
		flees    bool
	}{
		{lowMob, 40, true, true},
		{lowMob, 100, true, true},
		{highMob, 40, true, false},
		{highMob, 100, true, false},
		{lowMob, 40, false, false},
		{lowMob, 100, false, false},
	} {
		t.Run(fmt.Sprintf("npc %d hp %d restrain %v", tt.npc, tt.hp, tt.restrain), func(t *testing.T) {
			r := healerMember(t, tt.hp, tt.restrain, kit, Hooks{})
			r.know(rootSkill, windStrike)
			r.hitBy(mobID, tt.npc, scenePoint(openGround, 6, 0), 5)
			r.hitBy(mob2ID, tt.npc, scenePoint(openGround, 7, 0), 3)
			r.w.Target = mobID
			a, ok := r.c.RuleOutnumbered(now)
			if !ok {
				t.Fatal("the rule passed the turn")
			}
			if tt.flees {
				if offensive(a) || r.c.fleeing.from == 0 {
					t.Fatalf("= %v skill %d object %#x, fleeing from %#x, want the flee and nothing offensive", a.Kind(), a.Skill(), a.Object(), r.c.fleeing.from)
				}
				return
			}
			if !offensive(a) || r.c.fleeing.from != 0 {
				t.Fatalf("= %v skill %d object %#x, fleeing from %#x, want a select, cast or swing", a.Kind(), a.Skill(), a.Object(), r.c.fleeing.from)
			}
			if tt.hp == 40 && a.Object() != mob2ID {
				t.Fatalf("selects %#x, want the second attacker for the root", a.Object())
			}
		})
	}
	t.Run("restrained from the hardest hitter only: the next attacker", func(t *testing.T) {
		r := healerMember(t, 100, true, kit, Hooks{})
		r.know(rootSkill, windStrike)
		r.hitBy(mobID, lowMob, scenePoint(openGround, 6, 0), 5)
		r.hitBy(mob2ID, highMob, scenePoint(openGround, 7, 0), 3)
		r.w.Target = mobID
		a, ok := r.c.RuleOutnumbered(now)
		if !ok || a.Kind() != botclient.ActSelect || a.Object() != mob2ID {
			t.Fatalf("= %v on %#x (%v), want the select of the one it is not restrained from", a.Kind(), a.Object(), ok)
		}
	})
	t.Run("restrained from both and outrun: the turn is left", func(t *testing.T) {
		r := healerMember(t, 100, true, kit, Hooks{})
		r.p.FleeOutrun = true
		r.hitBy(mobID, lowMob, scenePoint(openGround, 6, 0), 5)
		r.hitBy(mob2ID, lowMob, scenePoint(openGround, 7, 0), 3)
		r.w.Target = mobID
		r.w.Self.RunSpeed = 100
		r.w.Objects[mobID].RunSpeed = 100
		r.w.Objects[mob2ID].RunSpeed = 100
		if a, ok := r.c.RuleOutnumbered(now); ok || a.Kind() != botclient.ActHold || r.c.fleeing.from != 0 {
			t.Fatalf("= %v (%v) fleeing from %#x, want no match and no flee", a.Kind(), ok, r.c.fleeing.from)
		}
	})
}

// TestRestraintCritical: a restrained healer member whose kit drains (D59): at
// critical HP it does not drain the level 24 monster hitting it but heals
// itself; the level 33 one it drains.
func TestRestraintCritical(t *testing.T) {
	now := at(time.Second)
	kit := botclient.ClassKit{
		Rotation: []botclient.Step{{Skill: botclient.SkillDrainHealth, Target: botclient.TargetEnemy, SelfHPBelow: 60}},
		Heals:    []botclient.Heal{{Skill: selfHeal, HP: 40}},
	}
	for _, tt := range []struct {
		name  string
		npc   int32
		skill int32
		on    int32
	}{
		{"a low monster: the heal on itself", lowMob, selfHeal, selfID},
		{"a higher one: the drain", highMob, botclient.SkillDrainHealth, mobID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := healerMember(t, 10, true, kit, Hooks{})
			r.know(selfHeal, botclient.SkillDrainHealth)
			r.hitBy(mobID, tt.npc, scenePoint(openGround, 6, 0), 5)
			r.w.Target = mobID
			a, ok := r.c.RuleCritical(now)
			if ok && a.Kind() == botclient.ActSelect && a.Object() == selfID {
				// The heal selects the bot first.
				r.w.Target = selfID
				a, ok = r.c.RuleCritical(now)
			}
			if !ok || a.Kind() != botclient.ActCast || a.Skill() != tt.skill || a.Object() != tt.on {
				t.Fatalf("= %v skill %d on %#x (%v), want a cast of %d on %#x", a.Kind(), a.Skill(), a.Object(), ok, tt.skill, tt.on)
			}
		})
	}
}

// TestRuleCriticalSustain: a heal or drain goes before the potion, in the
// critical band and in the crowded one, and no potion goes over one in flight;
// during a recall the potion goes alone.
func TestRuleCriticalSustain(t *testing.T) {
	now := at(time.Second)
	kit := botclient.ClassKit{Rotation: []botclient.Step{{Skill: botclient.SkillSelfHeal, Target: botclient.TargetSelf, SelfHPBelow: 90}}}
	for _, tt := range []struct {
		name    string
		hp      int32
		crowded bool
	}{
		{"critical band", 10, false},
		{"crowded band", 70, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := fighting(t, tt.hp, kit, Hooks{})
			r.know(botclient.SkillSelfHeal)
			r.potion()
			if tt.crowded {
				r.mob(mob2ID, scenePoint(openGround, -6, 0))
				r.hit(mob2ID, 5, t0)
			}
			a, ok := r.c.RuleCritical(now)
			if !ok || a.Kind() != botclient.ActCast || a.Skill() != botclient.SkillSelfHeal {
				t.Fatalf("= %v skill %d (%v), want the heal before the potion", a.Kind(), a.Skill(), ok)
			}
			r.send(a, now)
			if a, ok := r.c.RuleCritical(now.Add(time.Second)); !ok || a.Kind() != botclient.ActHold {
				t.Errorf("heal in flight: = %v (%v), want a hold with a potion carried", a.Kind(), ok)
			}

			r = fighting(t, tt.hp, kit, Hooks{Escaping: func(time.Time) bool { return true }})
			r.know(botclient.SkillSelfHeal)
			r.potion()
			if tt.crowded {
				r.mob(mob2ID, scenePoint(openGround, -6, 0))
				r.hit(mob2ID, 5, t0)
			}
			if a, ok := r.c.RuleCritical(now); !ok || a.Kind() != botclient.ActUseItem {
				t.Errorf("a recall: = %v (%v), want the potion alone", a.Kind(), ok)
			}
		})
	}
}
