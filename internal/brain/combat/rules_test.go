package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

const (
	potionObj  = int32(0x30000001)
	potionItem = int32(1061)
	mob3ID     = int32(0x20000003)
)

// thresholds are the build thresholds of the rows' tests: critical under 20,
// crowded under 80, outmatched under 50.
var thresholds = botclient.Thresholds{CriticalHP: 20, CrowdedHP: 80, OutmatchedHP: 50, MPReserve: 50, SitMP: 30}

// fighting is a rig in combat at hp percent, the mob in sight 100 east and
// targeted, hitting the bot for dmg, with the build kit.
func fighting(t *testing.T, hp int32, kit botclient.ClassKit, hooks Hooks) *rig {
	t.Helper()
	p := &botclient.Persona{BlacklistFor: time.Minute, FleeDistance: 400, Potions: []int32{potionItem}}
	// On open ground, where a run away walks through the walker.
	r := newRig(t, testNav(t), scenePoint(openGround, 0, 0), p, travelMap(), hooks)
	r.build = facts.Build{Build: botclient.Build{Kit: kit, Thresholds: thresholds}}
	r.w.Self.HP, r.w.Self.InCombat = hp, true
	r.mob(mobID, scenePoint(openGround, 6, 0))
	r.w.Target = mobID
	r.hit(mobID, 5, t0)
	return r
}

// hit is monster id hitting the bot for dmg at now.
func (r *rig) hit(id int32, dmg int32, now time.Time) {
	r.w.Apply(botclient.Attack{AttackerID: id, Pos: r.w.Objects[id].Position(now), Hits: []botclient.AttackHit{{TargetID: selfID, Damage: dmg}}}, now)
}

func (r *rig) potion() {
	r.w.Inventory.Items = map[int32]botclient.Item{potionObj: {ObjectID: potionObj, TemplateID: potionItem, Count: 5}}
}

// fleesFrom fails the test unless a is a move away from east.
func fleesFrom(t *testing.T, a Action) {
	t.Helper()
	if a.Kind() != botclient.ActMove {
		t.Fatalf("action %v, want a run away", a.Kind())
	}
	pkt, err := botwire.DecodeClientPacket(a.Payload())
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := pkt.(botwire.ClientMoveBackwardToLocation); !ok || m.To.X >= m.Origin.X {
		t.Fatalf("frame %#v, want a move west", pkt)
	}
}

