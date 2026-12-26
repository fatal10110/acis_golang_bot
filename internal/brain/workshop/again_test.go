package workshop

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// againRig is a workshop at the sessions step of its town spell carrying no ore, its baseline
// taken by the first tick.
func againRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	r.ws.Rotate(t0)
	r.ws.step = stepSessions
	if _, ok := r.ws.Rule(at(time.Second)); ok {
		t.Fatal("the baseline tick sent something")
	}
	return r
}

// ore carries n ore.
func (r *rig) ore(n int32) { r.w.Apply(botclient.ItemList{Items: []Item{stack(200, wsOre, n)}}, t0) }

// crafts reports whether the rule at now sends the sword's craft.
func (r *rig) crafts(now time.Duration) bool {
	a, ok := r.ws.Rule(at(now))
	return ok && a.Kind() == botclient.ActCraft && a.Item() == wsSwordRcp
}

// TestCraftAgain: the ore that arrives after the craft step ended, with two enough for the
// sword, arms the craft step again in the same town spell.
func TestCraftAgain(t *testing.T) {
	r := againRig(t)
	if r.crafts(2 * time.Second) {
		t.Fatal("a craft with nothing carried")
	}
	r.ore(2)
	if !r.crafts(3 * time.Second) {
		t.Fatalf("no craft after the ore arrived, step %d", r.ws.step)
	}
	if r.ws.agains != 1 {
		t.Fatalf("agains %d, want the started loop counted", r.ws.agains)
	}
	if !r.ws.town || r.ws.step != stepCraft || !r.cr.Own() {
		t.Fatalf("town %v step %d own %v, want the craft step of the town spell", r.ws.town, r.ws.step, r.cr.Own())
	}
}

// TestCraftAgainNoLoop: ore that makes nothing runs the step once and ends it; the next ticks do
// not run it again, and more ore that does make the sword does.
func TestCraftAgainNoLoop(t *testing.T) {
	r := againRig(t)
	r.ore(1)
	for i := 2; i < 8; i++ {
		if r.crafts(time.Duration(i) * time.Second) {
			t.Fatalf("tick %d: a craft of one ore", i)
		}
		if r.ws.step != stepSessions || r.cr.Own() {
			t.Fatalf("tick %d: step %d own %v, want the sessions step after the step that found nothing", i, r.ws.step, r.cr.Own())
		}
	}
	if r.ws.agains != 0 {
		t.Fatalf("%d loops counted for a re-run that made nothing, want 0 (a burst of arrivals cannot spend the cap)", r.ws.agains)
	}
	r.ore(2)
	if !r.crafts(10 * time.Second) {
		t.Fatal("no craft when the second ore arrived")
	}
}

// TestCraftAgainSaleThenArrival: a sale lowers the baseline, so a later arrival up to the old
// count arms the step.
func TestCraftAgainSaleThenArrival(t *testing.T) {
	r := newRig(t, stack(200, wsOre, 3))
	r.ws.Rotate(t0)
	r.ws.step = stepSessions
	r.ws.Rule(at(time.Second))
	r.ore(0)
	r.ws.Rule(at(2 * time.Second))
	r.ore(2)
	if !r.crafts(3 * time.Second) {
		t.Fatal("no craft for ore that arrived below the first baseline")
	}
}

