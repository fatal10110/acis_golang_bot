package trip

import (
	"bytes"
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// walkToLink takes a trip planned by hand (Begin) through the gatekeeper's two
// pages: the select click, the talk, the page with the list link and the list
// with the destination's link, each frame as the kernel's send and sent hook
// give it. It returns the trip at the destination's link, sent.
func walkToLink(t *testing.T, r *rig, tr *Trip) {
	t.Helper()
	r.keeperInSight()
	tr.Begin(0, tr.d.Cfg.Travel.Gate(0).Dests()[listIndex])
	now := at(time.Second)
	a, ok := tr.Rule(now)
	if !ok || a.Kind() != botclient.ActSelect {
		t.Fatalf("first frame = %v %v, want the select click", a.Kind(), ok)
	}
	send(tr, a, now)
	r.w.Apply(botclient.MyTargetSelected{ObjectID: keeper}, now)
	now = at(2 * time.Second)
	a, ok = tr.Rule(now)
	if !ok || a.Kind() != botclient.ActTalk {
		t.Fatalf("second frame = %v %v, want the talk click", a.Kind(), ok)
	}
	send(tr, a, now)
	r.page(at(3*time.Second), "npc_"+itoa(keeper)+"_teleport_request")
	tr.Page(botclient.NpcHtmlMessage{ObjectID: keeper}, at(3*time.Second))
	a, ok = tr.Rule(at(4 * time.Second))
	if !ok || !isBypass(a, "npc_"+itoa(keeper)+"_teleport_request") {
		t.Fatalf("third frame = %v %v, want the list link", a.Kind(), ok)
	}
	send(tr, a, at(4*time.Second))
	r.page(at(5*time.Second), "npc_"+itoa(keeper)+"_teleport "+itoa(listIndex))
	tr.Page(botclient.NpcHtmlMessage{ObjectID: keeper}, at(5*time.Second))
}

// isBypass reports whether a is the bypass of command cmd.
func isBypass(a Action, cmd string) bool {
	return a.Kind() == botclient.ActBypass && bytes.Equal(a.Payload(), botclient.BypassAction(cmd).Payload())
}

func itoa(v int32) string { return strconv.Itoa(int(v)) }

func TestTripWalksTheGatekeeperPages(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	walkToLink(t, r, tr)
	link := "npc_" + itoa(keeper) + "_teleport " + itoa(listIndex)
	a, ok := tr.Rule(at(6 * time.Second))
	if !ok || !isBypass(a, link) {
		t.Fatalf("frame = %v %v, want the destination's link %q", a.Kind(), ok, link)
	}
	send(tr, a, at(6*time.Second))
	if !tr.Gone() {
		t.Fatal("the destination's link did not start the wait for the teleport")
	}
	// Held while the teleport is awaited, then given up on: the gatekeeper is
	// shunned and the trip ends.
	if a, ok := tr.Rule(at(10 * time.Second)); !ok || a.Kind() != 0 {
		t.Errorf("rule while the teleport is awaited = %v %v, want a hold", a.Kind(), ok)
	}
	if _, ok := tr.Rule(at(6*time.Second + DepartTimeout)); ok || tr.Active() {
		t.Errorf("the refused trip stays: active %v", tr.Active())
	}
	if !tr.Shunned(0, at(7*time.Minute)) || tr.Shunned(0, at(6*time.Second+DepartTimeout+ShunFor)) {
		t.Error("the refusing gatekeeper is not shunned for ShunFor")
	}
}

func TestTripRefusalOfAFollowedTrip(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	var why string
	var fee int32
	tr.Hooks().LeaderTeleported = func() bool { return true }
	tr.Hooks().CannotFollow = func(w string, f int32) { why, fee = w, f }
	r.keeperInSight()
	tr.BeginFollow(0, tr.d.Cfg.Travel.Gate(0).Dests()[listIndex])
	tr.step = stepGone
	tr.v.Await(at(time.Second))
	if _, ok := tr.Rule(at(2 * time.Second)); ok {
		t.Fatal("a refused trip holds the turn")
	}
	if why == "" || fee != 1000 {
		t.Errorf("CannotFollow(%q, %d), want the refusal with the destination's fare 1000", why, fee)
	}
}

func TestTripNoLinkShunsTheGatekeeper(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	r.keeperInSight()
	tr.Begin(0, tr.d.Cfg.Travel.Gate(0).Dests()[listIndex])
	now := at(time.Second)
	a, _ := tr.Rule(now)
	send(tr, a, now)
	r.page(at(2*time.Second), "npc_"+itoa(keeper)+"_Chat 1")
	tr.Page(botclient.NpcHtmlMessage{ObjectID: keeper}, at(2*time.Second))
	if tr.Active() {
		t.Fatal("a page with no teleport link left the trip on")
	}
	if !tr.Shunned(0, at(23*time.Hour)) || tr.Shunned(0, at(25*time.Hour)) {
		t.Error("the gatekeeper is not shunned for a day")
	}
}

// An unanswered link is asked again by talking to the gatekeeper first: the
// server would refuse a link of a page another replaced.
func TestTripTalksAgainAfterAnUnansweredLink(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	walkToLink(t, r, tr)
	a, _ := tr.Rule(at(6 * time.Second))
	send(tr, a, at(6*time.Second))
	tr.step = stepGo
	tr.v.Await(at(7 * time.Second))
	// Another page replaced the gatekeeper's: the link is gone.
	r.page(at(8*time.Second), "npc_"+itoa(keeper)+"_Chat 1")
	a, ok := tr.Rule(at(9 * time.Second))
	if tr.step != stepTalk || !ok || a.Kind() == botclient.ActBypass {
		t.Errorf("step %v, frame %v %v, want the talk again", tr.step, a.Kind(), ok)
	}
}

func TestTripRuleHolds(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	tests := []struct {
		name  string
		setup func()
		want  bool
	}{
		{name: "no trip and no hop", setup: func() {}, want: false},
		{name: "a hop townhops plans", setup: func() {
			tr.Hooks().PlanHop = func(time.Time) bool {
				tr.Begin(0, tr.d.Cfg.Travel.Gate(0).Dests()[listIndex])
				r.keeperInSight()
				return true
			}
		}, want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup()
			if _, ok := tr.Rule(at(time.Second)); ok != tc.want {
				t.Errorf("ok = %v, want %v", ok, tc.want)
			}
		})
	}
	t.Run("in combat the trip waits", func(t *testing.T) {
		r.w.Self.InCombat = true
		defer func() { r.w.Self.InCombat = false }()
		if _, ok := tr.Rule(at(2 * time.Second)); ok {
			t.Error("a bot in combat walks to the gatekeeper")
		}
	})
	t.Run("regrouping holds the leader", func(t *testing.T) {
		tr.End(at(3*time.Second), 0)
		tr.Hooks().PlanHop = nil
		tr.Hooks().Regrouping = func(time.Time) bool { return true }
		if a, ok := tr.Rule(at(4 * time.Second)); !ok || a.Kind() != 0 {
			t.Errorf("rule = %v %v, want a hold", a.Kind(), ok)
		}
	})
	t.Run("a fare call holds the walk and a failed one ends the trip", func(t *testing.T) {
		tr.Hooks().Regrouping = nil
		r.keeperInSight()
		tr.Begin(0, tr.d.Cfg.Travel.Gate(0).Dests()[listIndex])
		held := true
		tr.Hooks().FareHold = func(now time.Time) bool {
			if !held {
				tr.End(now, 0)
			}
			return held
		}
		if a, ok := tr.Rule(at(5 * time.Second)); !ok || a.Kind() != 0 {
			t.Errorf("rule = %v %v, want the fare's hold", a.Kind(), ok)
		}
		held = false
		if _, ok := tr.Rule(at(6 * time.Second)); ok || tr.Active() {
			t.Errorf("a failed fare call left the trip: active %v", tr.Active())
		}
	})
}

