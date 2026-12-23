package partybuffer

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// reportBeth reports Beth at x to the party window at now.
func (r *rig) reportBeth(x int32, now time.Time) {
	r.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: bethID, Pos: Point{X: x}}}}, now)
}

// TestReachTarget: the member the buffer walks to is a living one within
// GatherRange plus partyBuffReach (2200) on whom a kit buff is due that row
// "rebuff" cannot cast from where the bot stands: out of sight; one in sight is
// rebuff's, one farther is the gather's, a member buffed or dead needs no walk.
func TestReachTarget(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig)
		want int32
	}{
		{name: "a stripped member out of sight at 1800", want: bethID},
		{name: "a stripped member out of sight at 3000", edit: func(r *rig) { r.reportBeth(3000, at(time.Second)) }},
		{name: "a stripped member in sight is rebuff's", edit: func(r *rig) {
			r.w.Apply(botclient.CharInfo{ObjectID: bethID, Name: "Beth", Pos: Point{X: 800}}, at(time.Second))
		}},
		{name: "a member buffed", edit: func(r *rig) { r.spelled(bethID, at(time.Second), effects(might, shield)...) }},
		{name: "a member holding one buff of two", edit: func(r *rig) { r.spelled(bethID, at(time.Second), effects(might)...) }, want: bethID},
		{name: "a dead member", edit: func(r *rig) {
			r.w.Apply(botclient.PartySmallWindowUpdate{Member: botclient.PartyMember{ObjectID: bethID, Name: "Beth", HP: 0, MaxHP: 100}}, at(time.Second))
		}},
		{name: "a member whose position was never reported", edit: func(r *rig) { r.w.Party.Members[bethID].PosAt = time.Time{} }},
		{name: "a kit that buffs no member", edit: func(r *rig) { r.kit.Buffs = []botclient.Buff{{Skill: selfOnly, Self: true}} }},
		{name: "a Party buff on a member out of reach", edit: func(r *rig) {
			r.kit.Buffs = []botclient.Buff{{Skill: shield, Party: true}}
			r.w.Apply(botclient.CharInfo{ObjectID: bethID, Name: "Beth", Pos: Point{X: 1500}}, at(time.Second))
		}, want: bethID},
		{name: "a Party buff on a member in reach", edit: func(r *rig) {
			r.kit.Buffs = []botclient.Buff{{Skill: shield, Party: true}}
			r.w.Apply(botclient.CharInfo{ObjectID: bethID, Name: "Beth", Pos: Point{X: 900}}, at(time.Second))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, kitBuffs()...)
			r.party()
			r.spelled(bethID, at(time.Second))
			if tt.edit != nil {
				tt.edit(r)
			}
			if id, _, _ := r.f.reachTarget(at(2 * time.Second)); id != tt.want {
				t.Fatalf("reachTarget = %#x, want %#x", id, tt.want)
			}
		})
	}
}

// TestBuffReach: the row walks the buffer toward the due member, and nothing
// that holds the buffer where it is lets it: combat, leading, an errand, the
// party's trip, a rest the gap holds.
func TestBuffReach(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig)
		want botclient.ActionKind
	}{
		{name: "a stripped member out of sight", want: botclient.ActMove},
		{name: "in combat", edit: func(r *rig) { r.w.Self.InCombat = true }},
		{name: "on an errand", edit: func(r *rig) { r.errand = true }},
		{name: "on the party's trip", edit: func(r *rig) { r.f.hooks.PartyTrip = func() bool { return true } }},
		{name: "off the party's trip", edit: func(r *rig) { r.f.hooks.PartyTrip = func() bool { return false } }, want: botclient.ActMove},
		{name: "leading", edit: func(r *rig) {
			r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel Beth"})
			r.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{row(abelID, "Abel", mystic), row(bethID, "Beth", mystic)}}, t0)
			r.spelled(bethID, at(time.Second))
			r.reportBeth(1800, at(time.Second))
		}},
		{name: "no walker", edit: func(r *rig) { r.f.walker = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, testNav(t), kitBuffs()...)
			r.party()
			r.spelled(bethID, at(time.Second))
			if tt.edit != nil {
				tt.edit(r)
			}
			a, ok := r.f.BuffReach(at(2 * time.Second))
			if tt.want == 0 && ok || tt.want != 0 && (!ok || a.Kind() != tt.want) {
				t.Fatalf("BuffReach = %v %v, want kind %v", a.Kind(), ok, tt.want)
			}
		})
	}
}

// TestBuffReachSits: a sitting buffer stands up first, by the one toggle.
func TestBuffReachSits(t *testing.T) {
	r := newRig(t, testNav(t), kitBuffs()...)
	r.party()
	r.spelled(bethID, at(time.Second))
	r.w.Self.Sitting = true
	a, ok := r.f.BuffReach(at(2 * time.Second))
	if !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("BuffReach of a sitting buffer = %v %v, want the sit/stand toggle", a.Kind(), ok)
	}
}

// TestBuffReachWalk: the walk re-aims at the due member only once it moved past
// Follow.Repath (250) from where the walk aimed, and a walk the walker finds
// unreachable holds the row for buffRetry (#949, item 3).
func TestBuffReachWalk(t *testing.T) {
	r := newRig(t, testNav(t), kitBuffs()...)
	r.party()
	r.spelled(bethID, at(time.Second))
	for _, s := range []struct {
		x      int32
		d      time.Duration
		anchor int32
	}{{x: 1800, d: 2 * time.Second, anchor: 1800}, {x: 1900, d: 3 * time.Second, anchor: 1800}, {x: 2100, d: 4 * time.Second, anchor: 2100}} {
		r.reportBeth(s.x, at(s.d))
		if _, ok := r.f.BuffReach(at(s.d)); !ok || r.f.walk.id != bethID || r.f.walk.anchor.X != s.anchor {
			t.Fatalf("Beth at %d: walking %v to %v, want a walk aimed at X %d", s.x, ok, r.f.walk.anchor, s.anchor)
		}
	}

	// No geodata: the walker finds Beth unreachable and the row holds a minute.
	n := newRig(t, nil, kitBuffs()...)
	n.party()
	n.spelled(bethID, at(time.Second))
	if _, ok := n.f.BuffReach(at(2 * time.Second)); ok || !n.f.walk.heldUntil.Equal(at(2*time.Second).Add(buffRetry)) {
		t.Fatalf("unreachable: matched %v, held until %v, want no walk until %v", ok, n.f.walk.heldUntil, at(2*time.Second).Add(buffRetry))
	}
	if _, ok := n.f.BuffReach(at(30 * time.Second)); ok || n.f.walk.id != 0 {
		t.Fatal("walked again before buffRetry")
	}
	if _, ok := n.f.BuffReach(at(63 * time.Second)); ok || n.f.walk.heldUntil.Before(at(63*time.Second)) {
		t.Fatalf("after buffRetry the walker is asked again and ends unreachable again: held until %v", n.f.walk.heldUntil)
	}
}
