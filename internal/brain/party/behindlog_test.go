package party

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

const behindLine = "party: unparty out of range of the bot leader"

// behindRig is a join member at the origin of a bot party, its leader out of sight
// and reported by report; rule and errands are what the kernel would tell.
type behindRig struct {
	*srig
	rule    string
	errands []errand.Errand
	log     bytes.Buffer
}

func newBehindRig(t *testing.T) *behindRig {
	t.Helper()
	r := &behindRig{srig: memberRig(t, tripFee, true), rule: followRule}
	delete(r.w.Objects, leadID)
	d := &r.p.follow.d
	d.Log = slog.New(slog.NewJSONHandler(&r.log, nil))
	d.Decision = func() string { return r.rule }
	d.Errands = func() []errand.Errand { return r.errands }
	return r
}

// tick is a decision at now with the leader last reported at x.
func (r *behindRig) tick(x int32, now time.Time) {
	r.report(leadID, Point{X: x}, now)
	r.p.trackMember(now)
}

// line is the one line an unparty writes, nil for none.
func (r *behindRig) line() map[string]any {
	r.t.Helper()
	r.log.Reset()
	r.p.Unparty()
	var line map[string]any
	for _, s := range strings.Split(strings.TrimSpace(r.log.String()), "\n") {
		var m map[string]any
		if s == "" {
			continue
		}
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			r.t.Fatalf("log line %q: %v", s, err)
		}
		if m["msg"] == behindLine {
			if line != nil {
				r.t.Fatalf("two lines: %s", r.log.String())
			}
			line = m
		}
	}
	return line
}

type fakeBehindErrand struct{ errand.Errand }

func (fakeBehindErrand) Name() string { return "shop" }
func (fakeBehindErrand) Active() bool { return true }

type idleBehindErrand struct{ errand.Errand }

func (idleBehindErrand) Name() string { return "train" }
func (idleBehindErrand) Active() bool { return false }

