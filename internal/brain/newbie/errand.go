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

// newbieErrand is the visit as an errand. It is a town errand since the owner's
// answer of 2026-12-24 (#1519): the visit holds a member of a player's party in
// its leader's town until it ends, a visit given up included (a given-up visit
// is no longer Active). Its rule runs below "follow" (errand.Below), so
// Party.Follow leaves the turn to it. The hold ends with the
// visit: the buff link, a give-up (shun), a leader that left (Drop by endOwnVisits,
// an open page included) and a bot that cannot be held (endOwnVisits). The present brain ends the visit
// of a member at once (botclient's party_town.go endOwnVisits).
type newbieErrand struct{ n *Newbie }

func (e newbieErrand) Name() string { return ErrandName }

func (e newbieErrand) Active() bool { return e.n.Active() }

// BelowFollow marks the errand as one whose rule runs below "follow" (errand.Below).
func (e newbieErrand) BelowFollow() bool { return true }

func (e newbieErrand) Town() bool { return e.n.Active() }

// Visits is the visit to the guide while it runs.
func (e newbieErrand) Visits() []*errand.Visit {
	if !e.n.Active() {
		return nil
	}
	return []*errand.Visit{&e.n.v}
}

// Drop ends the visit as the party's TownTick and endOwnVisits do: no guide is
// shunned and nothing is sent. The level asked at stays.
func (e newbieErrand) Drop() {
	if e.n.Active() {
		e.n.v = errand.Visit{}
	}
}
