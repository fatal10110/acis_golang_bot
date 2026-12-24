package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// TestErrandVisitsBelowFollow holds the two visits whose rule runs below "follow"
// (the owner's answers of 2026-12-24, #1519): the Newbie Guide's and the Seven
// Signs' are counted errands before the trip, count in the fact as town errands (a
// town errand under way holds the bot, the invitations and trades are declined)
// and the status does not name them.
func TestErrandVisitsBelowFollow(t *testing.T) {
	for _, name := range []string{"newbie", "signs"} {
		t.Run(name, func(t *testing.T) {
			r := errandRig(t)
			e := &fakeErrand{name: name, town: true, npc: 11}
			r.b.addErrand(e)
			if rank := errandRank(name); rank < 0 || rank > errandRank(trip.ErrandName) {
				t.Fatalf("%s has rank %d, want a place before the trip", name, rank)
			}
			if kind := errandOrder[errandRank(name)].kind; kind != errandCounted {
				t.Errorf("%s is kind %d, want counted", name, kind)
			}
			e.active = true
			if f := r.b.errandFact(); !f.Active || f.Name != name || !f.Town || !slices.Contains(f.Visits, e.npc) {
				t.Errorf("fact %+v, want active, %s, a town errand, its visit", f, name)
			}
			if got := r.b.statusErrandName(); got != "" {
				t.Errorf("status errand %q, want none (counted, not named)", got)
			}
		})
	}
}
