package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// The follow side answers as a feature that is off on a nil Party (docs/new-brain.md
// section 1): TestNilReceivers calls every exported method with the zero arguments,
// this one checks each answer.
func TestFollowSideNilParty(t *testing.T) {
	var p *Party
	for name, rule := range map[string]func(time.Time) (Action, bool){
		"Follow": p.Follow, "Pull": p.Pull, "Raise": p.Raise, "Assist": p.Assist,
	} {
		if a, ok := rule(t0); ok || a.Kind() != 0 {
			t.Errorf("%s of a nil Party = %v %v, want no match", name, a.Kind(), ok)
		}
	}
	if p.TownTick(t0) || p.PartyTrip() || p.LeaderReported() || p.DefendTarget(t0) != 0 {
		t.Error("a nil Party ticks the town, is on a trip, knows its leader's report or defends")
	}
	if scroll, ok := p.ChaseRecall(t0); scroll || ok {
		t.Error("a nil Party chases its leader")
	}
	if a := p.RecallAfterLeader(t0); a.Kind() != 0 {
		t.Errorf("RecallAfterLeader of a nil Party = %v, want none", a.Kind())
	}
	if t0, ok := p.TownOf(Point{}); ok || t0 != (Point{}) {
		t.Error("a nil Party has a town")
	}
	if _, ok := p.FollowDue(); ok {
		t.Error("a nil Party wakes for a re-path")
	}
	if _, ok := p.DefendDue(); ok {
		t.Error("a nil Party wakes for a defence")
	}
	// The nil *Party stored in errand.Config.Party is a non-nil interface: its answers
	// are errand's nil answers, no leash and every spawn.
	var ep errand.Party = p
	if ep.TownLeash(t0) != errand.LeashNone || !ep.SpawnWalk(t0)(Point{X: 1}) {
		t.Error("a nil Party leashes the bot or bars a spawn")
	}
	p.DropPlans()
	p.FollowSent(Action{}, t0)
	p.FollowSpend(t0)
	p.DefendSpend(t0)
	p.LeavePartySent()
	p.MateHit(1, 2, t0)
	p.RaiseSent(Action{}, t0)
	p.RaiseProposed(1513, t0)
}

// A Party with no world is off too, and one with no follow dependencies decides
// nothing.
func TestFollowSideWithoutDeps(t *testing.T) {
	var off Party
	if _, ok := off.Follow(t0); ok || off.TownTick(t0) {
		t.Error("a zero Party follows")
	}
	r := newRig(t)
	for name, rule := range map[string]func(time.Time) (Action, bool){
		"Follow": r.p.Follow, "Pull": r.p.Pull, "Raise": r.p.Raise, "Assist": r.p.Assist,
	} {
		if a, ok := rule(t0); ok || a.Kind() != 0 {
			t.Errorf("%s with no follow dependencies = %v %v, want no match", name, a.Kind(), ok)
		}
	}
	if scroll, ok := r.p.ChaseRecall(t0); scroll || ok || r.p.TownTick(t0) || r.p.LeaderReported() || r.p.PartyTrip() {
		t.Error("a party with no follow dependencies recalls or ticks")
	}
	r.p.MateHit(1, 2, t0)
	r.p.RaiseSent(botclient.Action{}, t0)
	if r.p.DefendTarget(t0) != 0 {
		t.Error("a party with no combat defends")
	}
}
