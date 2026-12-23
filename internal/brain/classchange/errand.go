package classchange

import "github.com/fatal10110/acis_golang_bot/internal/brain/errand"

// Errand returns the class master visit as the errand the kernel holds
// (errand.Errand, docs/new-brain/errand.md): nil for a nil ClassChange, which
// holds none.
func (c *ClassChange) Errand() errand.Errand {
	if c == nil {
		return nil
	}
	return classErrand{c: c}
}

// classErrand is the visit as an errand. It is a town errand: its rule runs
// above "follow" and holds a member of a player's party in its leader's town
// (party_town.go townErrandUp).
type classErrand struct{ c *ClassChange }

func (e classErrand) Name() string { return ErrandName }

func (e classErrand) Active() bool { return e.c.Active() }

func (e classErrand) Town() bool { return true }

// Visits is the visit to the master while it runs.
func (e classErrand) Visits() []*errand.Visit {
	if !e.c.Active() {
		return nil
	}
	return []*errand.Visit{&e.c.v}
}

// Drop ends the visit as the party's town hold does (party_town.go): the visit,
// the menu and the answer awaited, nothing sent. The wait after a visit that
// changed nothing, and the noblesse asked, stay.
func (e classErrand) Drop() {
	if e.c.Active() {
		e.c.v, e.c.menu, e.c.asked = errand.Visit{}, false, false
	}
}
