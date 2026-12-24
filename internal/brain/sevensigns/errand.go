package sevensigns

import "github.com/fatal10110/acis_golang_bot/internal/brain/errand"

// ErrandName is the errand's name, which the kernel's list takes
// (errandOrder).
const ErrandName = "signs"

// Errand returns the Seven Signs visit as the errand the kernel holds
// (errand.Errand, docs/new-brain/errand.md): nil for a nil SevenSigns, which holds
// none.
func (s *SevenSigns) Errand() errand.Errand {
	if s == nil {
		return nil
	}
	return signsErrand{s: s}
}

// signsErrand is the visit as an errand, a town errand like the Newbie Guide's
// (the owner's answer of 2026-12-24, #1519): the visit, the priest stop included,
// declines invitations and trades (the kernel's fact), and holds a member of a
// player's party in its leader's town until it ends. Its rule runs below
// "follow" (errand.Below), so Party.Follow leaves the turn to it. The hold ends with the visit: its links done, a give-up (shun), a rest,
// a leader that left (Drop by TownTick) or a bot that cannot be held (endOwnVisits).
// The present brain counts the visit in no errand list.
type signsErrand struct{ s *SevenSigns }

func (e signsErrand) Name() string { return ErrandName }

func (e signsErrand) Active() bool { return e.s.Active() }

// BelowFollow marks the errand as one whose rule runs below "follow" (errand.Below).
func (e signsErrand) BelowFollow() bool { return true }

func (e signsErrand) Town() bool { return e.s.Active() }

// Visits is the visit to the priestess while it runs.
func (e signsErrand) Visits() []*errand.Visit {
	if !e.s.Active() {
		return nil
	}
	return []*errand.Visit{&e.s.v}
}

// Drop ends the visit, the priest stop included, as end does but with no rest and
// no priestess shunned: the next visit is due when the member stands in its
// leader's town again. Nothing is sent. What the priests told stays.
func (e signsErrand) Drop() {
	if !e.s.Active() {
		return
	}
	e.s.clear()
}
