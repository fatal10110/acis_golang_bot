package partypvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

var nukeKit = botclient.ClassKit{Rotation: []botclient.Step{{Skill: nukeSkill}}}

// TestPartyFight: a bot fights as a party in a party and out of a duel, never alone and
// never inside a duel.
func TestPartyFight(t *testing.T) {
	r := newRig(t, 10, nukeKit)
	if !r.pp.PartyFight(t0) {
		t.Error("a member of a party does not fight as one")
	}
	r.feed(botclient.SystemMessage{ID: botclient.MsgYouAcceptedS1Duel, Text: [2]string{"foe1"}}, t0)
	r.feed(botclient.ExDuelStart{}, at(time.Second))
	if r.pp.PartyFight(at(2 * time.Second)) {
		t.Error("a bot in a duel fights as a party")
	}
	r.feed(botclient.PartySmallWindowAll{}, at(3*time.Second))
	r.feed(botclient.ExDuelEnd{}, at(3*time.Second))
	if r.pp.PartyFight(at(4 * time.Second)) {
		t.Error("a bot with no party fights as one")
	}
}

// TestStrike: a hit of a player outside the party on a member is a party hit (a hit on the
// bot itself is not one for the reaction, which wakes as before), a hit of the party is a
// strike of it, and a hit of a monster or on a stranger is neither.
func TestStrike(t *testing.T) {
	r := newRig(t, 10, nukeKit)
	r.feed(botclient.NPCInfo{ObjectID: 0x20000090, NPCID: 20001, Attackable: true, Pos: Point{X: 50}}, t0)
	for _, tt := range []struct {
		name             string
		attacker, target int32
		want             bool
	}{
		{"a foe on a member", foe1, knID, true},
		{"a foe on the bot", foe1, selfID, false},
		{"a foe on a stranger", foe1, foe2, false},
		{"a monster on a member", 0x20000090, knID, false},
		{"an unseen attacker", 0x20000091, knID, false},
		{"a member on a foe", knID, foe1, false},
	} {
		if got := r.pp.Strike(tt.attacker, tt.target, t0); got != tt.want {
			t.Errorf("%s: Strike = %v, want %v", tt.name, got, tt.want)
		}
	}
	if !r.pp.struckBy(foe1, t0) || r.pp.struckBy(foe2, t0) {
		t.Error("the struck record names the creature a member hit and nobody else")
	}
	if r.pp.struckBy(foe1, t0.Add(botclient.AttackerWindow+time.Second)) {
		t.Error("a strike counts past the attacker window")
	}
	if _, ok := r.pp.hits[foe1]; !ok || len(r.pp.hits) != 1 {
		t.Errorf("hits = %v, want the one foe's", r.pp.hits)
	}
}

// TestForget: what left sight is dropped, the bot's own warp drops all of it, and a summon
// announced as a non-summon drops nothing (the present brain keeps its hits).
func TestForget(t *testing.T) {
	r := newRig(t, 10, nukeKit)
	r.hit(foe1, knID, t0)
	r.hit(foe2, knID, t0)
	r.hit(knID, foe1, t0)
	r.feed(botclient.DeleteObject{ObjectID: foe1}, at(time.Second))
	if _, ok := r.pp.hits[foe1]; ok || r.pp.struckBy(foe1, at(time.Second)) {
		t.Error("an object that left sight is still held")
	}
	if _, ok := r.pp.hits[foe2]; !ok {
		t.Error("another object's hit was dropped")
	}
	r.feed(botclient.TeleportToLocation{ObjectID: selfID}, at(2*time.Second))
	if len(r.pp.hits) != 0 || len(r.pp.struck) != 0 {
		t.Errorf("hits %v struck %v after the bot's own warp, want none", r.pp.hits, r.pp.struck)
	}
	// The warp cleared the world: the foe comes into sight again, and hits a member.
	r.feed(botclient.CharInfo{ObjectID: foe2, Name: "foe2", ClassID: 10, Pos: foe2Pos, PvPFlag: 1}, at(3*time.Second))
	r.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{row(knID, "kn", 4, 100)}}, at(3*time.Second))
	r.hit(foe2, knID, at(3*time.Second))
	r.p.Hooks().ForgetPet(foe2)
	if _, ok := r.pp.hits[foe2]; !ok {
		t.Error("ForgetPet dropped the hits of the object, which the present brain keeps")
	}
}

