package valuables

import "github.com/fatal10110/acis_golang_bot/internal/brain/errand"

// Errand returns the valuables round as the errand the kernel holds (errand.Errand,
// docs/new-brain/errand.md): nil for a nil Valuables, which holds none. It is under way while this
// session's part of the round runs its keeper visits, walks back or closing (the present
// onErrand's round.phase != roundIdle): not while the round only advertises at its anchor, nor
// during the look, whose request is the warehouse errand's. It is a town errand
// (townErrandUp counts it) the kernel counts in the fact without naming it in the status
// (errandCounted).
func (v *Valuables) Errand() errand.Errand {
	if v == nil {
		return nil
	}
	return roundErrand{v}
}

type roundErrand struct{ v *Valuables }

func (e roundErrand) Name() string { return ErrandName }

func (e roundErrand) Active() bool { return e.v.round.phase != roundIdle }

func (e roundErrand) Town() bool { return true }

// Visits are none: the round's keeper visits are the warehouse errand's.
func (e roundErrand) Visits() []*errand.Visit { return nil }

// Drop does nothing: the party's town hold drops no round (dropTownErrands); the request under way
// is the warehouse errand's to drop.
func (e roundErrand) Drop() {}
