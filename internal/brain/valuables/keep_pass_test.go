package valuables

import "testing"

// TestNoKeepPass: a bot with no keep question keeps nothing for its own use.
func TestNoKeepPass(t *testing.T) {
	r := newRig(t, item(swordObj, sword))
	r.keeps[sword] = true
	r.v.d.KeepPass = nil
	if !r.v.Valuable(item(swordObj, sword)) {
		t.Error("with no keep question the sword is not valuable")
	}
	r.v.Sync(t0)
	if got := r.book.HeldUnits(); got != 1 {
		t.Errorf("%d units held, want 1", got)
	}
}
