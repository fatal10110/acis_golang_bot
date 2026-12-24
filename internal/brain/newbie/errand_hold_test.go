package newbie

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestHoldEndsWithTheVisit: the visit holds a member of a player's party in town
// (Town) exactly while it is Active, and every end of the visit ends the hold: the
// buff link, a page with no buff link, a guide that never answers (the visit's own
// limits, TalkWait and the clicks) and Drop.
func TestHoldEndsWithTheVisit(t *testing.T) {
	holds := func(t *testing.T, r *rig, e errand.Errand, want bool, when string) {
		t.Helper()
		if e.Town() != want || e.Active() != want {
			t.Fatalf("%s: town %v, active %v, want both %v", when, e.Town(), e.Active(), want)
		}
	}
	started := func(t *testing.T) (*rig, errand.Errand) {
		r := newRig(t, 8, nil)
		e := r.n.Errand()
		r.guideAt(objA, guideA, 100)
		r.rule(t0)
		holds(t, r, e, true, "visit started")
		return r, e
	}
	t.Run("the buff link", func(t *testing.T) {
		r, e := started(t)
		r.world.Apply(botclient.MyTargetSelected{ObjectID: objA}, t0)
		r.rule(t0)
		r.world.Apply(page(objA, true), t0)
		r.n.Page(page(objA, true), t0)
		holds(t, r, e, true, "page opened, link not sent")
		if a, ok := r.rule(t0.Add(2 * time.Second)); !ok || a.Kind() != botclient.ActBypass {
			t.Fatalf("no buff link: %v %v", a.Kind(), ok)
		}
		holds(t, r, e, false, "after the buff link")
	})
	t.Run("a page with no buff link", func(t *testing.T) {
		r, e := started(t)
		r.world.Apply(botclient.MyTargetSelected{ObjectID: objA}, t0)
		r.rule(t0)
		r.world.Apply(page(objA, false), t0)
		r.n.Page(page(objA, false), t0)
		holds(t, r, e, true, "page read, link not decided")
		r.rule(t0.Add(2 * time.Second))
		holds(t, r, e, false, "after the give-up")
	})
	t.Run("a guide that never answers", func(t *testing.T) {
		r, e := started(t)
		now := t0
		for i := 0; e.Active(); i++ {
			if i > 20 {
				t.Fatalf("still holding after %d silent clicks: the visit's own limits did not end it", i)
			}
			if a, ok := r.rule(now); ok {
				r.n.Sent(a, now)
			}
			now = now.Add(errand.TalkWait + time.Second)
		}
		holds(t, r, e, false, "after the visit gave up")
		if !r.n.shunned.Held(guideA, now) {
			t.Error("the guide that never answered is not shunned")
		}
	})
	t.Run("Drop", func(t *testing.T) {
		_, e := started(t)
		e.Drop()
		holds(t, nil, e, false, "after Drop")
	})
}
