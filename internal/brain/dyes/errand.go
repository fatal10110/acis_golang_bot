package dyes

import "github.com/fatal10110/acis_golang_bot/internal/brain/errand"

// Errand returns the visit to the Symbol Maker as the errand the kernel holds
// (errand.Errand, docs/new-brain/errand.md): nil for a nil Dyes, which holds none.
func (d *Dyes) Errand() errand.Errand {
	if d == nil {
		return nil
	}
	return dyesErrand{d: d}
}

// dyesErrand is the visit as an errand. It is a named town errand: the status shows it
// and the party holds a member of a player's party in its leader's town for it
// (party_town.go townErrandUp).
type dyesErrand struct{ d *Dyes }

func (e dyesErrand) Name() string { return ErrandName }

func (e dyesErrand) Active() bool { return e.d.Active() }

func (e dyesErrand) Town() bool { return true }

// Visits is the visit to the maker while it runs.
func (e dyesErrand) Visits() []*errand.Visit {
	if !e.d.Active() {
		return nil
	}
	return []*errand.Visit{&e.d.v}
}

// Drop ends the visit as the present dropTownErrands does (dyes.end): nothing is sent, no
// maker is shunned and the next visit is not held back (retryAt stays).
func (e dyesErrand) Drop() {
	if e.d.Active() {
		e.d.end()
	}
}