// TestCraftAgainGates: the arrival arms nothing while a hold, a zero breaker, an unknown book,
// the cap or a dead bot keeps the step from running, and the arrival is not remembered: the
// gate lifting later does not arm it. While a store stands or a hand-over is claimed the arrival
// waits, and arms the step once the session is over.
func TestCraftAgainGates(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(r *rig)
		lift  func(r *rig)
		later bool
	}{
		{name: "a hold", edit: func(r *rig) { r.ws.craftHold = at(time.Hour) }, lift: func(r *rig) { r.ws.craftHold = time.Time{} }},
		{name: "no fail streak", edit: func(r *rig) { r.cfg.Persona.Crafter.FailStreak = 0 }, lift: func(r *rig) { r.cfg.Persona.Crafter.FailStreak = 3 }},
		{name: "no timeout streak", edit: func(r *rig) { r.cfg.Persona.Crafter.TimeoutStreak = 0 }, lift: func(r *rig) { r.cfg.Persona.Crafter.TimeoutStreak = 3 }},
		{name: "the book unknown", edit: func(r *rig) { r.w.Recipes.DwarvenKnown = false }, lift: func(r *rig) { r.w.Recipes.DwarvenKnown = true }},
		{name: "dead", edit: func(r *rig) { r.w.Self.Dead = true }, lift: func(r *rig) { r.w.Self.Dead = false }},
		{name: "the cap", edit: func(r *rig) { r.ws.agains = maxAgain }, lift: func(r *rig) { r.ws.agains = 0 }},
		{name: "a store shown", edit: func(r *rig) { r.w.Self.StoreType = 1 }, lift: func(r *rig) { r.w.Self.StoreType = 0 }, later: true},
		{name: "a store opening", edit: func(r *rig) { r.ws.Hooks().Active = func() bool { return true } }, lift: func(r *rig) { r.ws.Hooks().Active = nil }, later: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := againRig(t)
			tt.edit(r)
			r.ore(2)
			if r.crafts(2 * time.Second) {
				t.Fatal("a craft with the gate closed")
			}
			if r.ws.step != stepSessions || r.cr.Own() {
				t.Fatalf("step %d own %v, want the sessions step", r.ws.step, r.cr.Own())
			}
			tt.lift(r)
			if got := r.crafts(3 * time.Second); got != tt.later {
				t.Fatalf("craft with the gate lifted = %v, want %v", got, tt.later)
			}
		})
	}
}

// TestCraftAgainClaim: a claimed hand-over holds the re-run, which runs once the claim is gone.
func TestCraftAgainClaim(t *testing.T) {
	r := claimed(t)
	r.w.Recipes.Dwarven, r.w.Recipes.DwarvenKnown, r.w.Recipes.CommonKnown = []int32{wsSwordRcp}, true, true
	r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 1}
	r.w.Apply(botclient.ItemList{Items: []Item{{ObjectID: 100, TemplateID: adena, Count: 1_000_000}}}, t0)
	r.ws.Rule(at(time.Second))
	r.w.Apply(botclient.ItemList{Items: []Item{{ObjectID: 100, TemplateID: adena, Count: 1_000_000}, stack(200, wsOre, 2)}}, t0)
	if !r.ws.d.Trade.HandoverHolds(at(2*time.Second)) && !r.ws.d.Trade.ClaimLive(at(2*time.Second)) {
		t.Fatal("the claim is gone")
	}
	if r.crafts(2 * time.Second) {
		t.Fatal("a craft while a hand-over is claimed")
	}
	r.ws.d.Trade.Hand().Claim = 0
	if !r.crafts(3 * time.Second) {
		t.Fatalf("no craft once the claim is gone, step %d", r.ws.step)
	}
}

// TestCraftAgainNewSpell: a town spell starts with no baseline and no re-run counted.
func TestCraftAgainNewSpell(t *testing.T) {
	r := againRig(t)
	r.ws.agains = 3
	r.ws.townSpell(at(2 * time.Second))
	if r.ws.agains != 0 || r.ws.againSeen || r.ws.againBase != nil {
		t.Fatalf("agains %d seen %v base %v, want a fresh spell", r.ws.agains, r.ws.againSeen, r.ws.againBase)
	}
}

