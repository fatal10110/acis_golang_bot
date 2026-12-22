package buffs

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// selfBuff is the kit buff of the SELF-target skill.
var selfBuff = botclient.Buff{Skill: skillSelf, Self: true}

// TestRule holds the rebuff row's order: none in combat, then the Sighted step
// of pvp, then the kit buffs.
func TestRule(t *testing.T) {
	sighted := botclient.Action{}
	sighted.SetKind(botclient.ActCast)
	sighted.SetSkill(112)
	tests := []struct {
		name     string
		kit      botclient.ClassKit
		combat   bool
		sighted  bool
		wantSkil int32
	}{
		{name: "a kit buff missing", kit: botclient.ClassKit{Buffs: []botclient.Buff{selfBuff}}, wantSkil: skillSelf},
		{name: "none in combat", kit: botclient.ClassKit{Buffs: []botclient.Buff{selfBuff}}, combat: true},
		{name: "no buffs", kit: botclient.ClassKit{}},
		{name: "the sighted step comes first", kit: botclient.ClassKit{Buffs: []botclient.Buff{selfBuff}}, sighted: true, wantSkil: 112},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.kit, nil, skillSelf)
			r.w.Self.InCombat = tt.combat
			if tt.sighted {
				r.f.Hooks().Sighted = func([]botclient.Step, time.Time) (Action, bool) { return sighted, true }
			}
			skill, _ := cast(r.f.Rule(t0))
			if skill != tt.wantSkil {
				t.Errorf("Rule casts %d, want %d", skill, tt.wantSkil)
			}
		})
	}
}

// TestKitRebuffRetry holds the buff to one cast per buff per target per
// buffRetry, and to none while its effect lasts.
func TestKitRebuffRetry(t *testing.T) {
	r := newRig(t, botclient.ClassKit{Buffs: []botclient.Buff{selfBuff}}, nil, skillSelf)
	skill, on := cast(r.f.Rule(t0))
	if skill != skillSelf || on != selfID {
		t.Fatalf("Rule casts %d on %d, want %d on the bot", skill, on, skillSelf)
	}
	sent := botclient.Action{}
	sent.SetKind(botclient.ActCast)
	sent.SetSkill(skillSelf)
	sent.SetObject(selfID)
	r.f.Sent(sent, t0)
	if got := r.f.BuffedAt(selfID, skillSelf); !got.Equal(t0) {
		t.Fatalf("BuffedAt = %v, want the cast's time", got)
	}
	for _, d := range []time.Duration{time.Second, buffRetry - time.Second} {
		if skill, _ := cast(r.f.Rule(at(d))); skill != 0 {
			t.Errorf("Rule at %v casts %d, want none before the retry", d, skill)
		}
	}
	if skill, _ := cast(r.f.Rule(at(buffRetry))); skill != skillSelf {
		t.Errorf("Rule at the retry casts %d, want %d again", skill, skillSelf)
	}
	// The effect shows with 20 minutes left: due only once it runs low.
	r.w.Buffs = botclient.Buffs{skillSelf: at(20 * time.Minute)}
	r.w.BuffLevels = map[int32]int32{skillSelf: 1}
	if skill, _ := cast(r.f.Rule(at(2 * buffRetry))); skill != 0 {
		t.Errorf("Rule with the effect on casts %d, want none", skill)
	}
	if skill, _ := cast(r.f.Rule(at(20*time.Minute - 10*time.Second))); skill != skillSelf {
		t.Errorf("Rule with the effect running out casts %d, want %d", skill, skillSelf)
	}
}

// TestKitRebuffTargets holds who a buff goes on: a Party buff on the bot, a
// one-target buff the patient, a Self one the bot only, and the weapon gate.
func TestKitRebuffTargets(t *testing.T) {
	tests := []struct {
		name  string
		buff  botclient.Buff
		known []int32
		skill int32
		on    int32
	}{
		{"a party buff is cast on the bot", botclient.Buff{Skill: skillParty, Party: true}, []int32{skillParty}, skillParty, selfID},
		{"a self buff", selfBuff, []int32{skillSelf}, skillSelf, selfID},
		{"a skill the bot does not know is not cast", botclient.Buff{Skill: skillSelf, Self: true}, nil, 0, 0},
		{"a weapon the bot does not wield", botclient.Buff{Skill: skillSelf, Self: true, Weapons: []string{"BOW"}}, []int32{skillSelf}, 0, 0},
		{"fists", botclient.Buff{Skill: skillSelf, Self: true, Weapons: []string{"FIST"}}, []int32{skillSelf}, skillSelf, selfID},
		{"a class the bot is not", botclient.Buff{Skill: skillSelf, Self: true, Members: []int32{11}}, []int32{skillSelf}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.ClassKit{Buffs: []botclient.Buff{tt.buff}}, nil, tt.known...)
			skill, on := cast(r.f.KitRebuff(r.kit.Buffs, t0))
			if skill != tt.skill || on != tt.on {
				t.Errorf("KitRebuff casts %d on %d, want %d on %d", skill, on, tt.skill, tt.on)
			}
		})
	}

	// A one-target buff selects the patient first.
	r := newRig(t, botclient.ClassKit{Buffs: []botclient.Buff{{Skill: skillOne}}}, nil, skillOne)
	if a, ok := r.f.KitRebuff(r.kit.Buffs, t0); !ok || a.Kind() != botclient.ActSelect {
		t.Errorf("KitRebuff of a one-target buff = %v %v, want the bot selected first", a.Kind(), ok)
	}
	r.w.Target = selfID
	if skill, on := cast(r.f.KitRebuff(r.kit.Buffs, t0)); skill != skillOne || on != selfID {
		t.Errorf("KitRebuff with the bot selected casts %d on %d, want %d on the bot", skill, on, skillOne)
	}
}

