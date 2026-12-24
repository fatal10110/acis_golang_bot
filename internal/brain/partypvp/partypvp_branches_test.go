package partypvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

const (
	summonID = int32(0x20000090)
	peelSkil = nukeSkill
)

var healKit = botclient.ClassKit{Heals: []botclient.Heal{{Skill: battleHeal, HP: 60}}}

// TestPartyFoePeel: with a Peel step ready the party fights the enemy hitting its
// leader, before the latest attacker; with none, the latest attacker.
func TestPartyFoePeel(t *testing.T) {
	for _, tt := range []struct {
		name string
		kit  botclient.ClassKit
		want int32
	}{
		{"a ready peel step", botclient.ClassKit{PvP: []botclient.Step{{Skill: peelSkil, Peel: true}}}, foe1},
		{"no peel step", nukeKit, foe2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 4, tt.kit)
			r.hit(foe1, leaderID, at(time.Second))
			r.hit(foe2, knID, at(2*time.Second))
			if got := r.pp.PartyFoe(at(3 * time.Second)); got != tt.want {
				t.Errorf("PartyFoe = %#x, want %#x", got, tt.want)
			}
		})
	}
}

// summon feeds a summon of the player named owner, hitting the KN at now.
func (r *rig) summon(owner string, now time.Time) {
	r.t.Helper()
	r.feed(botclient.NPCInfo{ObjectID: summonID, NPCID: 14001, Summon: true, Attackable: true, Title: owner, Pos: Point{X: 50, Y: 300}, PvPFlag: 1}, now)
	r.hit(summonID, knID, now)
}

// TestHitters: a summon's hit is credited to its owner when in sight and fightable,
// and dropped otherwise; a hit past the attacker window is dropped.
func TestHitters(t *testing.T) {
	for _, tt := range []struct {
		name    string
		prepare func(r *rig)
		now     time.Duration
		want    int32
	}{
		{"the owner in sight", func(r *rig) { r.summon("foe1", at(time.Second)) }, 2 * time.Second, foe1},
		{"the owner out of sight", func(r *rig) { r.summon("ghost", at(time.Second)) }, 2 * time.Second, 0},
		{"the owner not fightable", func(r *rig) {
			r.feed(botclient.CharInfo{ObjectID: foe1, Name: "foe1", ClassID: 0, Pos: foe1Pos}, at(time.Second))
			r.summon("foe1", at(time.Second))
		}, 2 * time.Second, 0},
		{"a hit past the window", func(r *rig) { r.summon("foe1", at(time.Second)) }, 2*time.Second + botclient.AttackerWindow, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 10, nukeKit)
			tt.prepare(r)
			got := r.pp.hitters(at(tt.now))
			if tt.want == 0 {
				if len(got) != 0 {
					t.Errorf("hitters = %v, want none", got)
				}
				return
			}
			if h, ok := got[tt.want]; !ok || h.victim != knID || len(got) != 1 {
				t.Errorf("hitters = %v, want the one hit on the KN credited to %#x", got, tt.want)
			}
		})
	}
	t.Run("the party fights the owner", func(t *testing.T) {
		r := newRig(t, 10, nukeKit)
		r.hit(foe1, knID, at(time.Second))
		r.summon("foe2", at(2*time.Second))
		if got := r.pp.PartyFoe(at(3 * time.Second)); got != foe2 {
			t.Errorf("PartyFoe = %#x, want the summon's owner %#x", got, foe2)
		}
	})
}

// TestPartyFoeHealerPrior: an enemy of the Healer archetype is the enemy healer with no
// heal seen, ahead of the latest attacker, while it is within reach.
func TestPartyFoeHealerPrior(t *testing.T) {
	r := newRig(t, 10, nukeKit)
	r.hit(foe2, knID, at(time.Second))
	r.hit(foe1, knID, at(2*time.Second))
	if got := r.pp.PartyFoe(at(3 * time.Second)); got != foe1 {
		t.Fatalf("PartyFoe = %#x with no healer, want the latest attacker %#x", got, foe1)
	}
	r.p.Opponent(foe2).Archetype = charmodel.Healer
	if !r.p.Opponent(foe2).HealedAt.IsZero() {
		t.Fatal("a heal was seen")
	}
	if got := r.pp.PartyFoe(at(3 * time.Second)); got != foe2 {
		t.Errorf("PartyFoe = %#x, want the Healer archetype %#x", got, foe2)
	}
	r.feed(botclient.CharInfo{ObjectID: foe2, Name: "foe2", ClassID: 15, Pos: Point{X: 5000, Y: 5000}, PvPFlag: 1}, at(2*time.Second))
	if got := r.pp.PartyFoe(at(3 * time.Second)); got != foe1 {
		t.Errorf("PartyFoe = %#x with the healer out of reach, want the latest attacker %#x", got, foe1)
	}
}