// TestCraftAgainPostedHandover: a hand-over posted for the workshop, which it claims at this very
// tick, holds the re-run before the claim was ever made.
func TestCraftAgainPostedHandover(t *testing.T) {
	r, reg := board(t)
	r.w.Recipes.Dwarven, r.w.Recipes.DwarvenKnown, r.w.Recipes.CommonKnown = []int32{wsSwordRcp}, true, true
	r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 1}
	r.ws.Rotate(t0)
	r.ws.step = stepSessions
	r.ws.Rule(at(time.Second))
	reg.PostHandover(otherBot, wsHelmRcp, 0, []int32{selfID}, 0, t0)
	r.w.Apply(botclient.ItemList{Items: []Item{{ObjectID: 100, TemplateID: adena, Count: 1_000_000}, stack(200, wsOre, 2)}}, t0)
	if r.crafts(2 * time.Second) {
		t.Fatal("a craft with a hand-over posted for the workshop")
	}
	if !r.ws.d.Trade.ClaimLive(at(2 * time.Second)) {
		t.Fatal("the workshop claimed nothing: the rig does not hold the case")
	}
}

// TestCraftAgainWalkBack: the keeper stands out of the town, so the craft step ends and walkBack
// holds the turn; ore bought meanwhile (the shop's row comes before the workshop's) is a rise at
// the sessions step, not part of its baseline, and the craft follows it.
func TestCraftAgainWalkBack(t *testing.T) {
	r := leaving(t)
	r.w.Recipes = botclient.RecipeBook{Dwarven: []int32{wsSwordRcp}, DwarvenKnown: true, CommonKnown: true, MaxMP: 100}
	r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 1}
	r.ore(0)
	r.ws.step, r.ws.deadline = stepCraft, at(stepTimeout)
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 4300 + botclient.StoreTownRadius + 500}}, t0)
	if a, ok := r.ws.Rule(at(time.Second)); ok && a.Kind() == botclient.ActCraft {
		t.Fatal("a craft with no ore")
	}
	if !r.ws.againSeen {
		t.Fatal("the craft step took no baseline")
	}
	r.ore(2)
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: r.ws.anchor}, t0)
	for i := 2; i < 10; i++ {
		if r.crafts(time.Duration(i) * time.Second) {
			return
		}
	}
	t.Fatalf("no craft after the walk back, step %d base %v", r.ws.step, r.ws.againBase)
}

// TestCraftAgainDuringLoop: ore that arrives while the make loop runs is not in the loop's plan
// and not in the baseline: the craft follows the loop's last answer.
func TestCraftAgainDuringLoop(t *testing.T) {
	r := newRig(t, stack(200, wsOre, 2))
	r.ws.Rotate(t0)
	r.ws.step, r.ws.deadline = stepCraft, at(stepTimeout)
	if !r.crafts(time.Second) {
		t.Fatal("no first craft")
	}
	r.ore(0)
	r.ws.Rule(at(1500 * time.Millisecond)) // the loop waits for its answer, its two ore spent
	r.ore(2)                               // a purchase during the loop
	r.ws.End()                             // the loop's last answer
	for i := 2; i < 10; i++ {
		if r.crafts(time.Duration(i) * time.Second) {
			return
		}
	}
	t.Fatalf("no craft after the loop, step %d base %v", r.ws.step, r.ws.againBase)
}

// TestCraftAgainClaimAfterWait: the hand-over's wait (HandoverWait) ended, so HandoverHolds is
// false, but the claim lives on until its TTL: ClaimLive alone holds the re-run.
func TestCraftAgainClaimAfterWait(t *testing.T) {
	r := claimed(t)
	r.w.Recipes.Dwarven, r.w.Recipes.DwarvenKnown, r.w.Recipes.CommonKnown = []int32{wsSwordRcp}, true, true
	r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 1}
	r.ore(0)
	r.ws.Rule(at(time.Second))
	r.ws.d.Trade.HandoverHolds(at(time.Second)) // the workshop is ready on the board
	r.ore(2)
	late := time.Second + botclient.HandoverWait + time.Second
	if r.ws.d.Trade.HandoverHolds(at(late)) || !r.ws.d.Trade.ClaimLive(at(late)) {
		t.Fatalf("holds %v live %v, want the wait over and the claim alive", r.ws.d.Trade.HandoverHolds(at(late)), r.ws.d.Trade.ClaimLive(at(late)))
	}
	if r.crafts(late) {
		t.Fatal("a craft while the hand-over is claimed")
	}
}
