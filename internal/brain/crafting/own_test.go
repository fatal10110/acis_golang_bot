package crafting

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// TestOwnCycleHooks: while the cycle is the workshop's own (the make loop from the bot's
// stock, no board, no clan, no warehouse step), the re-plan, the breaker and the end are
// the workshop's hooks, the weight guard and an overload end the step with no deposit, and
// the clan's products are not counted. The workshop's port adds the starter that sets own.
func TestOwnCycleHooks(t *testing.T) {
	own := func(t *testing.T) (*rig, *[]string) {
		r := making(t)
		var calls []string
		h := r.c.Hooks()
		h.OwnReplan = func(time.Time) { calls = append(calls, "replan") }
		h.OwnTrip = func(time.Time) { calls = append(calls, "trip") }
		h.OwnEnd = func() { calls = append(calls, "end") }
		r.c.c.own = true
		return r, &calls
	}
	t.Run("a missing material re-plans", func(t *testing.T) {
		r, calls := own(t)
		r.sendCraft(at(time.Second))
		r.feed(at(time.Second+100*time.Millisecond), botclient.SystemMessage{ID: msgMissingS2S1ToCreate}, madeInfo(botclient.RecipeMadeFailed))
		r.decide(at(2 * time.Second))
		if len(*calls) != 1 || (*calls)[0] != "replan" {
			t.Fatalf("calls %v, want the workshop's re-plan", *calls)
		}
	})
	t.Run("a failed roll re-plans", func(t *testing.T) {
		r, _ := own(t)
		r.sendCraft(at(time.Second))
		r.feed(at(time.Second+100*time.Millisecond), botclient.SystemMessage{ID: msgItemMixingFailed}, madeInfo(botclient.RecipeMadeFailed))
		if !r.c.c.replan {
			t.Fatal("a failed roll of the workshop's craft plans nothing again")
		}
	})
	t.Run("the breaker trips the workshop's step", func(t *testing.T) {
		r, calls := own(t)
		r.c.trip(at(time.Second))
		if len(*calls) != 1 || (*calls)[0] != "trip" || r.cfg.Link().Crafter().HoldUntil() != (time.Time{}) {
			t.Fatalf("calls %v link %+v, want the workshop's trip and no clan hold", *calls, r.cfg.Link().Crafter())
		}
	})
	t.Run("the weight guard ends the step", func(t *testing.T) {
		r, calls := own(t)
		r.sendCraft(at(time.Second))
		r.w.Self.Load, r.w.Self.MaxLoad = 500, 1000
		r.feed(at(time.Second+100*time.Millisecond), madeInfo(botclient.RecipeMadeSuccess))
		r.decide(at(2 * time.Second))
		if len(*calls) != 1 || (*calls)[0] != "end" || r.c.c.phase != craftMake {
			t.Fatalf("calls %v phase %v, want the end and no deposit", *calls, r.c.c.phase)
		}
	})
	t.Run("a finished plan ends the step", func(t *testing.T) {
		r, calls := own(t)
		r.c.c.plan = craftplan.Plan{}
		r.decide(at(time.Second))
		if len(*calls) != 1 || (*calls)[0] != "end" {
			t.Fatalf("calls %v, want the end", *calls)
		}
	})
	t.Run("no hooks: nothing", func(t *testing.T) {
		r := making(t)
		r.c.c.own = true
		r.c.trip(t0)
		r.c.finish(t0)
		r.c.c.replan = true
		r.decide(at(time.Second))
	})
}
