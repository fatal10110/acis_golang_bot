package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// carry puts count of item template in the bot's bag.
func carry(r *rig, object, template, count int32) {
	if r.w.Inventory.Items == nil {
		r.w.Inventory.Items = make(map[int32]botclient.Item)
	}
	r.w.Inventory.Items[object] = botclient.Item{ObjectID: object, TemplateID: template, Count: count}
}

// TestCPPotion: against a player it fights the bot drinks a CP potion, greater
// first, under half its CP outside a duel, once the items' reuse ran out.
func TestCPPotion(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		want  int32
	}{
		{"half its CP", func(r *rig) { r.w.Self.CP, r.w.Self.MaxCP = 49, 100 }, itemGreaterCPPotion},
		{"the greater one is out", func(r *rig) { r.w.Self.CP, r.w.Self.MaxCP = 10, 100; delete(r.w.Inventory.Items, 1) }, itemCPPotion},
		{"CP over half", func(r *rig) { r.w.Self.CP, r.w.Self.MaxCP = 50, 100 }, 0},
		{"no CP known", func(r *rig) {}, 0},
		{"in a duel", func(r *rig) {
			r.w.Self.CP, r.w.Self.MaxCP = 10, 100
			r.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{foeName}}, t0)
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := guardRig(t, zones{})
			carry(r, 1, itemGreaterCPPotion, 2)
			carry(r, 2, itemCPPotion, 2)
			r.hit(foeID, t0)
			tt.setup(r)
			a, ok := r.p.pvpItem(foeID, t0)
			if tt.want == 0 {
				if ok {
					t.Fatalf("drank item %d", a.Item())
				}
				return
			}
			if !ok || a.Kind() != botclient.ActUseItem || a.Item() != tt.want {
				t.Fatalf("pvpItem = %v %v, want a use of %d", a.Kind(), a.Item(), tt.want)
			}
			// The item's reuse holds the next one.
			r.c.ItemSent(a, t0)
			if _, ok := r.p.pvpItem(foeID, t0.Add(pvpItemReuse-time.Millisecond)); ok {
				t.Error("a second potion within the reuse")
			}
			if _, ok := r.p.pvpItem(foeID, t0.Add(pvpItemReuse)); !ok {
				t.Error("no potion once the reuse ran out")
			}
		})
	}
	// Not against one it does not fight.
	r := guardRig(t, zones{})
	carry(r, 1, itemCPPotion, 1)
	r.w.Self.CP, r.w.Self.MaxCP = 10, 100
	if _, ok := r.p.pvpItem(foeID, t0); ok {
		t.Error("a potion against a player that is not fought")
	}
}

// TestCure: the bot's own poison or bleed with half its ticks left is cured by the
// plain cure it carries when its level allows, once per effect.
func TestCure(t *testing.T) {
	r := guardRig(t, zones{})
	withSkills(r, datapack.Zones{}, map[datapack.SkillRef]datapack.Skill{
		{ID: poisonSkill, Level: 1}: {
			ID: poisonSkill, Type: "POISON", AbnormalLevel: 2, EffectAbnormalLevel: -1,
			Effects: []datapack.Effect{{Name: "DamOverTime", Time: 3, Count: 10}},
		},
	})
	r.hit(foeID, t0)
	carry(r, 1, itemGreaterAntidote, 1)
	r.w.Buffs = map[int32]time.Time{poisonSkill: at(30 * time.Second)}
	r.w.BuffLevels = map[int32]int32{poisonSkill: 1}
	a, ok := r.p.cureDue(t0)
	if !ok || a.Item() != itemGreaterAntidote {
		t.Fatalf("cureDue = %v %v, want the greater antidote (the only one carried)", a.Item(), ok)
	}
	carry(r, 2, itemAntidote, 1)
	a, _ = r.p.cureDue(t0)
	if a.Item() != itemAntidote {
		t.Errorf("the cure is %d, want the plain antidote first", a.Item())
	}
	r.p.CureSent(a, t0)
	if _, ok := r.p.cureDue(t0.Add(time.Second)); ok {
		t.Error("a second cure for the same effect")
	}
	// Under half its ticks left: none.
	r2 := guardRig(t, zones{})
	withSkills(r2, datapack.Zones{}, map[datapack.SkillRef]datapack.Skill{
		{ID: poisonSkill, Level: 1}: {
			ID: poisonSkill, Type: "POISON", AbnormalLevel: 2, EffectAbnormalLevel: -1,
			Effects: []datapack.Effect{{Name: "DamOverTime", Time: 3, Count: 10}},
		},
	})
	carry(r2, 1, itemAntidote, 1)
	r2.w.Buffs = map[int32]time.Time{poisonSkill: at(10 * time.Second)}
	r2.w.BuffLevels = map[int32]int32{poisonSkill: 1}
	if _, ok := r2.p.cureDue(t0); ok {
		t.Error("a cure for an effect with under half its ticks left")
	}
}

