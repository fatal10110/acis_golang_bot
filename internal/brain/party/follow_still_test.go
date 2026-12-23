package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// TestFollowStill (#344): a leader counts as standing still once it was neither seen
// moving nor found away from where it was at the last decision for followStill in
// sight, followReportStill out of sight; a leader never seen moving stands still
// from the first decision.
func TestFollowStill(t *testing.T) {
	lead := Point{X: home.X + 400, Y: home.Y}
	at0 := func(dx int32) Point { return Point{X: lead.X + dx, Y: lead.Y} }
	away := func(f *frig, _ time.Time) { delete(f.w.Objects, leaderID) }
	report := func(p Point) func(*frig, time.Time) {
		return func(f *frig, now time.Time) {
			away(f, now)
			f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: p}}}, now)
		}
	}
	rereport := func(p Point) func(*frig, time.Time) {
		return func(f *frig, now time.Time) {
			f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: p}}}, now)
		}
	}
	runTo := func(from, to Point) func(*frig, time.Time) {
		return func(f *frig, now time.Time) {
			f.w.Apply(botclient.MoveToLocation{ObjectID: leaderID, Origin: from, Dest: to}, now)
		}
	}
	stopAt := func(p Point) func(*frig, time.Time) {
		return func(f *frig, now time.Time) { f.w.Apply(botclient.StopMove{ObjectID: leaderID, Pos: p}, now) }
	}
	type step struct {
		at   time.Duration
		do   func(*frig, time.Time)
		want bool
	}
	far := Point{X: lead.X + 1500, Y: lead.Y}
	tests := []struct {
		name  string
		steps []step
	}{
		{"in sight, never moved", []step{{at: time.Second, want: true}, {at: 10 * time.Second, want: true}}},
		{"in sight, moving", []step{
			{at: time.Second, do: runTo(lead, far), want: false},
			{at: 10 * time.Second, want: false},
		}},
		{"in sight, stopped", []step{
			{at: time.Second, do: runTo(lead, far), want: false},
			{at: 2 * time.Second, do: stopAt(at0(100)), want: false},
			{at: 4*time.Second + 999*time.Millisecond, want: false},
			{at: 5 * time.Second, want: true},
		}},
		{"in sight, stepped aside between decisions", []step{
			{at: time.Second, want: true},
			{at: 2 * time.Second, do: stopAt(at0(300)), want: false},
			{at: 5 * time.Second, want: true},
		}},
		{"in sight, a nudge within SameDest", []step{
			{at: time.Second, want: true},
			{at: 2 * time.Second, do: stopAt(at0(walk.SameDest)), want: true},
		}},
		{"out of sight, first report", []step{
			{at: time.Second, do: report(at0(3000)), want: true},
		}},
		{"out of sight, a report that moved", []step{
			{at: time.Second, do: report(at0(3000)), want: true},
			{at: 13 * time.Second, do: rereport(at0(3500)), want: false},
			{at: 25 * time.Second, do: rereport(at0(3500)), want: false},
			{at: 26 * time.Second, want: true},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFrig(t, frigOpts{nav: true})
			f.join(lead)
			f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: lead, RunSpeed: 100, WalkSpeed: 50, Running: true}, t0)
			v := &f.p.follow.slot
			for _, s := range tc.steps {
				now := at(s.at)
				if s.do != nil {
					s.do(f, now)
				}
				view, ok := f.p.leaderOf(leaderID, now)
				if !ok {
					t.Fatalf("at %v: no leader", s.at)
				}
				if got := v.still(view, now); got != s.want {
					t.Fatalf("at %v: still = %v, want %v", s.at, got, s.want)
				}
			}
		})
	}
}

// TestFollowWalkPurpose (#344): the walk toward a leader that stands still is the
// walker's FollowStill, with long segments; toward one that moves, Follow, whose
// segments stay short.
func TestFollowWalkPurpose(t *testing.T) {
	for _, tc := range []struct {
		name   string
		moving bool
		want   walk.Purpose
	}{
		{"leader standing still", false, walk.FollowStill},
		{"leader moving", true, walk.Follow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFrig(t, frigOpts{nav: true})
			lead := Point{X: home.X + 3000, Y: home.Y}
			f.join(lead)
			f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: lead, RunSpeed: 100, WalkSpeed: 50, Running: true}, t0)
			if tc.moving {
				f.w.Apply(botclient.MoveToLocation{ObjectID: leaderID, Origin: lead, Dest: Point{X: lead.X, Y: lead.Y + 1500}}, t0)
			}
			f.follows(time.Second)
			a, _ := f.follows(time.Second + f.cfg.Persona.Follow.DelayMax)
			to, moved := moveTo(t, a)
			if !moved {
				t.Fatalf("after the delay: %v, want a move", a.Kind())
			}
			if got := f.wk.Purpose(); got != tc.want {
				t.Errorf("walk purpose %v, want %v", got, tc.want)
			}
			long := horizontal2(home, to) > 600*600
			if long == tc.moving {
				t.Errorf("first segment %v -> %v: long = %v, want %v", home, to, long, !tc.moving)
			}
		})
	}
}