// TestPartyFoe: the enemy the party fights is the hitter of a member under 30 % before the
// latest attacker, the enemy healer before both, the leader's target... and nobody without
// a hit.
func TestPartyFoe(t *testing.T) {
	t.Run("no enemy", func(t *testing.T) {
		r := newRig(t, 10, nukeKit)
		if got := r.pp.PartyFoe(at(time.Second)); got != 0 {
			t.Errorf("PartyFoe = %#x with no hit, want none", got)
		}
	})
	t.Run("the latest attacker", func(t *testing.T) {
		r := newRig(t, 10, nukeKit)
		r.hit(foe1, knID, at(time.Second))
		r.hit(foe2, knID, at(2*time.Second))
		if got := r.pp.PartyFoe(at(3 * time.Second)); got != foe2 {
			t.Errorf("PartyFoe = %#x, want the latest attacker %#x", got, foe2)
		}
	})
	t.Run("the pull of a weak member", func(t *testing.T) {
		r := newRig(t, 10, nukeKit)
		r.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{row(leaderID, "GM", 88, 100), row(knID, "kn", 4, 20)}}, t0)
		r.hit(foe1, knID, at(time.Second))
		r.hit(foe2, leaderID, at(2*time.Second))
		if got := r.pp.PartyFoe(at(3 * time.Second)); got != foe1 {
			t.Errorf("PartyFoe = %#x, want the hitter of the member at 20 %%, %#x", got, foe1)
		}
	})
	t.Run("the enemy healer", func(t *testing.T) {
		r := newRig(t, 10, nukeKit)
		r.hit(foe1, knID, at(time.Second))
		r.hit(foe2, knID, at(2*time.Second))
		// foe2 heals foe1, which hit a member: foe2 is the enemy healer.
		r.w.Apply(botclient.MagicSkillUse{CasterID: foe2, TargetID: foe1, SkillID: battleHeal, Level: 1, HitTime: time.Second}, at(3*time.Second))
		if !r.p.Opponent(foe2).HealedAt.IsZero() {
			t.Fatal("marked before the cast was seen")
		}
		r.feed(botclient.MagicSkillUse{CasterID: foe2, TargetID: foe1, SkillID: battleHeal, Level: 1, HitTime: time.Second}, at(3*time.Second))
		if r.p.Opponent(foe2).HealedAt.IsZero() {
			t.Fatal("a heal on an enemy marked no healer")
		}
		r.hit(foe1, knID, at(4*time.Second))
		if got := r.pp.PartyFoe(at(5 * time.Second)); got != foe2 {
			t.Errorf("PartyFoe = %#x, want the enemy healer %#x first", got, foe2)
		}
		if got := r.pp.PartyFoe(at(5*time.Second + enemyHealerFor)); got == foe2 {
			t.Error("the enemy healer outlives enemyHealerFor")
		}
	})
	t.Run("an enemy out of the party's fight", func(t *testing.T) {
		r := newRig(t, 10, nukeKit)
		r.hit(foe1, knID, at(time.Second))
		if got := r.pp.PartyFoe(at(time.Second + botclient.AttackerWindow + time.Second)); got != 0 {
			t.Errorf("PartyFoe = %#x past the attacker window, want none", got)
		}
	})
}

