package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPullPassesOverAHelperCaller: a Damage member pulls no Imperial
// Gravekeeper, whose hits call more monsters (datapack.CallsHelpers, #1628),
// neither as the nearest monster nor as the target already selected; one that
// attacks the bot is fought by rule "attacked".
func TestPullPassesOverAHelperCaller(t *testing.T) {
	const (
		gravekeeper = int32(27181)
		keeperID    = int32(0x20000099)
	)
	// keeper is the pull rig with a Gravekeeper nearer the bot than its monster.
	keeper := func(t *testing.T) (*frig, Point) {
		t.Helper()
		f, lead := pullRig(t)
		at := Point{X: lead.X + 50, Y: lead.Y}
		f.w.Apply(botclient.NPCInfo{ObjectID: keeperID, NPCID: gravekeeper, Attackable: true, Pos: at}, t0)
		return f, at
	}
	now := at(time.Second)
	t.Run("a plain monster farther is pulled", func(t *testing.T) {
		f, _ := keeper(t)
		if a, ok := f.p.Pull(now); !ok || a.Object() != mobID {
			t.Errorf("Pull = %v %#x %v, want a pull of %#x", a.Kind(), a.Object(), ok, mobID)
		}
	})
	t.Run("not kept as the selected target", func(t *testing.T) {
		f, _ := keeper(t)
		f.w.Target = keeperID
		if a, ok := f.p.Pull(now); !ok || a.Object() != mobID {
			t.Errorf("Pull = %v %#x %v, want a pull of %#x", a.Kind(), a.Object(), ok, mobID)
		}
	})
	t.Run("alone, none is pulled", func(t *testing.T) {
		f, _ := keeper(t)
		delete(f.w.Objects, mobID)
		if a, ok := f.p.Pull(now); ok {
			t.Errorf("Pull = %v %#x, want none", a.Kind(), a.Object())
		}
	})
	t.Run("fought when it attacks", func(t *testing.T) {
		f, keeperAt := keeper(t)
		f.w.Apply(botclient.Attack{AttackerID: keeperID, Pos: keeperAt, Hits: []botclient.AttackHit{{TargetID: f.w.Self.ObjectID, Damage: 5}}}, now)
		f.w.Self.InCombat = true
		if a, ok := f.p.follow.d.Combat.RuleAttacked(now); !ok || a.Object() != keeperID {
			t.Errorf("RuleAttacked = %v %#x %v, want the attacker %#x", a.Kind(), a.Object(), ok, keeperID)
		}
	})
}