// TestMemberBehindLine holds what a join member's unparty logs of the time since it
// was last in range of its leader (#1720).
func TestMemberBehindLine(t *testing.T) {
	const near, far = int32(behindRange), int32(3000)
	s := func(n int) time.Time { return at(time.Duration(n) * time.Second) }
	for _, tt := range []struct {
		name string
		run  func(r *behindRig)
		want map[string]any // nil: no line
	}{
		{name: "in range", run: func(r *behindRig) { r.tick(far, t0); r.tick(near, s(10)) }},
		{name: "never in range", run: func(r *behindRig) {
			r.tick(far, t0)
			r.tick(far-100, s(10))
			r.tick(far+100, s(30))
		}, want: map[string]any{
			"leader": "Leader", "behind_for": "30s", "join_age": "30s", "was_in_range": false,
			"dist_join": 3000.0, "dist_min": 2900.0, "dist": 3100.0, "rules": "follow=30s", "stood_for": "30s", "leader_moves": 0.0, "walk_failed": "",
		}},
		{name: "fell behind after being in range", run: func(r *behindRig) {
			r.tick(far, t0)
			r.tick(near, s(60))
			r.tick(far, s(70))
			r.tick(far, s(90))
		}, want: map[string]any{"behind_for": "30s", "join_age": "1m30s", "was_in_range": true, "dist_join": 3000.0, "dist_min": 3000.0, "rules": "follow=30s"}},
		{name: "height counts", run: func(r *behindRig) {
			r.report(leadID, Point{Z: 2000}, t0)
			r.p.trackMember(t0)
			r.p.trackMember(s(1))
		}, want: map[string]any{"dist": 2000.0}},
		{name: "the age of the leader's report", run: func(r *behindRig) {
			r.tick(far, t0)
			r.p.trackMember(s(7))
		}, want: map[string]any{"leader_pos_age": "7s"}},
		{name: "each rule, and none", run: func(r *behindRig) {
			r.tick(far, t0)
			r.rule = "loot"
			r.tick(far, s(5))
			r.rule = ""
			r.tick(far, s(7))
		}, want: map[string]any{"rules": "loot=5s none=2s"}},
		{name: "a route under follow only", run: func(r *behindRig) {
			r.tick(far, t0)
			r.p.follow.slot.traveling = true
			r.tick(far, s(5))
			r.rule = "loot"
			r.tick(far, s(12))
		}, want: map[string]any{"route_for": "5s", "stuck_for": "0s"}},
		{name: "a stuck walk", run: func(r *behindRig) {
			r.tick(far, t0)
			r.p.follow.slot.traveling, r.p.follow.slot.stuck = true, true
			r.tick(far, s(5))
		}, want: map[string]any{"route_for": "0s", "stuck_for": "5s"}},
		{name: "moving is not standing", run: func(r *behindRig) {
			r.tick(far, t0)
			r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 100}}, s(5))
			r.tick(far, s(5))
			r.tick(far, s(8))
		}, want: map[string]any{"stood_for": "3s"}},
		{name: "dead from the decision that saw it", run: func(r *behindRig) {
			r.tick(far, t0)
			r.w.Apply(botclient.Die{ObjectID: selfID}, s(5))
			r.tick(far, s(5))
			r.tick(far, s(25))
		}, want: map[string]any{"dead_for": "20s", "stood_for": "5s"}},
		{name: "seated", run: func(r *behindRig) {
			r.w.Self.Sitting = true
			r.tick(far, t0)
			r.tick(far, s(9))
		}, want: map[string]any{"rest_for": "9s", "stood_for": "0s"}},
		{name: "attacked", run: func(r *behindRig) {
			hit := botclient.Attack{AttackerID: 0x20000001, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}
			r.w.Apply(botclient.NPCInfo{ObjectID: 0x20000001, Attackable: true}, t0)
			r.w.Apply(hit, t0)
			r.tick(far, t0)
			r.tick(far, s(4))
			r.tick(far, s(600))
			r.tick(far, s(700))
		}, want: map[string]any{"fight_for": "10m0s", "behind_for": "11m40s"}},
		{name: "attacking", run: func(r *behindRig) {
			var a botclient.Action
			a.SetKind(botclient.ActAttack)
			a.SetObject(0x20000001)
			r.cb.AttackSent(a, t0)
			r.tick(far, t0)
			r.tick(far, s(3))
		}, want: map[string]any{"fight_for": "3s"}},
		{name: "a rest under way, not seated yet", run: func(r *behindRig) {
			r.p.follow.d.Rest = &rest.Rest{}
			r.p.follow.d.Rest.Keep()
			r.tick(far, t0)
			r.tick(far, s(3))
		}, want: map[string]any{"rest_for": "3s"}},
		{name: "a walk that failed", run: func(r *behindRig) {
			w := walk.New(r.w, r.clock, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
			w.GoTo(Point{X: far}, followArrive, walk.Follow, t0)
			r.p.follow.d.Walker = w
			r.tick(far, t0)
			r.tick(far, s(3))
		}, want: map[string]any{"walk_failed": "unreachable: no nav"}},
		{name: "an errand", run: func(r *behindRig) {
			r.errands = []errand.Errand{nil, idleBehindErrand{}, fakeBehindErrand{}}
			r.tick(far, t0)
			r.errands = nil
			r.tick(far, s(6))
			r.tick(far, s(8))
		}, want: map[string]any{"errands": "shop=6s"}},
		{name: "out of the party window keeps the leader's place", run: func(r *behindRig) {
			r.tick(far, t0)
			r.w.Apply(botclient.PartySmallWindowDeleteAll{}, s(5))
			r.p.trackMember(s(5))
			r.p.trackMember(s(25))
		}, want: map[string]any{"dist": 3000.0, "unseated_for": "20s", "leader_pos_age": "25s"}},
		{name: "out of the window, in range of the kept place", run: func(r *behindRig) {
			r.tick(far, t0)
			r.w.Apply(botclient.PartySmallWindowDeleteAll{}, s(5))
			r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 2000}}, s(20))
			r.p.trackMember(s(20))
		}, want: map[string]any{"behind_for": "20s", "dist": 1000.0}},
		{name: "never seated", run: func(r *behindRig) {
			r.w.Apply(botclient.PartySmallWindowDeleteAll{}, t0)
			r.p.trackMember(t0)
			r.p.trackMember(s(25))
		}, want: map[string]any{"behind_for": "25s", "dist": -1.0, "dist_join": -1.0, "dist_min": -1.0, "unseated_for": "25s", "leader_pos_age": ""}},
		{name: "the leader's moves", run: func(r *behindRig) {
			r.tick(far, t0)
			r.tick(far+1500, s(5)) // not yet a move
			r.tick(far+1600, s(10))
			r.tick(far+1700, s(15))
			r.tick(far-400, s(20))
		}, want: map[string]any{"leader_moves": 2.0, "leader_moved": 3600.0}},
		{name: "a gatekeeper trip after its leader", run: func(r *behindRig) {
			r.tick(9000, t0)
			r.tr.BeginFollow(0, botclient.Destination{})
			r.tick(9000, s(5))
			r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 5000}}, s(9))
			r.tr.End(s(9), 0)
			r.tick(9000, s(10))
			r.tick(9000, s(11))
		}, want: map[string]any{"trips": 1.0, "trip_dists": "9000>4000"}},
		{name: "another join of the same leader starts anew", run: func(r *behindRig) {
			r.tick(far, t0)
			r.tick(far, s(60))
			r.p.Unparty()
			r.p.SetSlot(joinSlot("Leader"))
			r.tick(far, s(70))
			r.tick(far, s(75))
		}, want: map[string]any{"behind_for": "5s", "join_age": "5s"}},
		{name: "a leader's slot", run: func(r *behindRig) {
			r.tick(far, t0)
			r.tick(far, s(60))
			r.p.SetSlot(leadSlot("Leader"))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newBehindRig(t)
			tt.run(r)
			got := r.line()
			if (got == nil) != (tt.want == nil) {
				t.Fatalf("line %v, want %v", got, tt.want)
			}
			for k, want := range tt.want {
				if got[k] != want {
					t.Errorf("%s = %v, want %v (all: %v)", k, got[k], want, got)
				}
			}
		})
	}
}

