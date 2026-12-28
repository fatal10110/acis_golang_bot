package botclient

import (
	"slices"
	"time"
)

// forgetHold is a workshop's hold on the deletion of a recipe of its book, taken or renewed at at.
type forgetHold struct {
	recipe int32
	at     time.Time
}

// HoldForget picks the recipe workshop owner may delete from its book and holds it: of deletable,
// the one the most other workshops' roster books hold (the lowest id of several), when at least
// keepers of them do, a workshop that holds the deletion of the same recipe not counted. knowers is
// that count; recipe 0: none may go. The choice and the hold are one step under the registry's lock,
// so no two workshops delete a recipe on the same count. An owner whose hold is on one of deletable
// that may still go gets it again: a request with no answer is sent again for the same recipe. A
// hold ends with ReleaseForget, once the owner's roster entry lacks the recipe, or after HeldTTL.
func (r *StoreRegistry) HoldForget(owner int32, deletable []int32, keepers int, now time.Time) (recipe int32, knowers int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for o, h := range r.forgets {
		e, listed := r.board.roster[o]
		if now.Sub(h.at) >= HeldTTL || listed && !slices.Contains(e.book, h.recipe) {
			delete(r.forgets, o)
		}
	}
	count := func(id int32) int {
		n := 0
		for o, e := range r.board.roster {
			if h, held := r.forgets[o]; o != owner && !(held && h.recipe == id) && slices.Contains(e.book, id) {
				n++
			}
		}
		return n
	}
	if h, ok := r.forgets[owner]; ok && slices.Contains(deletable, h.recipe) {
		if n := count(h.recipe); n >= keepers {
			r.forgets[owner] = forgetHold{recipe: h.recipe, at: now}
			return h.recipe, n
		}
	}
	for _, id := range slices.Sorted(slices.Values(deletable)) {
		if n := count(id); n >= keepers && n > knowers {
			recipe, knowers = id, n
		}
	}
	if recipe == 0 {
		delete(r.forgets, owner)
		return 0, 0
	}
	if r.forgets == nil {
		r.forgets = make(map[int32]forgetHold)
	}
	r.forgets[owner] = forgetHold{recipe: recipe, at: now}
	return recipe, knowers
}

// ReleaseForget ends owner's hold on a deletion that did not happen.
func (r *StoreRegistry) ReleaseForget(owner int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.forgets, owner)
}