// TestFightRuleHolds: a bot that fights stands up first and waits out a cast of its own
// before it turns to another target.
func TestFightRuleHolds(t *testing.T) {
	r := newRig(t, 10, nukeKit)
	r.hit(foe1, knID, at(time.Second))
	now := at(2 * time.Second)
	r.w.Self.Sitting = true
	if a, ok := r.pp.FightRule(now); !ok || a.Kind() != botclient.ActSitStand {
		t.Errorf("FightRule sitting = %v %v, want the stand toggle", a.Kind(), ok)
	}
	r.w.Self.Sitting = false
	r.w.Target = foe2
	r.w.Apply(botclient.MagicSkillUse{CasterID: selfID, TargetID: foe2, SkillID: nukeSkill, Level: 1, HitTime: 2 * time.Second}, now)
	if a, ok := r.pp.FightRule(now.Add(100 * time.Millisecond)); !ok || a.Kind() != 0 {
		t.Errorf("FightRule casting at another = %v %v, want a hold", a.Kind(), ok)
	}
}

// TestHealerStandHolds: the party's healer, with no navigation, stands up first, holds while
// it casts, while it walks and while it stands within the slack of its place.
func TestHealerStandHolds(t *testing.T) {
	for _, tt := range []struct {
		name string
		edit func(r *rig, now time.Time)
		self Point
		want botclient.ActionKind
	}{
		{"sitting", func(r *rig, _ time.Time) { r.w.Self.Sitting = true }, Point{}, botclient.ActSitStand},
		{"a cast in flight", func(r *rig, now time.Time) {
			r.w.Apply(botclient.MagicSkillUse{CasterID: selfID, TargetID: knID, SkillID: battleHeal, Level: 1, HitTime: 2 * time.Second}, now)
		}, Point{}, 0},
		{"within the slack of its place", func(*rig, time.Time) {}, Point{Y: -400}, 0},
		{"already walking", func(r *rig, now time.Time) {
			r.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Origin: Point{}, Dest: Point{Y: -400}}, now)
		}, Point{}, 0},
		{"walking to it", func(r *rig, _ time.Time) {}, Point{}, botclient.ActMove},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 15, healKit)
			r.hit(foe1, knID, at(time.Second))
			now := at(2 * time.Second)
			r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: tt.self}, now)
			tt.edit(r, now)
			if a, ok := r.pp.FightRule(now); !ok || a.Kind() != tt.want {
				t.Errorf("FightRule = %v %v, want kind %v", a.Kind(), ok, tt.want)
			}
		})
	}
}

// TestHealerStandNav: with navigation the healer walks to its place by the walker and
// gives the turn back when no route leads there.
func TestHealerStandNav(t *testing.T) {
	n := splitNav(t)
	// The ground is open east and south of the origin, split in two by a wall: the
	// bot at X 2000 and its leader beside it are on one side, a leader at X 9000 on
	// the other.
	for _, tt := range []struct {
		name   string
		leader Point
		walker bool
		want   botclient.ActionKind
		wantOK bool
	}{
		{"a route to the place", Point{X: 2000, Y: 1800}, true, botclient.ActMove, true},
		{"no route to the place", Point{X: 9000, Y: 1800}, true, 0, false},
		{"no walker", Point{X: 2000, Y: 1800}, false, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 15, healKit)
			r.withNav(n)
			if !tt.walker {
				r.pp.d.Walker = nil
			}
			now := at(2 * time.Second)
			r.place(Point{X: 2000, Y: 2000}, tt.leader, Point{X: tt.leader.X, Y: 2300}, Point{X: tt.leader.X + 300, Y: 2300}, now)
			r.hit(foe1, knID, now)
			a, ok := r.pp.FightRule(now.Add(time.Second))
			if ok != tt.wantOK || a.Kind() != tt.want {
				t.Errorf("FightRule = %v %v, want kind %v ok %v", a.Kind(), ok, tt.want, tt.wantOK)
			}
		})
	}
}

// TestBuffRuleRetry: a self buff goes out once per buffRetry: not again within it, again
// after it.
func TestBuffRuleRetry(t *testing.T) {
	k := botclient.ClassKit{PvP: []botclient.Step{{Skill: deflectSkil, Target: botclient.TargetSelf, Vs: []charmodel.Archetype{charmodel.Archer}}}}
	r := newRig(t, 4, k)
	r.pp.d.Buffs = buffs.New(buffs.Deps{World: r.w, Persona: r.persona, Cfg: r.pp.d.Cfg, Build: r.pp.d.Build, Combat: r.c})
	r.hit(foe1, knID, at(time.Second))
	r.p.Opponent(foe1).Archetype = charmodel.Archer
	now := at(2 * time.Second)
	a, ok := r.pp.BuffRule(now)
	if !ok || a.Skill() != deflectSkil {
		t.Fatalf("BuffRule = %v %v, want Deflect Arrow", a.Kind(), ok)
	}
	r.pp.d.Buffs.Sent(a, now)
	r.hit(foe1, knID, now.Add(buffRetry-time.Second))
	if a, ok := r.pp.BuffRule(now.Add(buffRetry - time.Second)); ok {
		t.Errorf("BuffRule = %v within buffRetry of the cast, want none", a.Kind())
	}
	r.hit(foe1, knID, now.Add(buffRetry))
	if a, ok := r.pp.BuffRule(now.Add(buffRetry)); !ok || a.Skill() != deflectSkil {
		t.Errorf("BuffRule = %v %v after buffRetry, want Deflect Arrow again", a.Kind(), ok)
	}
}
