package warehouse

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"

	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// Errand returns the warehouse errand as the one the kernel holds
// (errand.Errand, docs/new-brain/errand.md): nil for a nil Warehouse, which holds
// none. now reads the brain's clock for Drop; nil reads the zero time.
func (w *Warehouse) Errand(now func() time.Time) errand.Errand {
	if w == nil {
		return nil
	}
	return warehouseErrand{w: w, now: now}
}

// warehouseErrand is the request as an errand. It is a town errand: the present
// townErrandUp counts a request under way (errandRunning), and a member of a
// player's party in its leader's town is held for it. The kernel counts it in the
// fact without naming it in the status (errandCounted).
type warehouseErrand struct {
	w   *Warehouse
	now func() time.Time
}

func (e warehouseErrand) Name() string { return ErrandName }

func (e warehouseErrand) Active() bool { return e.w.Running() }

func (e warehouseErrand) Town() bool { return true }

// Visits is the visit to the keeper while a request runs (party_town.go: &wh.v).
func (e warehouseErrand) Visits() []*errand.Visit { return []*errand.Visit{&e.w.v} }

// Drop ends a request under way as the party's town hold does (dropTownErrands): the
// request ends as unreachable and sends nothing, and the next one waits a minute.
func (e warehouseErrand) Drop() {
	if !e.w.running {
		return
	}
	var now time.Time
	if e.now != nil {
		now = e.now()
	}
	e.w.fail(botclient.WarehouseUnreachable, 0, now)
}