// TestPeels: a hit on the leader or on a member of a Healer row is peeled, a hit on the
// bot or on a plain member is not.
func TestPeels(t *testing.T) {
	r := newRig(t, 4, nukeKit)
	r.feed(botclient.CharInfo{ObjectID: clID, Name: "cl", ClassID: 15, Pos: Point{X: -100}}, t0)
	r.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{
		row(leaderID, "GM", 88, 100), row(knID, "kn", 4, 100), row(clID, "cl", 15, 100),
	}}, t0)
	for _, tt := range []struct {
		name   string
		victim int32
		want   bool
	}{
		{"the leader", leaderID, true}, {"a healer", clID, true}, {"a plain member", knID, false}, {"the bot", selfID, false},
	} {
		r.pp.hits = nil
		r.hit(foe1, tt.victim, at(time.Second))
		if got := r.pp.Peels(foe1, at(2*time.Second)); got != tt.want {
			t.Errorf("%s: Peels = %v, want %v", tt.name, got, tt.want)
		}
	}
	if r.pp.Peels(foe2, at(2*time.Second)) {
		t.Error("an enemy that hit nobody is peeled")
	}
}

// TestSelfHealer: a Healer row with a heal in its kit is the party's healer, a Healer row
// without one and any other row is not.
func TestSelfHealer(t *testing.T) {
	heals := botclient.ClassKit{Heals: []botclient.Heal{{Skill: battleHeal, HP: 60}}}
	for _, tt := range []struct {
		name  string
		class int32
		kit   botclient.ClassKit
		want  bool
	}{
		{"a cleric with a heal", 15, heals, true},
		{"a cleric with none", 15, nukeKit, false},
		{"a mystic with a heal", 10, heals, false},
	} {
		r := newRig(t, tt.class, tt.kit)
		if got := r.pp.SelfHealer(); got != tt.want {
			t.Errorf("%s: SelfHealer = %v, want %v", tt.name, got, tt.want)
		}
	}
	if row, _ := charmodel.ClassRow(15, false); row.Archetype() != charmodel.Healer {
		t.Fatal("the Cleric fixture plays no Healer row")
	}
}

// TestHealerStand: the party's healer holds behind its leader away from the enemies and
// walks there, straight without navigation, instead of fighting.
func TestHealerStand(t *testing.T) {
	r := newRig(t, 15, botclient.ClassKit{Heals: []botclient.Heal{{Skill: battleHeal, HP: 60}}})
	if a, ok := r.pp.FightRule(at(time.Second)); ok || a.Kind() != 0 {
		t.Error("the healer stands with no enemy")
	}
	r.hit(foe1, knID, at(time.Second))
	a, ok := r.pp.FightRule(at(2 * time.Second))
	if !ok || a.Kind() != botclient.ActMove {
		t.Fatalf("FightRule = %v %v, want a move to the stand", a.Kind(), ok)
	}
	// The leader stands 200 behind the bot at (0,-200) and the enemies in front of it:
	// the place is behindDist farther back along that line, 200 from the leader.
	pkt, err := botwire.DecodeClientPacket(a.Payload())
	if err != nil {
		t.Fatal(err)
	}
	m, isMove := pkt.(botwire.ClientMoveBackwardToLocation)
	if !isMove || m.To.Y != leaderPos.Y-behindDist || m.To.X < -behindSlack || m.To.X > behindSlack {
		t.Errorf("stands at %+v, want behind the leader at %v", pkt, leaderPos)
	}
	// An attacker on the bot itself is fought back by the attacked rule, not here.
	r.hit(foe1, selfID, at(3*time.Second))
	if _, ok := r.pp.FightRule(at(4 * time.Second)); ok {
		t.Error("the healer stands while an enemy hits it")
	}
}

