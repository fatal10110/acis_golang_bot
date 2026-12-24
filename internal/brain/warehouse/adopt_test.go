package warehouse

import "testing"

// TestAdoptNoPrivate holds the marks the valuables' value keeps across sessions: the errand
// marks in the map it was given, and the marks it made before join it.
func TestAdoptNoPrivate(t *testing.T) {
	r := newRig(t)
	r.w.MarkNoPrivate(keeperA)
	kept := map[int32]bool{keeperB: true}
	r.w.AdoptNoPrivate(kept)
	if !r.w.NoPrivate(keeperA) || !r.w.NoPrivate(keeperB) || !kept[keeperA] {
		t.Errorf("marks %v after adopting {B} with A marked, want both in the map the Bot keeps", kept)
	}
	r.w.MarkNoPrivate(villag)
	if !kept[villag] {
		t.Error("a mark made after adopting is not in the Bot's map")
	}
	r.w.AdoptNoPrivate(nil)
	if !r.w.NoPrivate(villag) {
		t.Error("adopting nil dropped the marks")
	}
}
