package market

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// ErrandName is the market's name as an errand, and as the status shows it.
const ErrandName = "market"

// Errand returns the market as the errand the kernel holds (errand.Errand,
// docs/new-brain/errand.md): nil for a nil Market, which holds none. now reads the brain's
// clock for Drop, which takes no time of its own; nil reads the zero time.
func (m *Market) Errand(now func() time.Time) errand.Errand {
	if m == nil {
		return nil
	}
	return marketErrand{m: m, now: now}
}

// marketErrand is the market as an errand. It is a town errand, as the present brain
// counts it since #1491 (townErrandUp through errandRunning, townStep, dropTownErrands):
// a member of a player's party drops a visit when its leader leaves town and holds while
// one of its steps is in flight. The visit's wait is the market's own (visit.await), so a
// list, a deal or an order awaited is in flight (Visit.InFlight).
type marketErrand struct {
	m   *Market
	now func() time.Time
}

func (e marketErrand) Name() string { return ErrandName }

func (e marketErrand) Active() bool { return e.m.Active() }

func (e marketErrand) Town() bool { return true }

// Visits is the one visit under way, its wait in step with the market's: none while idle.
func (e marketErrand) Visits() []*errand.Visit {
	if !e.m.Active() {
		return nil
	}
	return []*errand.Visit{&e.m.v.v}
}

// Drop ends a visit under way, its owner not shunned (a cooldown of 0).
func (e marketErrand) Drop() {
	var now time.Time
	if e.now != nil {
		now = e.now()
	}
	if e.m.Active() {
		e.m.End(now, 0)
	}
}
