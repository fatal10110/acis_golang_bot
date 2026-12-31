package botmetrics

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

// TestMetricsNavPlanCause sums the route plans' causes of every bot, a removed
// one's too, every cause present, before the first collection as well; a nil
// bot and a cause out of range count nothing.
func TestMetricsNavPlanCause(t *testing.T) {
	r := NewRegistry()
	zero := map[string]uint64{"other": 0, "new_goal": 0, "new_slot": 0, "after_click": 0, "watchdog": 0, "refused_again": 0}
	if got := r.Last().NavPlanCauses; !maps.Equal(got, zero) {
		t.Errorf("before the first collection %v, want %v", got, zero)
	}
	a, b := r.NewBot(), r.NewBot()
	var none *Bot
	for _, c := range []PlanCause{CauseNewGoal, CauseNewSlot, CauseNewSlot, CauseAfterClick, CauseWatchdog, CauseRefusedAgain, planCauses} {
		a.NavPlanCause(c)
		none.NavPlanCause(c)
	}
	b.NavPlanCause(CauseOther)
	b.NavPlanCause(CauseAfterClick)
	r.Remove(b)
	want := map[string]uint64{"other": 1, "new_goal": 1, "new_slot": 2, "after_click": 2, "watchdog": 1, "refused_again": 1}
	s := r.Collect(t0)
	if !maps.Equal(s.NavPlanCauses, want) {
		t.Errorf("causes %v, want %v", s.NavPlanCauses, want)
	}
	out, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"nav_plan_causes_total":{"after_click":2,`) {
		t.Errorf("snapshot JSON holds no causes: %s", out)
	}
}
