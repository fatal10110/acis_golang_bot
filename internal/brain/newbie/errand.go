package newbie

import "github.com/fatal10110/acis_golang_bot/internal/brain/errand"

// Errand returns the Newbie Guide visit as the errand the kernel holds
// (errand.Errand, docs/new-brain/errand.md): nil for a nil Newbie, which holds
// none.
func (n *Newbie) Errand() errand.Errand {
	if n == nil {
		return nil
	}
	return newbieErrand{n: n}
}

// newbieErrand is the visit as an errand. It is no town errand: its rule runs
// below "follow", and the party ends a visit it finds under way when a bot
// becomes a member of a player's party (party_town.go endOwnVisits).
type newbieErrand struct{ n *Newbie }

func (e newbieErrand) Name() string { return ErrandName }

func (e newbieErrand) Active() bool { return e.n.Active() }

func (e newbieErrand) Town() bool { return false }

// Visits is the visit to the guide while it runs.
func (e newbieErrand) Visits() []*errand.Visit {
	if !e.n.Active() {
		return nil
	}
	return []*errand.Visit{&e.n.v}
}

// Drop ends the visit as the party's endOwnVisits does: no guide is shunned and
// nothing is sent. The level asked at stays.
func (e newbieErrand) Drop() {
	if e.n.Active() {
		e.n.v = errand.Visit{}
	}
}
