package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestDemandWantsSeeEveryChange is that DemandWants answers anew after each change of what the board's
// hunt totals are made of, the board's version and the bot's object id, at one time and on (#1613).
func TestDemandWantsSeeEveryChange(t *testing.T) {
	r, reg := scrollRig(t)
	const workshop = int32(0x20000)
	wants := func(step string, want int64) {
		t.Helper()
		if got := r.m.DemandWants(at(time.Second))[scrollTop]; got != want {
			t.Fatalf("%s: the bot hunts the scroll at %d, want %d", step, got, want)
		}
	}
	wants("an empty board", 0)
	reg.SetWants(workshop, []botclient.WantPiece{benchWant(scrollTop)})
	wants("a want made", 1000)
	wants("nothing changed", 1000)
	if a, b := r.m.huntTotals(at(time.Second)), r.m.huntTotals(at(time.Second)); &a[0] != &b[0] {
		t.Error("the totals of a board that did not move are worked out again")
	}
	reg.ClaimWant(selfID, scrollTop, true, time.Hour, t0)
	wants("the bot found it", 0)
	r.w.Self.ObjectID = selfID + 1
	wants("another bot's find", 1000)
	reg.SetWants(workshop, nil)
	wants("the want gone", 0)
	reg.ReleaseWant(selfID, scrollTop)
	one := benchWant(scrollTop)
	one.SetUnits(1)
	reg.SetWants(workshop, []botclient.WantPiece{one})
	wants("a want of one unit", 1000)
	// A unit takes two hunters.
	reg.ClaimWant(selfID+2, scrollTop, false, time.Hour, t0)
	reg.ClaimWant(selfID+3, scrollTop, false, time.Hour, t0)
	wants("two other bots hunting the unit", 0)
}

// TestDemandFindCountsEveryStack is that the demand tick's find reads what the bot carries over every
// stack of an item: a second unit in a slot of its own is a rise (#1613).
func TestDemandFindCountsEveryStack(t *testing.T) {
	first := botclient.Item{ObjectID: scrollTopObj, TemplateID: scrollTop, Count: 1}
	r, reg := scrollRig(t, first)
	reg.SetWants(0x20000, []botclient.WantPiece{benchWant(scrollTop)})
	r.m.DemandTick(at(time.Second))
	second := first
	second.ObjectID++
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{first, second}}, t0)
	r.m.DemandTick(at(time.Second + demandCheck))
	if c, ok := r.m.hunt.claims[scrollTop]; !ok || !c.found {
		t.Fatalf("claims %+v, want the second scroll's find", r.m.hunt.claims)
	}
}
