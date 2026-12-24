package valuables

import (
	"testing"
	"time"
)

// TestHoldsStore: the store's opening is held while the bot's own trade request awaits its answer, or while a
// pending round holds the store for StoreHold; neither holds it otherwise, and off it holds nothing.
func TestHoldsStore(t *testing.T) {
	r := newRig(t, item(swordObj, sword))
	r.keeperAt(300)
	r.v.Sync(t0)
	if !r.v.StoreHeld(t0) {
		t.Fatal("a round pending in a town with a keeper in reach holds no store")
	}
	if !r.v.HoldsStore(t0) {
		t.Error("HoldsStore is false while a pending round holds the store")
	}
	if r.v.HoldsStore(t0.Add(r.persona.Valuables.StoreHold + time.Second)) {
		t.Error("HoldsStore is true past StoreHold with no request")
	}
	own := newRig(t)
	own.v.round.request = t0
	if own.v.StoreHeld(t0) || !own.v.HoldsStore(t0.Add(time.Second)) {
		t.Errorf("a request awaiting its answer: StoreHeld %v HoldsStore %v, want only HoldsStore", own.v.StoreHeld(t0), own.v.HoldsStore(t0.Add(time.Second)))
	}
	if own.v.HoldsStore(t0.Add(time.Hour)) {
		t.Error("a request past its timeout holds the store")
	}
	var off *Valuables
	if off.HoldsStore(t0) {
		t.Error("a nil Valuables holds the store")
	}
}
