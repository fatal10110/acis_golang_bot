package spots

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestClaimAndItsWalkSearchOnce holds that the walk of a claim kept takes the route the
// claim asked for: one search for both, in the decision that claims.
func TestClaimAndItsWalkSearchOnce(t *testing.T) {
	rig := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 3800, 10, 40, z) })
	s := rig.s
	a, ok := s.Rule(t0)
	if !ok || !s.visit.farming() || rig.count("answer=kept") != 1 {
		t.Fatalf("rule %v, farming %v, lines:\n%s", ok, s.visit.farming(), rig.buf)
	}
	if st := s.walker.Status(); st != walk.Walking {
		t.Fatalf("walk %v, want one on its way (%v)", st, a.Kind())
	}
	if got := s.walker.Searches(); got != 1 {
		t.Errorf("searches %d, want 1", got)
	}
}

// TestRouteQuestionAsksTheWalker holds that the route question searches through the walker
// (walk.Walker.HierRoute), which keeps the answer for the walk.
func TestRouteQuestionAsksTheWalker(t *testing.T) {
	s := newRouteRig(t, func(z int32) datapack.Spot { return packSpot("pack", 2750, 3800, 10, 40, z) }).s
	here, ok := s.walker.Locate(Point{X: 1000, Y: 2000})
	if !ok {
		t.Fatal("off the navigation")
	}
	if c := s.farSafe(0, here, 20); !c.routed || s.walker.Searches() != 1 {
		t.Errorf("routed %v, searches %d, want true and 1", c.routed, s.walker.Searches())
	}
}
