package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// memberDeathAttrs is MemberDeath's attributes by key.
func memberDeathAttrs(t *testing.T, r *srig, now time.Time) map[string]any {
	t.Helper()
	attrs := r.p.MemberDeath(now)
	got := map[string]any{}
	for i := 0; i+1 < len(attrs); i += 2 {
		got[attrs[i].(string)] = attrs[i+1]
	}
	return got
}

// TestMemberDeathWalk holds what a join member's death record says of its leader
// (#1732): the leader, how far off and how old that is, how long since the join and
// the seat, and the walk the death cut short.
func TestMemberDeathWalk(t *testing.T) {
	gather := botclient.DefaultPersona().Lead.WithDefaults().GatherRange
	// near and far are where the leader is reported, the bot standing at the origin.
	near, far := Point{X: gather}, Point{X: gather + 1}
	tick := func(r *srig, leader Point, now time.Time) {
		r.report(leadID, leader, now)
		r.p.TripToBotLeader(now)
	}
	for _, tt := range []struct {
		name string
		run  func(r *srig)
		want map[string]any
	}{
		{name: "never near: joining, the leader in sight", run: func(r *srig) {
			r.w.Apply(botclient.CharInfo{ObjectID: leadID, Name: "Leader", Pos: far}, t0)
			r.p.TripToBotLeader(t0)
		}, want: map[string]any{"join_leader": "Leader", "leader_dist": int(far.X), "leader_pos_age": "0s", "join_age": "1m0s", "seated_age": "1m0s", "was_with_leader": false, "walk": walkJoining}},
		{
			name: "with its leader", run: func(r *srig) { tick(r, near, t0) },
			want: map[string]any{"leader_dist": int(near.X), "leader_pos_age": "1m0s", "was_with_leader": true, "walk": walkWith},
		},
		{name: "its leader walked off", run: func(r *srig) {
			tick(r, near, t0)
			tick(r, far, at(30*time.Second))
		}, want: map[string]any{"leader_dist": int(far.X), "leader_pos_age": "30s", "was_with_leader": true, "walk": walkBehind}},
		{name: "on the way back from a death", run: func(r *srig) {
			tick(r, near, t0)
			r.p.MemberDeath(at(time.Second))
			tick(r, far, at(30*time.Second))
		}, want: map[string]any{"was_with_leader": true, "walk": walkReturning}},
		{name: "a corpse beside its leader has not walked back to it", run: func(r *srig) {
			tick(r, near, t0)
			r.w.Apply(botclient.Die{ObjectID: selfID}, at(time.Second))
			r.p.MemberDeath(at(time.Second))
			tick(r, near, at(2*time.Second))
			r.w.Apply(botclient.Revive{ObjectID: selfID}, at(20*time.Second))
			tick(r, far, at(30*time.Second))
		}, want: map[string]any{"was_with_leader": true, "walk": walkReturning}},
		{name: "back with its leader after a death", run: func(r *srig) {
			r.p.MemberDeath(at(time.Second))
			tick(r, near, at(2*time.Second))
			tick(r, far, at(30*time.Second))
		}, want: map[string]any{"walk": walkBehind}},
		{name: "out of the party, the join still on", run: func(r *srig) {
			tick(r, near, t0)
			r.w.Apply(botclient.PartySmallWindowDeleteAll{}, at(30*time.Second))
			r.p.TripToBotLeader(at(30 * time.Second))
		}, want: map[string]any{"join_leader": "Leader", "leader_dist": -1, "join_age": "1m0s", "seated_age": "", "was_with_leader": true, "walk": walkBehind}},
		{name: "another leader's join starts anew", run: func(r *srig) {
			tick(r, near, t0)
			r.p.SetSlot(joinSlot("Other"))
			r.w.Apply(botclient.PartySmallWindowDeleteAll{}, at(30*time.Second))
			r.p.TripToBotLeader(at(30 * time.Second))
		}, want: map[string]any{"join_leader": "Other", "leader_dist": -1, "leader_pos_age": "", "join_age": "30s", "seated_age": "", "was_with_leader": false, "walk": walkJoining}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := memberRig(t, tripFee, true)
			delete(r.w.Objects, leadID)
			tt.run(r)
			got := memberDeathAttrs(t, r, at(time.Minute))
			for k, want := range tt.want {
				if got[k] != want {
					t.Errorf("%s = %v, want %v (all: %v)", k, got[k], want, got)
				}
			}
		})
	}
}

// TestMemberDeathNoJoin holds that a bot with no join slot adds nothing to its
// death's record: a leader, and a bot with no slot.
func TestMemberDeathNoJoin(t *testing.T) {
	for _, slot := range []Command{leadSlot("Leader"), {}} {
		r := memberRig(t, tripFee, true)
		r.p.SetSlot(slot)
		r.p.TripToBotLeader(t0)
		if got := r.p.MemberDeath(at(time.Second)); got != nil {
			t.Errorf("slot %v: %v, want nothing", slot.Kind, got)
		}
	}
}
