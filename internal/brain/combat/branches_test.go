package combat

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	bowItem    = int32(7001)
	arrowItem  = int32(7002)
	swordItem  = int32(7003)
	shieldItem = int32(7004)
	otherWeapn = int32(7005)
)

// gearMap is a travel map of a bow, its arrows, a sword and a shield.
func gearMap() *botclient.TravelMap {
	return botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
		Items: map[int32]datapack.Item{
			bowItem:    {Type: "Weapon", Kind: "BOW", BodyPart: "lrhand", Grade: 1, Price: 100},
			arrowItem:  {Type: "EtcItem", Kind: "ARROW", Grade: 1},
			swordItem:  {Type: "Weapon", Kind: "SWORD", BodyPart: "rhand", Price: 100},
			shieldItem: {Type: "Armor", BodyPart: "lhand", Price: 100},
		},
	}, botclient.SupplyConfig{})
}

// wield puts the item on the bot, as the server's InventoryUpdate does.
func wield(r *rig, object, template, bodySlot int32) {
	if r.w.Inventory.Items == nil {
		r.w.Inventory.Items = make(map[int32]botclient.Item)
	}
	r.w.Inventory.Items[object] = botclient.Item{ObjectID: object, TemplateID: template, Count: 1, Equipped: true, BodySlot: bodySlot}
}

// TestWornKindAndAttackReach: the weapon the bot wields sets its kind, a bow
// its attack range, and a shield is told apart.
func TestWornKindAndAttackReach(t *testing.T) {
	const rhand, lhand, lrhand = 0x0080, 0x0100, 0x4000
	tests := []struct {
		name       string
		travel     *botclient.TravelMap
		wear       func(r *rig)
		wantKind   string
		wantShield bool
		wantReach  Reach
	}{
		{"fists", gearMap(), func(*rig) {}, "FIST", false, Reach{}},
		{"a sword and a shield", gearMap(), func(r *rig) {
			wield(r, 10, swordItem, rhand)
			wield(r, 11, shieldItem, lhand)
		}, "SWORD", true, Reach{}},
		{"a bow", gearMap(), func(r *rig) { wield(r, 10, bowItem, lrhand) }, "BOW", false, Reach{Rng: bowRange, Flat: true}},
		{"a weapon the map does not know", gearMap(), func(r *rig) { wield(r, 10, otherWeapn, rhand) }, "", false, Reach{}},
		{"no travel map", nil, func(r *rig) { wield(r, 10, bowItem, rhand) }, "", false, Reach{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, Point{}, nil, tt.travel, Hooks{})
			tt.wear(r)
			if kind, shield := r.c.wornKind(); kind != tt.wantKind || shield != tt.wantShield {
				t.Errorf("wornKind = %q %v, want %q %v", kind, shield, tt.wantKind, tt.wantShield)
			}
			if got := r.c.AttackReach(); got != tt.wantReach {
				t.Errorf("AttackReach = %+v, want %+v", got, tt.wantReach)
			}
		})
	}
}

// TestKnowsAttackSkill: one of the rotation's skills the character knows as an
// active skill.
func TestKnowsAttackSkill(t *testing.T) {
	rot := []botclient.Step{{Skill: windStrike, Target: botclient.TargetEnemy}, {Skill: touchSkill, Target: botclient.TargetEnemy}}
	r := newRig(t, nil, Point{}, nil, travelMap(), Hooks{})
	r.build = kitWith(botclient.ClassKit{Rotation: rot})
	if r.c.KnowsAttackSkill() {
		t.Error("an unknown rotation is known")
	}
	r.know(shortNuke)
	if r.c.KnowsAttackSkill() {
		t.Error("a skill outside the rotation counts")
	}
	r.w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: windStrike, Level: 1, Passive: true}}}, t0)
	if r.c.KnowsAttackSkill() {
		t.Error("a passive skill counts")
	}
	r.know(touchSkill)
	if !r.c.KnowsAttackSkill() {
		t.Error("an active skill of the rotation is not known")
	}
}

