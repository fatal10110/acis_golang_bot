package trip

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestErrandIsTheTrip holds the trip as an errand: named as the status names
// it, no town errand, its gatekeeper's visit while under way, and nothing when
// none is.
func TestErrandIsTheTrip(t *testing.T) {
	var _ errand.Errand = tripErrand{}
	tr := newRig(t, 0).take()
	e := tr.Errand(nil)
	if e.Name() != "travel" || e.Town() || e.Active() || len(e.Visits()) != 0 {
		t.Fatalf("no trip: %q town %v active %v visits %d", e.Name(), e.Town(), e.Active(), len(e.Visits()))
	}
	tr.Begin(0, Destination{})
	if !e.Active() || len(e.Visits()) != 1 || !e.Visits()[0].Active() {
		t.Errorf("a trip begun: active %v, visits %d", e.Active(), len(e.Visits()))
	}
	if f := errand.Fact([]errand.Errand{e}); !f.Active || f.Name != "travel" || f.Town || len(f.Visits) != 1 {
		t.Errorf("fact %+v, want the trip's", f)
	}
}

// TestErrandDropEndsAtTheClock holds Drop: it ends the trip and records the end
// at the clock the kernel passed (the next plan waits the gap from it), shuns no
// gatekeeper, and a trip not under way is left alone.
func TestErrandDropEndsAtTheClock(t *testing.T) {
	tr := newRig(t, 0).take()
	at := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	e := tr.Errand(func() time.Time { return at })
	e.Drop()
	if !tr.endedAt.IsZero() {
		t.Errorf("Drop with no trip recorded an end at %v", tr.endedAt)
	}
	tr.Begin(0, Destination{})
	e.Drop()
	if e.Active() || tr.Active() || !tr.endedAt.Equal(at) {
		t.Errorf("after Drop: active %v, ended at %v, want ended at %v", tr.Active(), tr.endedAt, at)
	}
	if tr.Shunned(0, at) {
		t.Error("Drop shunned the gatekeeper")
	}
}

// TestErrandOfNilTrip holds a nil Trip, which holds no errand.
func TestErrandOfNilTrip(t *testing.T) {
	var tr *Trip
	if e := tr.Errand(nil); e != nil {
		t.Errorf("a nil Trip holds the errand %v", e)
	}
	var e tripErrand
	if e.Active() || len(e.Visits()) != 0 || e.Town() {
		t.Error("an errand of no trip is under way")
	}
	e.Drop()
}
