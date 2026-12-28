package farming

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestTargetPassesOverAHelperCaller: the Imperial Gravekeeper, whose hits call
// more monsters (datapack.CallsHelpers, #1628), is no farm target, neither as
// the nearest monster nor as the target already selected; one that attacks the
// bot is answered.
func TestTargetPassesOverAHelperCaller(t *testing.T) {
	const gravekeeper = int32(27181)
	now := at(time.Minute)
	// keeper stands in mobA's place, nearer than mobB.
	keeper := func(t *testing.T) *rig {
		t.Helper()
		r := newRig(t)
		delete(r.w.Objects, mobA)
		r.w.Apply(botclient.NPCInfo{ObjectID: mobA, NPCID: gravekeeper, Attackable: true, Pos: Point{X: 300}}, now)
		return r
	}
	t.Run("a plain monster farther is taken", func(t *testing.T) {
		if got := keeper(t).f.Target(now); got != mobB {
			t.Errorf("Target = %#x, want %#x", got, mobB)
		}
	})
	t.Run("not kept as the selected target", func(t *testing.T) {
		r := keeper(t)
		r.w.Target = mobA
		if got := r.f.Target(now); got != mobB {
			t.Errorf("Target = %#x, want %#x", got, mobB)
		}
	})
	t.Run("alone, none is taken", func(t *testing.T) {
		r := keeper(t)
		delete(r.w.Objects, mobB)
		if got := r.f.Target(now); got != 0 {
			t.Errorf("Target = %#x, want none", got)
		}
	})
	t.Run("answered when it attacks", func(t *testing.T) {
		r := keeper(t)
		r.w.Apply(botclient.Attack{AttackerID: mobA, Pos: Point{X: 300}, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, now)
		if got := r.f.Target(now); got != mobA {
			t.Errorf("Target = %#x, want the attacker %#x", got, mobA)
		}
	})
}
