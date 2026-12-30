package brain

import "testing"

// TestSpecSpotsTellTheWalkerTheWay: rule "spot"'s feature tells the walker
// which ground has a way out (#1684); without it the walker leaves by no
// water and refuses no route.
func TestSpecSpotsTellTheWalkerTheWay(t *testing.T) {
	on := placesRig(t, everyPlace(), namesAll(t)...)
	if h := on.b.walkHooks(); h.WayFrom == nil || h.GateFrom == nil {
		t.Errorf("way from %v, gate from %v: want both told", h.WayFrom != nil, h.GateFrom != nil)
	}
}
