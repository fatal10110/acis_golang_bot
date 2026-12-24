package clan

import (
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// ErrandName is the member's visit as the kernel's list of errands names it.
const ErrandName = "member"

// Errand returns the member's warehouse visit, from the request handed to the errand until rule
// "member" settles it, as the errand the kernel holds (errand.Errand, docs/new-brain/errand.md):
// nil for a nil Clan, which holds none. The present errandRunning counts it (member.asked), so it
// is a town errand the kernel counts in the fact without naming it in the status
// (errandCounted).
func (c *Clan) Errand() errand.Errand {
	if c == nil {
		return nil
	}
	return visitErrand{c}
}

type visitErrand struct{ c *Clan }

func (e visitErrand) Name() string { return ErrandName }

func (e visitErrand) Active() bool { return e.c.st.asked }

func (e visitErrand) Town() bool { return true }

// Visits are none: the visit's request is the warehouse errand's.
func (e visitErrand) Visits() []*errand.Visit { return nil }

// Drop does nothing: the party's town hold drops no member visit (dropTownErrands); the request
// under way is the warehouse errand's to drop, which settles the visit.
func (e visitErrand) Drop() {}
