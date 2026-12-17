package walk

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// TestWalkPlanOutcome checks the outcome each plan records: ok with a
// route, else the walk's unreachable reason, and isolated for an /unstuck
// ask that ends no walk (#497).
func TestWalkPlanOutcome(t *testing.T) {
	tests := []struct {
		ok     bool
		status Status
		reason string
		want   botmetrics.PlanOutcome
	}{
		{ok: true, status: Walking, want: botmetrics.PlanOK},
		{status: Walking, want: botmetrics.PlanIsolated},
		{status: Unreachable, reason: reasonBudget, want: botmetrics.PlanBudget},
		{status: Unreachable, reason: reasonDoor, want: botmetrics.PlanDoor},
		{status: Unreachable, reason: reasonBlocked, want: botmetrics.PlanBlocked},
		{status: Unreachable, reason: reasonNoRoute, want: botmetrics.PlanNoRoute},
		{status: Unreachable, reason: reasonIsolated, want: botmetrics.PlanIsolated},
		{status: Unreachable, reason: reasonNoNav, want: botmetrics.PlanNoNav},
	}
	for _, tt := range tests {
		w := Walker{status: tt.status, reason: tt.reason}
		if got := w.planOutcome(tt.ok); got != tt.want {
			t.Errorf("ok %v status %v reason %q: %v, want %v", tt.ok, tt.status, tt.reason, got, tt.want)
		}
	}
}

// TestWalkPlanCounted checks that a walk's plan is counted once, as ok,
// with its duration (aheadWalk plans the route around the U).
func TestWalkPlanCounted(t *testing.T) {
	_, reg, _, at := aheadWalk(t)
	s := reg.Collect(at)
	if s.NavPlans[botmetrics.PlanOK.String()] != 1 || s.NavPlanMicros.Count != 1 {
		t.Fatalf("plans %v timed %d, want one ok plan timed", s.NavPlans, s.NavPlanMicros.Count)
	}
}