// TestPartySleep: the side sleep of a party fight selects an enemy that neither the bot nor
// a member struck, then casts the sleep once it is selected; never the foe being fought, never
// an enemy a member hits, and never under reserve.
func TestPartySleep(t *testing.T) {
	rot := []botclient.Step{{Skill: sleepSkill}, {Skill: nukeSkill}}
	build := func(t *testing.T) *rig {
		r := newRig(t, 10, botclient.ClassKit{Rotation: rot})
		r.hit(foe1, knID, at(time.Second))
		r.hit(foe2, leaderID, at(time.Second))
		return r
	}
	t.Run("a sleep on the other enemy", func(t *testing.T) {
		r := build(t)
		now := at(2 * time.Second)
		a, ok := r.pp.PartySleep(foe2, rot, false, now)
		if !ok || a.Kind() != botclient.ActSelect || a.Object() != foe1 {
			t.Fatalf("PartySleep = %v %v object %#x, want a select of %#x", a.Kind(), ok, a.Object(), foe1)
		}
		r.w.Target = foe1
		a, ok = r.pp.PartySleep(foe2, rot, false, now.Add(100*time.Millisecond))
		if !ok || a.Kind() != botclient.ActCast || a.Skill() != sleepSkill || a.Object() != foe1 {
			t.Fatalf("PartySleep = %v %v skill %d object %#x, want the sleep on %#x", a.Kind(), ok, a.Skill(), a.Object(), foe1)
		}
	})
	t.Run("an enemy a member hits is left", func(t *testing.T) {
		r := build(t)
		r.hit(leaderID, foe1, at(time.Second))
		if a, ok := r.pp.PartySleep(foe2, rot, false, at(2*time.Second)); ok {
			t.Errorf("PartySleep = %v on an enemy a member hits", a.Kind())
		}
	})
	t.Run("an enemy that carries a DOT is left", func(t *testing.T) {
		r := build(t)
		r.feed(botclient.CharInfo{ObjectID: foe1, Name: "foe1", ClassID: 0, Pos: foe1Pos, PvPFlag: 1, Abnormal: 0x2}, at(time.Second))
		if a, ok := r.pp.PartySleep(foe2, rot, false, at(2*time.Second)); ok {
			t.Errorf("PartySleep = %v on an enemy carrying a DOT", a.Kind())
		}
	})
	t.Run("under reserve, or out of a party fight", func(t *testing.T) {
		r := build(t)
		if _, ok := r.pp.PartySleep(foe2, rot, true, at(2*time.Second)); ok {
			t.Error("PartySleep under reserve")
		}
		r.feed(botclient.PartySmallWindowAll{}, at(time.Second))
		if _, ok := r.pp.PartySleep(foe2, rot, false, at(2*time.Second)); ok {
			t.Error("PartySleep with no party")
		}
	})
	t.Run("no sleep in the rotation", func(t *testing.T) {
		r := build(t)
		if _, ok := r.pp.PartySleep(foe2, []botclient.Step{{Skill: nukeSkill}}, false, at(2*time.Second)); ok {
			t.Error("PartySleep with no sleep step")
		}
	})
}

// TestSleeps: a sleep skill is told by its type or its effect.
func TestSleeps(t *testing.T) {
	r := newRig(t, 10, botclient.ClassKit{Rotation: []botclient.Step{{Skill: sleepSkill}, {Skill: nukeSkill}}})
	if !r.pp.Sleeps(sleepSkill) || r.pp.Sleeps(nukeSkill) || r.pp.Sleeps(424242) {
		t.Error("Sleeps does not tell the sleep skill from the others")
	}
}

// TestBuffRule: a self buff gated by archetype goes on the bot while an enemy of that archetype
// is in the set (TestBuffRuleRetry holds the retry).
func TestBuffRule(t *testing.T) {
	k := botclient.ClassKit{PvP: []botclient.Step{{Skill: deflectSkil, Target: botclient.TargetSelf, Vs: []charmodel.Archetype{charmodel.Archer}}}}
	r := newRig(t, 4, k)
	r.hit(foe1, knID, at(time.Second))
	if a, ok := r.pp.BuffRule(at(2 * time.Second)); ok {
		t.Errorf("BuffRule = %v against a melee enemy, want none", a.Kind())
	}
	r.p.Opponent(foe1).Archetype = charmodel.Archer
	a, ok := r.pp.BuffRule(at(2 * time.Second))
	if !ok || a.Kind() != botclient.ActCast || a.Skill() != deflectSkil || a.Object() != selfID {
		t.Fatalf("BuffRule = %v %v skill %d, want Deflect Arrow on the bot", a.Kind(), ok, a.Skill())
	}
}
