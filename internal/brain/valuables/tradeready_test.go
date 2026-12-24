package valuables

import (
	"testing"
	"time"
)

// TestTradeReadyHook: with the store's TradeReady set (D71 row 32) the package answers it, whatever
// its own checks say, and tells it the time asked; unset, it answers its own.
func TestTradeReadyHook(t *testing.T) {
	r := newRig(t)
	if !r.v.TradeReady(t0) {
		t.Fatal("a still bot in a store town is not ready by the package's own checks")
	}
	var got time.Time
	answer := false
	r.v.Hooks().TradeReady = func(now time.Time) bool { got = now; return answer }
	if r.v.TradeReady(at(time.Second)) || !got.Equal(at(time.Second)) {
		t.Errorf("the hook said not ready at %v: TradeReady answered otherwise", got)
	}
	answer = true
	r.world.Self.InCombat = true
	if !r.v.TradeReady(t0) {
		t.Error("the hook said ready and the package's own check of combat overrode it")
	}
	r.v.Hooks().TradeReady = nil
	if r.v.TradeReady(t0) {
		t.Error("with no hook a bot in combat is ready")
	}
}