// TestRuleCritical: the survival row.
func TestRuleCritical(t *testing.T) {
	now := at(time.Second)
	t.Run("above critical HP nothing", func(t *testing.T) {
		r := fighting(t, 50, botclient.ClassKit{}, Hooks{})
		r.potion()
		if a, ok := r.c.RuleCritical(now); ok || a.Kind() != botclient.ActHold {
			t.Errorf("= %v %v, want no match", a.Kind(), ok)
		}
	})
	t.Run("out of combat nothing", func(t *testing.T) {
		r := fighting(t, 5, botclient.ClassKit{}, Hooks{})
		r.w.Self.InCombat = false
		if _, ok := r.c.RuleCritical(now); ok {
			t.Error("matched out of combat")
		}
	})
	t.Run("critical: a potion, once, then the reuse holds it and the bot runs", func(t *testing.T) {
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{})
		r.potion()
		a, ok := r.c.RuleCritical(now)
		if !ok || a.Kind() != botclient.ActUseItem || a.Item() != potionItem {
			t.Fatalf("= %v %v item %d, want the potion", a.Kind(), ok, a.Item())
		}
		r.send(a, now)
		a, ok = r.c.RuleCritical(now.Add(time.Second))
		if !ok {
			t.Fatal("no match inside the reuse")
		}
		fleesFrom(t, a)
		if a, ok = r.c.RuleCritical(now.Add(14*time.Second + time.Millisecond)); !ok || a.Kind() != botclient.ActUseItem {
			t.Errorf("= %v %v after the reuse, want a potion again", a.Kind(), ok)
		}
	})
	t.Run("crowded: a potion early, nothing with one attacker", func(t *testing.T) {
		r := fighting(t, 70, botclient.ClassKit{}, Hooks{})
		r.potion()
		if _, ok := r.c.RuleCritical(now); ok {
			t.Error("matched crowded by one attacker")
		}
		r.mob(mob2ID, scenePoint(openGround, -6, 0))
		r.hit(mob2ID, 5, t0)
		if a, ok := r.c.RuleCritical(now); !ok || a.Kind() != botclient.ActUseItem {
			t.Errorf("= %v %v, want a potion", a.Kind(), ok)
		}
		r.w.Inventory.Items = nil
		if a, ok := r.c.RuleCritical(now); ok || a.Kind() != botclient.ActHold {
			t.Errorf("= %v %v with no potion, want to leave the turn", a.Kind(), ok)
		}
	})
	t.Run("critical seated: no potion, stands up before it runs", func(t *testing.T) {
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{})
		r.potion()
		r.w.Self.Sitting = true
		if a, ok := r.c.RuleCritical(now); !ok || a.Kind() != botclient.ActSitStand {
			t.Errorf("= %v %v, want the stand-up", a.Kind(), ok)
		}
	})
	t.Run("a recall holds the heal and the run, the potion goes", func(t *testing.T) {
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{Escaping: func(time.Time) bool { return true }})
		if a, ok := r.c.RuleCritical(now); !ok || a.Kind() != botclient.ActHold {
			t.Errorf("= %v %v, want a held turn", a.Kind(), ok)
		}
		r.potion()
		if a, ok := r.c.RuleCritical(now); !ok || a.Kind() != botclient.ActUseItem {
			t.Errorf("= %v %v, want the potion", a.Kind(), ok)
		}
	})
	t.Run("no run in a duel, an Olympiad match, from a player it fights or outrun", func(t *testing.T) {
		for name, h := range map[string]Hooks{
			"duel":     {Duel: func() facts.Duel { return facts.Duel{Active: true} }},
			"olympiad": {InOlympiad: func(time.Time) bool { return true }},
			"pvp foe":  {PvPFoe: func(time.Time) bool { return true }},
		} {
			r := fighting(t, 10, botclient.ClassKit{}, h)
			if a, ok := r.c.RuleCritical(now); ok || a.Kind() != botclient.ActHold {
				t.Errorf("%s: = %v %v, want no match", name, a.Kind(), ok)
			}
		}
		r := fighting(t, 10, botclient.ClassKit{}, Hooks{})
		r.p.FleeOutrun = true
		r.w.Self.RunSpeed = 100
		r.w.Objects[mobID].RunSpeed = 100
		if a, ok := r.c.RuleCritical(now); ok || a.Kind() != botclient.ActHold {
			t.Errorf("outrun: = %v %v, want no match", a.Kind(), ok)
		}
	})
	t.Run("a heal it knows comes before the run", func(t *testing.T) {
		const selfHeal = 1011
		r := fighting(t, 10, botclient.ClassKit{Heals: []botclient.Heal{{Skill: selfHeal, HP: 40}}}, Hooks{})
		r.know(selfHeal)
		a, ok := r.c.RuleCritical(now)
		if !ok || a.Kind() != botclient.ActSelect || a.Object() != selfID {
			t.Errorf("= %v %v, want the select of itself for the heal", a.Kind(), ok)
		}
	})
}