// TestSpiritshotCharged: a spiritshot is expected charged only with the
// server's auto-use on for it and a stack of it carried.
func TestSpiritshotCharged(t *testing.T) {
	const spirit, soul = int32(5790), int32(5789)
	tests := []struct {
		name  string
		setup func(r *rig)
		want  bool
	}{
		{"nothing", func(*rig) {}, false},
		{"on and carried", func(r *rig) { carry(r, spirit, 5, true) }, true},
		{"on, not carried", func(r *rig) { r.w.Inventory.AutoShots = map[int32]bool{spirit: true} }, false},
		{"carried, off", func(r *rig) { carry(r, spirit, 5, false) }, false},
		{"an empty stack", func(r *rig) { carry(r, spirit, 0, true) }, false},
		{"a soulshot", func(r *rig) { carry(r, soul, 5, true) }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, travel := range []*botclient.TravelMap{nil, travelMap()} {
				r := newRig(t, nil, Point{}, nil, travel, Hooks{})
				tt.setup(r)
				if got := r.c.spiritshotCharged(); got != tt.want {
					t.Errorf("spiritshotCharged = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func carry(r *rig, template, count int32, auto bool) {
	if r.w.Inventory.Items == nil {
		r.w.Inventory.Items = make(map[int32]botclient.Item)
	}
	r.w.Inventory.Items[template] = botclient.Item{ObjectID: template, TemplateID: template, Count: count}
	r.w.Inventory.AutoShots = map[int32]bool{template: auto}
}

// TestForcedCast: a cast on a player takes the wire's force flag unless the
// server attacks it without one: its duel or Olympiad opponent, a flagged one,
// one of the bot's arena, one of its own side in the running battlefield.
func TestForcedCast(t *testing.T) {
	const player = int32(0x30000001)
	foe := player
	tests := []struct {
		name  string
		hooks Hooks
		flag  uint8
		npc   bool
		want  bool
	}{
		{"a clean player", Hooks{}, 0, false, true},
		{"a flagged player", Hooks{}, 1, false, false},
		{"a monster", Hooks{}, 0, true, false},
		{"the duel foe", Hooks{Duel: func() facts.Duel { return facts.Duel{Active: true, Foe: foe} }}, 0, false, false},
		{"the Olympiad foe", Hooks{OlympiadFoe: func(time.Time) int32 { return foe }}, 0, false, false},
		{"the same arena", Hooks{SameArena: func(int32, time.Time) bool { return true }}, 0, false, false},
		{"another arena", Hooks{SameArena: func(int32, time.Time) bool { return false }}, 0, false, true},
		{"the same field, no siege hook", Hooks{SameField: func(int32, time.Time) bool { return true }}, 0, false, false},
		{"the same field, an ally", Hooks{
			SameField: func(int32, time.Time) bool { return true }, SiegeAlly: func(int32) bool { return true },
		}, 0, false, true},
		{"the same field, not an ally", Hooks{
			SameField: func(int32, time.Time) bool { return true }, SiegeAlly: func(int32) bool { return false },
		}, 0, false, false},
		{"another field", Hooks{SameField: func(int32, time.Time) bool { return false }}, 0, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, Point{}, nil, travelMap(), tt.hooks)
			r.know(windStrike)
			if tt.npc {
				r.mob(player, Point{X: 100})
			} else {
				r.w.Apply(botclient.CharInfo{ObjectID: player, Name: "Alden", Pos: Point{X: 100}}, t0)
				r.w.Objects[player].PvPFlag = tt.flag
			}
			a := r.c.castStep(player, windStrike, false, at(time.Second))
			if a.Kind() != botclient.ActCast {
				t.Fatalf("castStep = %v, want a cast", a.Kind())
			}
			if want := botwire.EncodeRequestMagicSkillUse(windStrike, tt.want); !bytes.Equal(a.Payload(), want) {
				t.Errorf("the cast's force flag is not %v", tt.want)
			}
		})
	}
}

// TestTryStepUltimateDefense: under Ultimate Defense the bot is immobile, so a
// step on another goes only in cast range (pvp's fact), a self step whatever it
// is.
func TestTryStepUltimateDefense(t *testing.T) {
	inRange := false
	r := fought(t, Hooks{CastInRange: func(int32, int32, time.Time) bool { return inRange }}, windStrike, plainSkill)
	r.w.Buffs = botclient.Buffs{botclient.SkillUltimateDefense: {}}
	now := at(time.Second)
	attack := []botclient.Step{{Skill: windStrike, Target: botclient.TargetEnemy}}
	if _, ok := r.c.RotationCast(mobID, attack, false, now); ok {
		t.Error("an attack out of cast range goes while Ultimate Defense holds the bot")
	}
	inRange = true
	if a, ok := r.c.RotationCast(mobID, attack, false, now); !ok || a.Skill() != windStrike {
		t.Errorf("an attack in cast range is held: %v %v", a.Kind(), ok)
	}
	inRange = false
	self := []botclient.Step{{Skill: plainSkill, Target: botclient.TargetSelf}}
	if a, ok := r.c.RotationCast(mobID, self, false, now); !ok || a.Skill() != plainSkill {
		t.Errorf("a self step is held by Ultimate Defense: %v %v", a.Kind(), ok)
	}
}

// TestSelfStepOfTargetOne: a self step whose skill the server casts on the
// selected creature (datapack target ONE) selects the bot first, then casts
// through the side cast once it is the target.
func TestSelfStepOfTargetOne(t *testing.T) {
	r := fought(t, Hooks{}, windStrike)
	rot := []botclient.Step{{Skill: windStrike, Target: botclient.TargetSelf}}
	now := at(time.Second)
	a, ok := r.c.RotationCast(mobID, rot, false, now)
	if !ok || a.Kind() != botclient.ActSelect || a.Object() != selfID {
		t.Fatalf("the self step: %v on %d ok %v, want a select of the bot", a.Kind(), a.Object(), ok)
	}
	if _, ok := r.c.SideCasting(mobID, now); ok {
		t.Error("the side cast is due on another creature")
	}
	r.w.Target = selfID
	a, ok = r.c.SideCasting(selfID, now)
	if !ok || a.Kind() != botclient.ActCast || a.Skill() != windStrike || a.Object() != selfID {
		t.Errorf("SideCasting on the bot = %v skill %d on %d ok %v, want the cast", a.Kind(), a.Skill(), a.Object(), ok)
	}
	if _, ok := r.c.SideCasting(selfID, now); ok {
		t.Error("the side cast is due twice")
	}
}

// TestSustainOnTarget: the drain step casts on the bot's target while it may be
// fought; seated, the bot stands up first; a target the bot is restrained from
// or may not fight is skipped.
func TestSustainOnTarget(t *testing.T) {
	rot := []botclient.Step{{Skill: botclient.SkillDrainHealth, Target: botclient.TargetEnemy, SelfHPBelow: 70}}
	now := at(time.Second)
	tests := []struct {
		name  string
		setup func(r *rig)
		want  botclient.ActionKind
	}{
		{"a drain on the target", func(*rig) {}, botclient.ActCast},
		{"seated: stand up first", func(r *rig) { r.w.Self.Sitting = true }, botclient.ActSitStand},
		{"not to be fought", func(r *rig) { r.w.Objects[mobID].Attackable = false }, botclient.ActHold},
		{"no target", func(r *rig) { r.w.Target = 0 }, botclient.ActHold},
		{"the bot itself targeted", func(r *rig) { r.w.Target = selfID }, botclient.ActHold},
		{"restrained", func(r *rig) {
			r.p.Party.Restrain = true
			r.c.hooks.SelfHealer = func() bool { return true }
			r.c.hooks.Slot = func() botclient.Command { return botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead"} }
			r.w.Apply(botclient.PartySmallWindowAll{LeaderID: 0x30000001, Members: []botclient.PartyMember{{ObjectID: 0x30000001, Name: "Lead"}}}, t0)
		}, botclient.ActHold},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fought(t, Hooks{}, botclient.SkillDrainHealth)
			r.build = kitWith(botclient.ClassKit{Rotation: rot})
			r.w.Self.HP = 30
			tt.setup(r)
			a, ok := r.c.Sustain(now)
			if a.Kind() != tt.want || ok != (tt.want != botclient.ActHold) {
				t.Fatalf("Sustain = %v ok %v, want %v", a.Kind(), ok, tt.want)
			}
			if tt.want == botclient.ActCast && (a.Skill() != botclient.SkillDrainHealth || a.Object() != mobID) {
				t.Errorf("the drain is skill %d on %d, want it on the target", a.Skill(), a.Object())
			}
		})
	}
}
