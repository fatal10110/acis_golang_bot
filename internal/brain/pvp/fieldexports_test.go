package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestArenaAtExport: the arena trip reads which arena holds a point and its edge distance, and ZoneEdge
// and ArenaEdge are the guard's own.
func TestArenaAtExport(t *testing.T) {
	z := box(-2000, 2000, -2000, 2000)
	r := newRig(t, botclient.PvPPolicy{}, zones{arenas: []datapack.Zone{z}}, Hooks{})
	if a, edge := r.p.ArenaAt(Point{X: 1900}); a != 1 || edge != 100 {
		t.Errorf("ArenaAt inside = %d %v, want arena 1 at 100", a, edge)
	}
	if a, _ := r.p.ArenaAt(Point{X: 2500}); a != 0 {
		t.Errorf("ArenaAt outside = %d, want none", a)
	}
	if got := ZoneEdge(z, Point{X: 500}); got != 1500 {
		t.Errorf("ZoneEdge = %v, want 1500", got)
	}
	if ArenaEdge != arenaEdge {
		t.Errorf("ArenaEdge = %d, want the guard's %d", ArenaEdge, arenaEdge)
	}
	var off *Pvp
	if a, edge := off.ArenaAt(Point{}); a != 0 || edge != 0 {
		t.Errorf("a nil Pvp holds the arena %d at %v", a, edge)
	}
}

// TestEscHonoured: an Esc for a cast in flight is honoured from its start until escLead before its hit,
// and once only: the guard's record of an Esc sent (by any rule) spends it.
func TestEscHonoured(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	if r.p.EscHonoured(t0) {
		t.Error("an Esc is honoured with no cast in flight")
	}
	r.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: foeID, SkillID: windStrike, Level: 1, HitTime: 2 * time.Second}, t0)
	if !r.p.EscHonoured(at(100 * time.Millisecond)) {
		t.Error("an Esc is not honoured at the start of a cast")
	}
	if r.p.EscHonoured(at(2*time.Second - escLead)) {
		t.Error("an Esc is honoured at escLead before the hit")
	}
	r.p.GuardSent(send(botclient.ActTargetCancel, 0, 0), at(200*time.Millisecond))
	if r.p.EscHonoured(at(300 * time.Millisecond)) {
		t.Error("an Esc is honoured again after one went out for the cast")
	}
}