// TestBreakHP: the break-off's HP percent by the class's spot margin.
func TestBreakHP(t *testing.T) {
	for margin, want := range map[float64]int{0: 20, 1.9: 20, 2: 30, 2.9: 30, 3: 40, 5: 40} {
		if got := breakHP(margin); got != want {
			t.Errorf("breakHP(%v) = %d, want %d", margin, got, want)
		}
	}
}

// TestBreaksOff: in the open world a bot with no CP, its HP under the class's
// break-off, losing the pool race with no heal or potion ready and able to get
// away breaks off; any one of those missing keeps it fighting.
func TestBreaksOff(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		want  bool
	}{
		{"every condition", func(r *rig) {}, true},
		{"CP left", func(r *rig) { r.w.Self.CP = 1 }, false},
		{"HP over the break-off", func(r *rig) { r.w.Self.HP = 25 }, false},
		{"winning the pool race", func(r *rig) { r.p.Opponent(foeID).HP, r.p.Opponent(foeID).CP = 5, 0 }, false},
		{"the opponent's HP unknown", func(r *rig) { r.p.Opponent(foeID).MaxHP = 0 }, false},
		{"in an arena", func(r *rig) {
			withSkills(r, datapack.Zones{Arenas: []datapack.Zone{box(-2000, 2000, -2000, 2000)}}, nil)
		}, false},
		{"a potion ready", func(r *rig) {
			r.persona.Potions = []int32{1539}
			carry(r, 1, 1539, 3)
		}, false},
		{"Ultimate Defense holds it", func(r *rig) { r.w.Buffs = map[int32]time.Time{botclient.SkillUltimateDefense: at(time.Minute)} }, false},
		{"slower than every other attacker", func(r *rig) {
			r.persona.FleeOutrun = true
			r.w.Self.RunSpeed = 50
		}, false},
		{"in a duel", func(r *rig) {
			r.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{foeName}}, t0)
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := guardRig(t, zones{})
			r.hit(foeID, t0)
			r.w.Self.HP, r.w.Self.MaxHP, r.w.Self.CP, r.w.Self.MaxCP = 10, 100, 0, 100
			r.feed(botclient.StatusUpdate{ObjectID: foeID, Set: botclient.StatusHP | botclient.StatusMaxHP, HP: 100, MaxHP: 100}, t0)
			r.p.Opponent(foeID).CP, r.p.Opponent(foeID).MaxCP = 100, 100
			tt.setup(r)
			if got := r.p.breaksOff(foeID, nil, kit.StepState{}, t0); got != tt.want {
				t.Errorf("breaksOff = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestBreakAway: the break-off plays the first due Break step, and flees with
// none.
func TestBreakAway(t *testing.T) {
	r := guardRig(t, zones{})
	r.w.Target = foeID
	r.hit(foeID, t0)
	r.w.Skills[stunSkill] = botclient.KnownSkill{ID: stunSkill, Level: 1}
	rot := []botclient.Step{{Skill: windStrike, Target: botclient.TargetEnemy}, {Skill: stunSkill, Target: botclient.TargetEnemy, Break: true}}
	a := r.p.breakAway(foeID, rot, kit.StepState{}, t0)
	if a.Kind() != botclient.ActCast || a.Skill() != stunSkill {
		t.Errorf("the break-off is %v %d, want the Break step's cast", a.Kind(), a.Skill())
	}
	if a := r.p.breakAway(foeID, rot[:1], kit.StepState{}, t0); a.Kind() == botclient.ActCast {
		t.Errorf("with no Break step the break-off casts %d, want the flee", a.Skill())
	}
}

// TestCureKinds: what a cure matches and removes.
func TestCureKinds(t *testing.T) {
	tests := []struct {
		name  string
		s     datapack.Skill
		kind  string
		level int
		ok    bool
	}{
		{"a poison", datapack.Skill{Type: "POISON", AbnormalLevel: 2, EffectAbnormalLevel: -1}, "POISON", 2, true},
		{"a bleed by its effect", datapack.Skill{Type: "DOT", Effects: []datapack.Effect{{EffectType: "BLEED"}}, AbnormalLevel: -1, EffectAbnormalLevel: 5}, "BLEED", 5, true},
		{"the lower level", datapack.Skill{Type: "POISON", AbnormalLevel: 6, EffectAbnormalLevel: 4}, "POISON", 4, true},
		{"neither", datapack.Skill{Type: "MDAM", AbnormalLevel: 1, EffectAbnormalLevel: 1}, "", 1, true},
		{"no level", datapack.Skill{Type: "POISON", AbnormalLevel: -1, EffectAbnormalLevel: -1}, "POISON", 0, false},
	}
	for _, tt := range tests {
		if got := dotKind(tt.s); got != tt.kind {
			t.Errorf("%s: dotKind = %q, want %q", tt.name, got, tt.kind)
		}
		if lvl, ok := cureLevel(tt.s); ok != tt.ok || ok && lvl != tt.level {
			t.Errorf("%s: cureLevel = %d %v, want %d %v", tt.name, lvl, ok, tt.level, tt.ok)
		}
	}
}
