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

// marketErrand is the market as an errand. The present brain's town errands do not count
// the market's visit: its party read (townErrandUp, townVisits) tests an NPC visit whose
// template id a store visit never sets, and its dropTownErrands branch is dead code
// (#1465). So Town is false and Visits none, and Drop, which the party calls for a town
// errand only, is the branch once the owner decides the market is one (docs/new-brain/market.md).
type marketErrand struct {
	m   *Market
	now func() time.Time
}

func (e marketErrand) Name() string { return ErrandName }

func (e marketErrand) Active() bool { return e.m.Active() }

func (e marketErrand) Town() bool { return false }

// Visits are none: a visit to a player's store is no NPC visit.
func (e marketErrand) Visits() []*errand.Visit { return nil }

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
