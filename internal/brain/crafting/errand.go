package crafting

import (
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// ErrandName is the crafter's cycle as the kernel's list of errands names it.
const ErrandName = "craft"

// Errand returns the crafter's cycle as the errand the kernel holds (errand.Errand,
// docs/new-brain/errand.md): nil for a nil Crafting, which holds none. The present errandRunning
// counts a cycle in any phase but idle, and townErrandUp counts errandRunning, so it is a town
// errand; the kernel counts it in the fact without naming it in the status (errandCounted).
func (c *Crafting) Errand() errand.Errand {
	if c == nil {
		return nil
	}
	return craftErrand{c}
}

type craftErrand struct{ c *Crafting }

func (e craftErrand) Name() string { return ErrandName }

func (e craftErrand) Active() bool { return e.c.Busy() }

func (e craftErrand) Town() bool { return true }

// Visits are none: the cycle's warehouse requests are the warehouse errand's visits.
func (e craftErrand) Visits() []*errand.Visit { return nil }

// Drop does nothing: the party's town hold drops no cycle (dropTownErrands), whose
// request, if one runs, is the warehouse errand's to drop.
func (e craftErrand) Drop() {}