// TestBehindBounds holds that the record keeps a fixed count of names and of trips.
func TestBehindBounds(t *testing.T) {
	var got tally
	for i := range behindNames + 2 {
		got.add("r"+strconv.Itoa(i), time.Second)
	}
	if s := got.String(); !strings.HasSuffix(s, "r7=1s other=2s") {
		t.Errorf("tally = %q", s)
	}
	r := newBehindRig(t)
	r.tick(9000, t0)
	for i := range behindTrips + 2 {
		r.tr.BeginFollow(0, botclient.Destination{})
		r.tick(9000, at(time.Duration(2*i+1)*time.Second))
		r.tr.End(t0, 0)
		r.tick(9000+int32(i), at(time.Duration(2*i+2)*time.Second))
	}
	line := r.line()
	if line["trips"] != 6.0 || line["trip_dists"] != "9000>9000 9000>9001 9000>9002 9000>9005" {
		t.Errorf("trips = %v, %q", line["trips"], line["trip_dists"])
	}
}

// BenchmarkTrackMember is the record's cost on a decision of a member behind its
// leader, on an errand: run with -benchmem.
func BenchmarkTrackMember(b *testing.B) {
	r := &behindRig{srig: memberRig(&testing.T{}, tripFee, true), rule: followRule}
	delete(r.w.Objects, leadID)
	r.p.follow.d.Decision = func() string { return r.rule }
	r.errands = []errand.Errand{fakeBehindErrand{}}
	r.p.follow.d.Errands = func() []errand.Errand { return r.errands }
	r.report(leadID, Point{X: 3000}, t0)
	now := t0
	b.ReportAllocs()
	for b.Loop() {
		now = now.Add(time.Millisecond)
		r.p.trackMember(now)
	}
}
