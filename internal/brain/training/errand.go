package training

import "github.com/fatal10110/acis_golang_bot/internal/brain/errand"

// ErrandName is the errand's name, which the kernel's list takes (errandOrder)
// and the status shows.
const ErrandName = "train"

// Errand returns the trainer visit as the errand the kernel holds
// (errand.Errand, docs/new-brain/errand.md): nil for a nil Training, which holds
// none.
func (t *Training) Errand() errand.Errand {
	if t == nil {
		return nil
	}
	return trainErrand{t: t}
}

// trainErrand is the visit as an errand. It is a town errand: its rule runs
// above "follow" and holds a member of a player's party in its leader's town
// (party_town.go townErrandUp).
type trainErrand struct{ t *Training }

func (e trainErrand) Name() string { return ErrandName }

// Active reports whether a visit runs: the walk to a spawn is no visit (the
// present brain's statusErrand and onErrand read npc != 0).
func (e trainErrand) Active() bool { return e.t.Active() }

func (e trainErrand) Town() bool { return true }

// Visits are the visit to the trainer and the walk to a spawn, while either
// runs (party_town.go: &t.v, &t.walk); the fact keeps the active ones.
func (e trainErrand) Visits() []*errand.Visit {
	return []*errand.Visit{&e.t.v, &e.t.walk}
}

// Drop ends what runs as the party's town hold does (dropTownErrands): the visit
// and the walk, nothing sent, no trainer shunned. The errand's start (since)
// stays, as in the present brain.
func (e trainErrand) Drop() {
	if e.t.npc != 0 || e.t.v.Active() || e.t.walk.Active() {
		e.t.reset()
	}
}
