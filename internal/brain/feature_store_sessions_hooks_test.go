package brain

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/store"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/workshop"
)

// sameMethod fails the test unless the func value got is the very method want names: the code
// pointers of two method values of one method are equal, whatever the receiver, and a wrapper
// closure or another method has another. It holds a hook a package's own state cannot be driven
// through from the kernel (the valuables' trade request, the workshop's refused scroll) to the
// method it must be.
func sameMethod(t *testing.T, name string, got, want any) {
	t.Helper()
	g, w := reflect.ValueOf(got), reflect.ValueOf(want)
	if g.Kind() != reflect.Func || g.IsNil() || g.Pointer() != w.Pointer() {
		t.Errorf("%s is not the method it must be", name)
	}
}

// TestStoreSessionsHooksAreTheOwners (review of #1530): the hooks the sessions wire between the
// packages answer from the package that owns the fact, not from a stand-in. The facts the kernel
// cannot drive are held to be that package's method; the others are driven through the hook.
func TestStoreSessionsHooksAreTheOwners(t *testing.T) {
	r := sessionsRig(t, sessionsFeatures()...)
	s := peek[*store.Store](r.b, "store")
	v, w := peek[*valuables.Valuables](r.b, "valuables"), peek[*workshop.Workshop](r.b, "workshop")
	h, vh := s.Hooks(), v.Hooks()

	// Held is both of the valuables' holds: the own trade request and a pending round.
	sameMethod(t, "Hooks.Held", h.Held, v.HoldsStore)
	reads := storeSessionReads(r.b)
	sameMethod(t, "SessionReads.OwnTradeRequest", reads.OwnTradeRequest, v.OwnTradeRequest)
	sameMethod(t, "SessionReads.ScrollRefused", reads.ScrollRefused, w.ScrollRefused)
	sameMethod(t, "SessionReads.TownDeadline", reads.TownDeadline, w.TownDeadline)

	// The valuables' StoreActive follows the store from the first frame of an opening, not only
	// once it lists: Active, not Counting.
	if vh.StoreActive() {
		t.Fatal("an idle store is active for the valuables")
	}
	peek[*workshop.Workshop](r.b, "workshop").Hooks().Pick(workshop.Buy, t0)
	s.Sent(storeAction(botclient.ActStoreManage), t0)
	if s.Counting() || !vh.StoreActive() {
		t.Errorf("an opening store: counting %v, active for the valuables %v, want not counting and active", s.Counting(), vh.StoreActive())
	}

	// The store's Deadline is cut to the end of the workshop's town spell.
	if !w.Rotate(t0) {
		t.Fatal("the workshop did not start a town spell")
	}
	far := t0.Add(1000 * time.Hour)
	if got := h.Deadline(far); !got.Before(far) || !got.After(t0) || !got.Equal(w.TownDeadline(far)) {
		t.Errorf("Deadline(%v) = %v, want the end of the town spell %v", far, got, w.TownDeadline(far))
	}
	if d := t0.Add(time.Second); !h.Deadline(d).Equal(d) {
		t.Errorf("a deadline before the spell's end moved to %v", h.Deadline(d))
	}
}
