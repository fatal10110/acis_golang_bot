package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

const (
	healSkill  = int32(1011)
	partyHeal  = int32(1217)
	mpHealSkil = int32(1013)
	mateID     = int32(0x10000009)
)

// healer is a rig that knows the heals, with a party of the bot and a mate in
// sight: the mate's HP percent is mateHP.
func healer(t *testing.T, mateHP int32, p *botclient.Persona, hooks Hooks) *rig {
	t.Helper()
	r := newRig(t, nil, Point{}, p, travelMap(), hooks)
	r.build = facts.Build{Build: botclient.Build{
		Thresholds: thresholds,
		Kit: botclient.ClassKit{Heals: []botclient.Heal{
			{Skill: healSkill, HP: 50},
			{Skill: partyHeal, HP: 50, Members: 2},
			{Skill: mpHealSkil, HP: 40, MP: true},
		}},
	}}
	r.know(healSkill, partyHeal, mpHealSkil)
	r.w.Apply(botclient.CharInfo{ObjectID: mateID, Name: "Mate", Pos: Point{X: 50}, RunSpeed: 100}, t0)
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{
		{ObjectID: mateID, HP: mateHP, MaxHP: 100, MP: 100, MaxMP: 100, ClassID: 10},
	}}, t0)
	return r
}

// TestRuleHeal: the party heal of the row "heal".
func TestRuleHeal(t *testing.T) {
	now := at(time.Second)
	t.Run("a mate under the heal's HP: select it, then cast", func(t *testing.T) {
		r := healer(t, 30, nil, Hooks{})
		a, ok := r.c.RuleHeal(now)
		if !ok || a.Kind() != botclient.ActSelect || a.Object() != mateID {
			t.Fatalf("= %v %v on %d, want the select of the mate", a.Kind(), ok, a.Object())
		}
		r.w.Target = mateID
		a, ok = r.c.RuleHeal(now)
		if !ok || a.Kind() != botclient.ActCast || a.Skill() != healSkill || a.Object() != mateID {
			t.Fatalf("= %v %v skill %d on %d, want Heal on the mate", a.Kind(), ok, a.Skill(), a.Object())
		}
	})
	t.Run("nobody wounded: no match", func(t *testing.T) {
		r := healer(t, 90, nil, Hooks{})
		if _, ok := r.c.RuleHeal(now); ok {
			t.Error("matched with nobody wounded")
		}
	})
	t.Run("no heals in the kit: no match", func(t *testing.T) {
		r := healer(t, 30, nil, Hooks{})
		r.build = facts.Build{}
		if _, ok := r.c.RuleHeal(now); ok {
			t.Error("matched with no heal")
		}
	})
	t.Run("two wounded: the party heal on the bot, no select", func(t *testing.T) {
		r := healer(t, 30, nil, Hooks{})
		r.w.Self.HP = 30
		r.build.Kit.Heals = []botclient.Heal{{Skill: partyHeal, HP: 50, Members: 2}}
		a, ok := r.c.Heal(selfID, now)
		if !ok || a.Kind() != botclient.ActCast || a.Skill() != partyHeal || a.Object() != selfID {
			t.Errorf("= %v %v skill %d on %d, want the party heal on the bot", a.Kind(), ok, a.Skill(), a.Object())
		}
	})
	t.Run("MP under SitMP out of combat: left to the rest", func(t *testing.T) {
		r := healer(t, 30, nil, Hooks{})
		r.w.Self.MP = 10
		if _, ok := r.c.RuleHeal(now); ok {
			t.Error("matched with MP under SitMP out of combat")
		}
		r.w.Self.InCombat = true
		if _, ok := r.c.RuleHeal(now); !ok {
			t.Error("no heal in combat with low MP")
		}
	})
	t.Run("a heal in flight is waited out while anyone is wounded", func(t *testing.T) {
		r := healer(t, 30, nil, Hooks{})
		r.send(castAction(healSkill, mateID, false, false), t0)
		a, ok := r.c.RuleHeal(now)
		if !ok || a.Kind() != botclient.ActHold {
			t.Errorf("= %v %v, want a held turn", a.Kind(), ok)
		}
	})
	t.Run("the MP heal goes to a mate under its MP", func(t *testing.T) {
		r := healer(t, 90, nil, Hooks{})
		r.w.Party.Members[mateID].MP = 10
		r.w.Target = mateID
		a, ok := r.c.RuleHeal(now)
		if !ok || a.Skill() != mpHealSkil || a.Object() != mateID {
			t.Errorf("= %v %v skill %d on %d, want the MP heal on the mate", a.Kind(), ok, a.Skill(), a.Object())
		}
		r.w.Party.Members[mateID].ClassID = botclient.RechargeClasses[0]
		if _, ok := r.c.RuleHeal(now); ok {
			t.Error("an MP heal for a class that knows Recharge")
		}
	})
}

// TestSupportGate: a flagged mate is healed only when the persona supports
// flagged players, or pvp's gate says so; a party skill waits while one is in
// reach.
func TestSupportGate(t *testing.T) {
	now := at(time.Second)
	flag := func(r *rig) { r.w.Objects[mateID].PvPFlag = 1 }
	t.Run("a flagged mate is left", func(t *testing.T) {
		r := healer(t, 30, &botclient.Persona{}, Hooks{})
		flag(r)
		if ids := r.c.patients(now); len(ids) != 1 || ids[0] != selfID {
			t.Errorf("patients = %v, want the bot alone", ids)
		}
		if !r.c.partySkillHeld(now) {
			t.Error("a party skill goes with a flagged mate in reach")
		}
		if _, ok := r.c.RuleHeal(now); ok {
			t.Error("healed a flagged mate")
		}
	})
	t.Run("SupportFlagged heals it", func(t *testing.T) {
		p := &botclient.Persona{}
		p.PvP.SupportFlagged = true
		r := healer(t, 30, p, Hooks{})
		flag(r)
		if ids := r.c.patients(now); len(ids) != 2 {
			t.Errorf("patients = %v, want both", ids)
		}
		if r.c.partySkillHeld(now) {
			t.Error("a party skill is held with the gate open")
		}
	})
	t.Run("pvp's gate answers for it", func(t *testing.T) {
		r := healer(t, 30, &botclient.Persona{}, Hooks{SupportAllowed: func(int32, *botclient.Object, time.Time) bool { return true }})
		flag(r)
		if ids := r.c.patients(now); len(ids) != 2 {
			t.Errorf("patients = %v, want both", ids)
		}
	})
	t.Run("the leader is first", func(t *testing.T) {
		r := healer(t, 30, nil, Hooks{})
		r.w.Party.LeaderID = mateID
		if ids := r.c.Patients(now); len(ids) != 2 || ids[0] != mateID {
			t.Errorf("patients = %v, want the leader first", ids)
		}
	})
}
