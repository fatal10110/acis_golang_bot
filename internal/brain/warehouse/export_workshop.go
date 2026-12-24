package warehouse

import "time"

// Shunned reports whether keeper template npc is shunned at now: it was not at its spawn, and the
// errand leaves it alone for errand.ShunFor. The workshop's keeper check reads it, as the errand's
// own pick does. Off: false.
func (w *Warehouse) Shunned(npc int32, now time.Time) bool {
	return w != nil && w.shunned.Held(npc, now)
}