func TestTripWarped(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	tr.Begin(0, tr.d.Cfg.Travel.Gate(0).Dests()[listIndex])
	tr.SetOnward(2)
	tr.Shun(1, at(time.Hour))
	tr.Fare().Calls = 3
	tr.Warped(at(time.Minute))
	if tr.Active() || tr.Onward() != 2 || tr.EndedAt() != at(time.Minute) || !tr.Shunned(1, at(time.Minute)) || tr.Fare().Calls != 0 {
		t.Errorf("after the warp: active %v onward %d ended %v fare %+v", tr.Active(), tr.Onward(), tr.EndedAt(), *tr.Fare())
	}
	// A warp with no trip changes nothing.
	tr.SetOnward(0)
	tr.Warped(at(2 * time.Minute))
	if tr.EndedAt() != at(time.Minute) {
		t.Error("a warp with no trip ended one")
	}
	tr.EndOnward()
	if tr.Onward() != 0 {
		t.Error("EndOnward left the onward count")
	}
}

func TestTripSentOnlyForItsVisit(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	var other Action
	other.SetKind(botclient.ActBypass)
	tr.Sent(other, at(time.Second))
	if tr.Gone() {
		t.Error("a bypass with no trip started the wait for a teleport")
	}
}

func TestTripBeginRefusesAnUnknownGatekeeper(t *testing.T) {
	r := newRig(t, 5000)
	tr := r.take()
	tr.Begin(99, Destination{})
	tr.BeginFollow(-1, Destination{})
	if tr.Active() || tr.Follow() {
		t.Error("a gatekeeper the map lacks started a trip")
	}
	tr.BeginFollow(0, tr.d.Cfg.Travel.Gate(0).Dests()[listIndex])
	if !tr.Active() || !tr.Follow() || tr.Onward() != 0 {
		t.Errorf("BeginFollow: active %v follow %v", tr.Active(), tr.Follow())
	}
}

func TestTripPlansNothingWhenItMustNot(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
	}{
		{name: "no travel map", setup: func(r *rig) { r.cfg.Travel = nil }},
		{name: "travel off", setup: func(r *rig) { r.p.Travel.MaxPrice = 0 }},
		{name: "karma", setup: func(r *rig) { r.w.Self.Karma = 5 }},
		{name: "no navigation", setup: func(*rig) {}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, 5000)
			tc.setup(r)
			tr := r.take()
			if tr.PlanPath(zeroNav(), at(time.Hour), nil, 0, func(int) bool { return true }) || tr.Active() {
				t.Error("a trip was planned")
			}
		})
	}
	t.Run("within the gap of the last trip", func(t *testing.T) {
		r := newRig(t, 5000)
		tr := r.take()
		tr.End(at(time.Hour), 0)
		q := Query{NoGap: false}
		if tr.PlanQuery(zeroNav(), at(time.Hour+time.Minute), q) {
			t.Error("planned within the gap")
		}
	})
}
