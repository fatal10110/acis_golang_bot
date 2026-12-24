package sevensigns

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestErrand holds the visit as an errand (#1519): named signs, a town errand that
// runs below follow while it is under way, its visit, and Drop, which ends it and
// the priest stop with no shun and no rest.
func TestErrand(t *testing.T) {
	r := newRig(t)
	e := r.s.Errand()
	if e.Name() != ErrandName || e.Active() || e.Town() || len(e.Visits()) != 0 || !errand.RunsBelow(e) {
		t.Fatalf("no visit: %q active %v town %v visits %d below %v", e.Name(), e.Active(), e.Town(), len(e.Visits()), errand.RunsBelow(e))
	}
	e.Drop()
	r.open()
	if !e.Active() || !e.Town() || len(e.Visits()) != 1 || e.Visits()[0].NPCID() != priestNPC {
		t.Fatalf("a visit: active %v town %v visits %d", e.Active(), e.Town(), len(e.Visits()))
	}
	if f := errand.Fact([]errand.Errand{e}); !f.Active || f.Name != ErrandName || !f.Town || len(f.Visits) != 1 {
		t.Errorf("fact %+v, want the visit counted as a town errand", f)
	}
	r.s.step, r.s.bypasses = priestTrip, 3
	e.Drop()
	if e.Active() || e.Town() || r.s.step != priestNone || r.s.bypasses != 0 {
		t.Errorf("after Drop: active %v, town %v, step %v, links %d, want the visit and the stop over", e.Active(), e.Town(), r.s.step, r.s.bypasses)
	}
	if r.s.shunned.Held(priestNPC, t0) || !r.s.restUntil.IsZero() {
		t.Errorf("Drop shunned the priestess (%v) or set a rest (%v)", r.s.shunned, r.s.restUntil)
	}
	if !r.s.start(t0) {
		t.Error("the next visit is not due at once after a Drop")
	}
}

// TestHoldEndsWithTheVisit: the visit holds a party member in town exactly while it
// is Active, and every end of the visit ends the hold: the links done, a link never
// answered (the visit's own limit, ReplyWait), a priestess that is not at her spawn,
// and Drop.
func TestHoldEndsWithTheVisit(t *testing.T) {
	holds := func(t *testing.T, e errand.Errand, want bool, when string) {
		t.Helper()
		if e.Town() != want || e.Active() != want {
			t.Fatalf("%s: town %v, active %v, want both %v", when, e.Town(), e.Active(), want)
		}
	}
	t.Run("a link never answered", func(t *testing.T) {
		r := newRig(t)
		e := r.s.Errand()
		r.open()
		r.page(greeting, t0)
		if a, ok := r.rule(t0); !ok || a.Kind() != botclient.ActBypass {
			t.Fatalf("rule = %v %v, want the link", a.Kind(), ok)
		}
		holds(t, e, true, "link sent, answer awaited")
		r.rule(t0.Add(errand.ReplyWait))
		holds(t, e, false, "after the give-up")
		if got := r.giveUps(t0.Add(errand.ReplyWait))["signs/link/unanswered"]; got != 1 {
			t.Errorf("unanswered give-ups = %d, want 1", got)
		}
	})
	t.Run("a refusal", func(t *testing.T) {
		r := newRig(t)
		e := r.s.Errand()
		r.open()
		r.page(deniedPg, t0)
		holds(t, e, true, "page read")
		r.rule(t0)
		holds(t, e, false, "after the refusal ended the visit")
	})
	t.Run("a priestess that is not there", func(t *testing.T) {
		r := newRig(t)
		e := r.s.Errand()
		r.open()
		r.world.Apply(botclient.DeleteObject{ObjectID: priestObj}, t0)
		now := t0
		for i := 0; e.Active(); i++ {
			if i > 20 {
				t.Fatalf("still holding after %d decisions: the visit's own limits did not end it", i)
			}
			now = now.Add(errand.TalkWait)
			r.rule(now)
		}
		holds(t, e, false, "after the visit gave up")
	})
	t.Run("Drop", func(t *testing.T) {
		r := newRig(t)
		e := r.s.Errand()
		r.open()
		holds(t, e, true, "visit started")
		e.Drop()
		holds(t, e, false, "after Drop")
	})
}
