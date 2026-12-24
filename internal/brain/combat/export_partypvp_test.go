package combat

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestSideCastOn: the creature the party PvP picked is selected first, then the cast goes
// once it is the target, and nothing is due on any other creature or twice.
func TestSideCastOn(t *testing.T) {
	r := fought(t, Hooks{}, windStrike)
	other := mobID + 1
	r.mob(other, Point{X: 150})
	now := at(0)
	a, ok := r.c.SideCastOn(other, windStrike, now)
	if !ok || a.Kind() != botclient.ActSelect || a.Object() != other {
		t.Fatalf("SideCastOn = %v on %d ok %v, want a select of %d", a.Kind(), a.Object(), ok, other)
	}
	if _, ok := r.c.SideCasting(mobID, now); ok {
		t.Error("the side cast is due on the bot's own target")
	}
	r.w.Target = other
	a, ok = r.c.SideCastOn(other, windStrike, now)
	if !ok || a.Kind() != botclient.ActCast || a.Skill() != windStrike || a.Object() != other {
		t.Fatalf("SideCastOn on the target = %v skill %d on %d ok %v, want the cast", a.Kind(), a.Skill(), a.Object(), ok)
	}
	if _, ok := r.c.SideCasting(other, now); ok {
		t.Error("the side cast is due twice")
	}
	var off *Combat
	if a, ok := off.SideCastOn(other, windStrike, now); ok || a.Kind() != botclient.ActHold {
		t.Error("a nil Combat side casts")
	}
}
