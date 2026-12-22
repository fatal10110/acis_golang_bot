package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPkFightBack: a karma bot that answers a clean attacker (rule 7) starts
// PK mode's clock on it; the victim of a PK within pkEvery does not restart it,
// one past it is a new PK, and neither a flagged attacker nor a bot with no
// karma starts one (docs/pvp/karma.md "With karma").
func TestPkFightBack(t *testing.T) {
	flagged := botclient.PvPPolicy{ForceAttack: true, FightFlagged: true}
	tests := []struct {
		name   string
		policy botclient.PvPPolicy
		karma  int32
		flag   int32
		before time.Duration // when an earlier PK began on the attacker, -1 for none
		at     time.Duration
		start  bool
	}{
		{"a clean attacker", botclient.PvPPolicy{ForceAttack: true}, 50, 0, -1, 0, true},
		{"its victim within pkEvery", botclient.PvPPolicy{ForceAttack: true}, 50, 0, 0, pkEvery - time.Second, false},
		{"its victim past pkEvery", botclient.PvPPolicy{ForceAttack: true}, 50, 0, 0, pkEvery + time.Second, true},
		{"a flagged attacker", flagged, 50, 1, -1, 0, false},
		{"a bot with no karma", botclient.PvPPolicy{ForceAttack: true}, 0, 0, -1, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.policy, zones{}, Hooks{})
			r.p.Wire()
			r.w.Self.Karma = tt.karma
			r.player(foeID, foeName, Point{X: 30}, tt.flag, 0)
			now := at(tt.at)
			r.hit(foeID, now)
			if tt.before >= 0 {
				r.p.PkStart(foeID, at(tt.before))
			}
			r.p.PkFightBack(foeID, now)
			started := r.p.PkVictimID(now) == foeID && r.p.karma.lastPK.Equal(now)
			if started != tt.start {
				t.Errorf("PK clock restarted on the attacker = %v, want %v (victim %d, last PK %v)", started, tt.start, r.p.PkVictimID(now), r.p.karma.lastPK)
			}
		})
	}
	// Nothing, a monster and a creature out of sight start none.
	r := newRig(t, botclient.PvPPolicy{ForceAttack: true}, zones{}, Hooks{})
	r.p.Wire()
	r.w.Self.Karma = 50
	r.mob(mobID, Point{X: 30})
	r.hit(mobID, t0)
	r.p.PkFightBack(mobID, t0)
	r.p.PkFightBack(99, t0)
	if r.p.PkVictimID(t0) != 0 {
		t.Error("a monster or nobody started PK mode")
	}
}

// TestPvPCastForced: against a clean player the bot attacks by force, so the
// cast order plays only the non-debuff direct damage (a stun ahead of a nuke is
// dropped) and every skill at mutual war, where a forced offensive skill passes
// (docs/pvp/war.md "Hunting", docs/pvp/karma.md "PK mode").
func TestPvPCastForced(t *testing.T) {
	rot := []botclient.Step{
		{Skill: stunSkill, Target: botclient.TargetEnemy},
		{Skill: windStrike, Target: botclient.TargetEnemy},
	}
	tests := []struct {
		name string
		flag int32
		war  bool
		want int32
	}{
		{"a clean player", 0, false, windStrike},
		{"a clean player at mutual war", 0, true, stunSkill},
		{"a flagged player", 1, false, stunSkill},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := castRig(t)
			r.player(foeID, foeName, Point{X: 30}, tt.flag, 0)
			if tt.war {
				r.feed(botclient.RelationChanged{ObjectID: foeID, PvPFlag: uint8(tt.flag), Relation: mutualWar}, t0)
			}
			a, ok := r.p.PvPCast(foeID, rot, false, at(time.Second))
			if !ok || castOf(a) != tt.want {
				t.Errorf("the step is %v %d (%v), want a cast of %d", a.Kind(), castOf(a), ok, tt.want)
			}
		})
	}
}