// TestRuleOutnumbered: rule 4.
func TestRuleOutnumbered(t *testing.T) {
	now := at(time.Second)
	two := func(t *testing.T, hp int32, kit botclient.ClassKit, hooks Hooks) *rig {
		r := fighting(t, hp, kit, hooks)
		r.mob(mob2ID, scenePoint(openGround, 7, 0))
		r.hit(mob2ID, 3, t0)
		return r
	}
	t.Run("one attacker: no match", func(t *testing.T) {
		r := fighting(t, 90, botclient.ClassKit{}, Hooks{})
		if _, ok := r.c.RuleOutnumbered(now); ok {
			t.Error("matched with one attacker")
		}
	})
	t.Run("outmatched: runs", func(t *testing.T) {
		r := two(t, 30, botclient.ClassKit{}, Hooks{})
		a, ok := r.c.RuleOutnumbered(now)
		if !ok {
			t.Fatal("no match")
		}
		fleesFrom(t, a)
	})
	t.Run("not outmatched: fights the hardest hitter", func(t *testing.T) {
		r := two(t, 90, botclient.ClassKit{}, Hooks{})
		r.w.Target = 0
		a, ok := r.c.RuleOutnumbered(now)
		if !ok || a.Kind() != botclient.ActSelect || a.Object() != mobID {
			t.Errorf("= %v %v on %d, want the select of the hardest hitter", a.Kind(), ok, a.Object())
		}
	})
	t.Run("the target is kept until the hardest hitter dealt over twice its damage", func(t *testing.T) {
		r := two(t, 90, botclient.ClassKit{}, Hooks{})
		r.w.Target = mob2ID
		if a, ok := r.c.RuleOutnumbered(now); !ok || a.Kind() == botclient.ActSelect {
			t.Errorf("= %v %v, want the fight on the kept target", a.Kind(), ok)
		}
		r.hit(mobID, 20, t0) // 25 against 3
		if a, ok := r.c.RuleOutnumbered(now); !ok || a.Kind() != botclient.ActSelect || a.Object() != mobID {
			t.Errorf("= %v %v on %d, want the switch to the hardest hitter", a.Kind(), ok, a.Object())
		}
	})
	t.Run("a party fight picks its own target, a healer's row is not left", func(t *testing.T) {
		r := two(t, 90, botclient.ClassKit{}, Hooks{PartyFoes: foes(mob3ID)})
		if a, ok := r.c.RuleOutnumbered(now); ok || a.Kind() != botclient.ActHold {
			t.Errorf("= %v %v, want the party fight's turn", a.Kind(), ok)
		}
		r = two(t, 90, botclient.ClassKit{}, Hooks{PartyFoes: foes(mob3ID), SelfHealer: func() bool { return true }})
		if _, ok := r.c.RuleOutnumbered(now); !ok {
			t.Error("a healer left the row to the party fight")
		}
	})
	t.Run("seated: stands up", func(t *testing.T) {
		r := two(t, 90, botclient.ClassKit{}, Hooks{})
		r.w.Self.Sitting = true
		if a, ok := r.c.RuleOutnumbered(now); !ok || a.Kind() != botclient.ActSitStand {
			t.Errorf("= %v %v, want the stand-up", a.Kind(), ok)
		}
	})
}

type foes int32

func (f foes) PartyFoe(time.Time) int32 { return int32(f) }

