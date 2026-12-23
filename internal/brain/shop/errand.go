package shop

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// ErrandName is the shop's name as an errand, and as the status shows it.
const ErrandName = "shop"

// Errand returns the shop as the errand the kernel holds (errand.Errand,
// docs/new-brain/errand.md): nil for a nil Shop, which holds none. now reads the
// brain's clock for Drop, which takes no time of its own; nil reads the zero time.
func (s *Shop) Errand(now func() time.Time) errand.Errand {
	if s == nil {
		return nil
	}
	return shopErrand{s: s, now: now}
}

// shopErrand is the shop as an errand. A visit to a merchant is a town errand:
// the party's town hold counts it (party_town.go townErrandUp).
type shopErrand struct {
	s   *Shop
	now func() time.Time
}

func (e shopErrand) Name() string { return ErrandName }

func (e shopErrand) Active() bool { return e.s.Active() }

func (e shopErrand) Town() bool { return true }

// Visits is the shop's one visit, the merchant's, while it is under way.
func (e shopErrand) Visits() []*errand.Visit {
	if !e.s.Active() {
		return nil
	}
	return []*errand.Visit{&e.s.vis.v}
}

// Drop ends a visit under way as a teleport that cut it short would: no merchant
// is shunned for it, the next visit is due now and the rounds are kept
// (Teleported).
func (e shopErrand) Drop() {
	var now time.Time
	if e.now != nil {
		now = e.now()
	}
	e.s.Teleported(now)
}
