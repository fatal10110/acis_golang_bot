package trip

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// ErrandName is the trip's name as an errand, and as the status shows it.
const ErrandName = "travel"

// Errand returns the trip as the errand the kernel holds (errand.Errand,
// docs/new-brain/errand.md): nil for a nil Trip, which holds none. now reads
// the brain's clock for Drop, which takes no time of its own; nil reads the
// zero time.
func (t *Trip) Errand(now func() time.Time) errand.Errand {
	if t == nil {
		return nil
	}
	return tripErrand{t: t, now: now}
}

// tripErrand is the trip as an errand. A gatekeeper trip is no town errand:
// the party's town hold leaves it out (party_town.go townErrandUp).
type tripErrand struct {
	t   *Trip
	now func() time.Time
}

func (e tripErrand) Name() string { return ErrandName }

func (e tripErrand) Active() bool { return e.t.Active() }

func (e tripErrand) Town() bool { return false }

// Visits is the trip's one visit, the gatekeeper's, while it is under way.
func (e tripErrand) Visits() []*errand.Visit {
	if !e.t.Active() {
		return nil
	}
	return []*errand.Visit{&e.t.v}
}

// Drop ends a trip under way as a teleport that cut it short would: no
// gatekeeper is shunned for it, and the next trip waits the gap from now.
func (e tripErrand) Drop() {
	if !e.t.Active() {
		return
	}
	var now time.Time
	if e.now != nil {
		now = e.now()
	}
	e.t.End(now, 0)
}