// TestCubic holds the cubic summon: due while the cubic is missing and under the
// cap, skipped and logged once without its reagent, and cast with it.
func TestCubic(t *testing.T) {
	buff := botclient.Buff{Skill: skillCubic, Self: true, Cubic: 7}
	r := newRig(t, botclient.ClassKit{Buffs: []botclient.Buff{buff}}, nil, skillCubic)
	for range 3 {
		if skill, _ := cast(r.f.KitRebuff(r.kit.Buffs, t0)); skill != 0 {
			t.Fatalf("KitRebuff casts %d with no Crystal: D, want none", skill)
		}
	}
	if n := strings.Count(r.log.String(), "cubic skipped"); n != 1 {
		t.Errorf("the skip is logged %d times, want once: %q", n, r.log.String())
	}
	r.carry(botclient.Item{ObjectID: 9, TemplateID: crystalD, Count: 2})
	if skill, _ := cast(r.f.KitRebuff(r.kit.Buffs, t0)); skill != skillCubic {
		t.Fatalf("KitRebuff with the reagent casts %d, want %d", skill, skillCubic)
	}
	// The cubic is up: no second summon; a cap of one holds a second kind off.
	r.w.Self.Cubics = []int32{7}
	if skill, _ := cast(r.f.KitRebuff(r.kit.Buffs, t0)); skill != 0 {
		t.Errorf("KitRebuff with the cubic up casts %d, want none", skill)
	}
	r.w.Self.Cubics = []int32{8}
	if skill, _ := cast(r.f.KitRebuff(r.kit.Buffs, t0)); skill != 0 {
		t.Errorf("KitRebuff at the cubic cap casts %d, want none", skill)
	}
	r.w.Skills[botclient.SkillCubicMastery] = botclient.KnownSkill{ID: botclient.SkillCubicMastery, Level: 1}
	if skill, _ := cast(r.f.KitRebuff(r.kit.Buffs, t0)); skill != skillCubic {
		t.Errorf("KitRebuff with Cubic Mastery casts %d, want %d", skill, skillCubic)
	}
}

// TestSent holds the record of the casts: a kit buff's and a PvP self step's, no
// other cast, and the entries older than buffRetry dropped.
func TestSent(t *testing.T) {
	k := botclient.ClassKit{
		Buffs: []botclient.Buff{selfBuff},
		PvP:   []botclient.Step{{Skill: 112, Target: botclient.TargetSelf}, {Skill: 113, Target: botclient.TargetEnemy}},
	}
	r := newRig(t, k, nil)
	send := func(skill, on int32, now time.Time) {
		a := botclient.Action{}
		a.SetKind(botclient.ActCast)
		a.SetSkill(skill)
		a.SetObject(on)
		r.f.Sent(a, now)
	}
	send(skillSelf, selfID, t0)
	send(112, selfID, t0)
	send(113, 55, t0)
	send(999, selfID, t0)
	for _, tt := range []struct {
		skill, on int32
		want      bool
	}{{skillSelf, selfID, true}, {112, selfID, true}, {113, 55, false}, {999, selfID, false}} {
		if got := !r.f.BuffedAt(tt.on, tt.skill).IsZero(); got != tt.want {
			t.Errorf("BuffedAt(%d, %d) recorded = %v, want %v", tt.on, tt.skill, got, tt.want)
		}
	}
	send(skillSelf, 56, at(2*buffRetry))
	if !r.f.BuffedAt(selfID, skillSelf).IsZero() || r.f.BuffedAt(56, skillSelf).IsZero() {
		t.Error("the old entry was kept or the new one dropped")
	}
}