// TestRuleAttacked: rule 5.
func TestRuleAttacked(t *testing.T) {
	now := at(time.Second)
	t.Run("fights back: the target is clicked", func(t *testing.T) {
		r := fighting(t, 90, botclient.ClassKit{}, Hooks{})
		a, ok := r.c.RuleAttacked(now)
		if !ok || a.Kind() != botclient.ActAttack || a.Object() != mobID {
			t.Errorf("= %v %v, want the attack", a.Kind(), ok)
		}
	})
	t.Run("selects the hardest hitter when the target is not hitting", func(t *testing.T) {
		r := fighting(t, 90, botclient.ClassKit{}, Hooks{})
		r.mob(mob2ID, scenePoint(openGround, -6, 0))
		r.w.Target = mob2ID
		a, ok := r.c.RuleAttacked(now)
		if !ok || a.Kind() != botclient.ActSelect || a.Object() != mobID {
			t.Errorf("= %v %v on %d, want the select of the attacker", a.Kind(), ok, a.Object())
		}
	})
	t.Run("seated: stands up", func(t *testing.T) {
		r := fighting(t, 90, botclient.ClassKit{}, Hooks{})
		r.w.Self.Sitting = true
		if a, ok := r.c.RuleAttacked(now); !ok || a.Kind() != botclient.ActSitStand {
			t.Errorf("= %v %v, want the stand-up", a.Kind(), ok)
		}
	})
	t.Run("a target it may not fight and is engaged on is dropped", func(t *testing.T) {
		r := fighting(t, 90, botclient.ClassKit{}, Hooks{})
		r.w.Attackers = nil
		r.w.Objects[mobID].Attackable = false
		r.send(attackAction(mobID, Point{}, false), t0)
		a, ok := r.c.RuleAttacked(now)
		if !ok || a.Kind() != botclient.ActMove {
			t.Errorf("= %v %v, want the disengage step", a.Kind(), ok)
		}
	})
	t.Run("hit only by what it gave up on: runs", func(t *testing.T) {
		r := fighting(t, 90, botclient.ClassKit{}, Hooks{})
		r.w.Target = 0
		r.c.blacklist.Set(mobID, at(time.Hour))
		a, ok := r.c.RuleAttacked(now)
		if !ok {
			t.Fatal("no match")
		}
		fleesFrom(t, a)
	})
	t.Run("nothing to fight: defends, assists, then holds the turn unless loot waits", func(t *testing.T) {
		defend := func(id int32) func(time.Time) int32 { return func(time.Time) int32 { return id } }
		r := fighting(t, 90, botclient.ClassKit{}, Hooks{DefendTarget: defend(mob2ID)})
		r.w.Attackers, r.w.Target = nil, 0
		r.mob(mob2ID, scenePoint(openGround, -6, 0))
		if a, ok := r.c.RuleAttacked(now); !ok || a.Kind() != botclient.ActSelect || a.Object() != mob2ID {
			t.Errorf("defend: = %v %v on %d", a.Kind(), ok, a.Object())
		}
		r = fighting(t, 90, botclient.ClassKit{}, Hooks{AssistTarget: defend(mob2ID)})
		r.w.Attackers, r.w.Target = nil, 0
		r.mob(mob2ID, scenePoint(openGround, -6, 0))
		if a, ok := r.c.RuleAttacked(now); !ok || a.Kind() != botclient.ActSelect || a.Object() != mob2ID {
			t.Errorf("assist: = %v %v on %d", a.Kind(), ok, a.Object())
		}
		r = fighting(t, 90, botclient.ClassKit{}, Hooks{})
		r.w.Attackers, r.w.Target = nil, 0
		if a, ok := r.c.RuleAttacked(now); !ok || a.Kind() != botclient.ActHold {
			t.Errorf("idle stance: = %v %v, want the turn held", a.Kind(), ok)
		}
		r = fighting(t, 90, botclient.ClassKit{}, Hooks{LootQueued: func(time.Time) bool { return true }})
		r.w.Attackers, r.w.Target = nil, 0
		if a, ok := r.c.RuleAttacked(now); ok || a.Kind() != botclient.ActHold {
			t.Errorf("loot queued: = %v %v, want the turn left to loot", a.Kind(), ok)
		}
	})
	t.Run("a summon stands in for the target", func(t *testing.T) {
		r := fighting(t, 90, botclient.ClassKit{}, Hooks{FirstSummon: func(owner int32, _ time.Time) int32 {
			if owner == mobID {
				return mob2ID
			}
			return 0
		}})
		r.mob(mob2ID, scenePoint(openGround, 9, 0))
		r.w.Attackers = nil
		r.w.Target = mobID
		if a, ok := r.c.RuleAttacked(now); !ok || a.Kind() != botclient.ActSelect || a.Object() != mob2ID {
			t.Errorf("= %v %v on %d, want the summon selected", a.Kind(), ok, a.Object())
		}
	})
}

// openGround is flat ground of the test nav with room around it.
var openGround = geotest.Point{CellX: 300, CellY: 100, Z: geotest.Ground}
