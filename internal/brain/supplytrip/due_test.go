package supplytrip

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/zone"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	leaderID = int32(0x10000050)
	// farFromTown is where a join member stands: past StoreTownRadius of every
	// gatekeeper of townGates.
	farFromTown = int32(20000)
	// gather is the test persona's GatherRange.
	gather = 1000
)

// joinEnv is a join member of the bot party led by "Lead", standing out of town, its
// leader in sight gather/2 east of it, a Scroll of Escape in the bag when scroll,
// and the leader watch told of the party.
func joinEnv(t *testing.T, scroll bool) *env {
	t.Helper()
	e := newEnv(t, 0, Point{X: farFromTown}, townGates(), nil)
	e.p.Lead.GatherRange = gather
	e.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead"})
	if scroll {
		e.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000070, TemplateID: scrollOfEscape, Count: 1}}}, t0)
	}
	ev := botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{{ObjectID: leaderID, Name: "Lead", HP: 100, MaxHP: 100}}}
	e.w.Apply(ev, t0)
	e.d.Event(ev, t0)
	e.sees(Point{X: farFromTown + gather/2})
	return e
}

// sees puts the leader in sight at p.
func (e *env) sees(p Point) {
	e.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: p}, t0)
}

// leaderJumps is the leader's teleport away, with a loading screen, out of the bot's sight.
func (e *env) leaderJumps(now time.Time) {
	ev := botclient.TeleportToLocation{ObjectID: leaderID, Pos: Point{X: 90000}}
	e.w.Apply(ev, now)
	e.d.Event(ev, now)
}

// TestLeaderTeleported holds the join member's first trigger: its bot leader gone by
// a teleport, the member carrying a Scroll of Escape with nothing attacking it, not
// on the leader's gatekeeper trip, the leader not seen again and the member not yet
// landed.
func TestLeaderTeleported(t *testing.T) {
	tests := []struct {
		name   string
		scroll bool
		setup  func(e *env, now time.Time)
		want   bool
	}{
		{"gone, with a scroll", true, func(*env, time.Time) {}, true},
		{"gone, with no scroll", false, func(*env, time.Time) {}, false},
		{"gone, with an attacker", true, func(e *env, now time.Time) { e.w.HitBy(20, 5, now) }, false},
		{"seen again", true, func(e *env, now time.Time) {
			ev := botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: Point{X: 90000}}
			e.w.Apply(ev, now)
			e.d.Event(ev, now)
		}, false},
		{"the bot already landed home", true, func(e *env, now time.Time) {
			ev := botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: farFromTown}}
			e.w.Apply(ev, now)
			e.d.Event(ev, now)
		}, false},
		{"named otherwise by the slot", true, func(e *env, _ time.Time) {
			e.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Other"})
		}, false},
		{"on the leader's gatekeeper trip", true, func(e *env, _ time.Time) { e.tr.BeginFollow(0, e.cfg.Travel.Gate(0).Dests()[0]) }, false},
		{"a lead slot", true, func(e *env, _ time.Time) {
			e.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Lead"})
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := joinEnv(t, tc.scroll)
			now := t0.Add(time.Minute)
			e.leaderJumps(now)
			tc.setup(e, now)
			if got := e.s.leaderTeleported(now); got != tc.want {
				t.Errorf("leaderTeleported = %v, want %v", got, tc.want)
			}
			want := CauseNone
			if tc.want {
				want = CauseLeader
			}
			if got := e.s.due(now); got != want {
				t.Errorf("due = %d, want %d", got, want)
			}
		})
	}
	// No leader lost: nothing.
	e := joinEnv(t, true)
	if e.s.leaderTeleported(t0) {
		t.Error("a leader in sight is gone")
	}
}

// TestNearSlotLeader holds where a join member reads its triggers in place of a spot:
// within GatherRange of its leader, in sight or where last reported, and not in town
// or holding a spot.
func TestNearSlotLeader(t *testing.T) {
	report := func(e *env, p Point) {
		e.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: p}}}, t0)
	}
	west := func(d int32) Point { return Point{X: farFromTown - d} }
	tests := []struct {
		name  string
		setup func(e *env)
		want  bool
	}{
		{"in sight within the range", func(e *env) { e.sees(west(gather / 2)) }, true},
		{"in sight at the range", func(e *env) { e.sees(west(gather)) }, true},
		{"in sight past the range", func(e *env) { e.sees(west(gather + 1)) }, false},
		{"reported within the range", func(e *env) { e.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0); report(e, west(gather/2)) }, true},
		{"reported past the range", func(e *env) { e.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0); report(e, west(gather*3)) }, false},
		{"in sight past the range, reported near", func(e *env) { e.sees(west(gather * 3)); report(e, west(gather/2)) }, false},
		{"neither in sight nor reported", func(e *env) { e.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0) }, false},
		{"a lead slot", func(e *env) {
			e.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Lead"})
		}, false},
		{"leading the party", func(e *env) {
			e.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{{ObjectID: selfID, Name: "Bot"}, {ObjectID: leaderID, Name: "Lead"}}}, t0)
		}, false},
		{"in town", func(e *env) {
			e.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 2500}, Fast: true}, t0)
			e.sees(Point{X: 2600})
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := joinEnv(t, true)
			tc.setup(e)
			if got := e.s.nearSlotLeader(t0); got != tc.want {
				t.Errorf("nearSlotLeader = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestInTown holds the town test of a bot: the town zone holding its ground plan with
// a gatekeeper's town in it, else the circle of the town nearest it.
func TestInTown(t *testing.T) {
	box := func(x0, x1 int) datapack.Zone {
		f, err := zone.NewCuboid(x0, x1, -5000, 5000, -10000, 10000)
		if err != nil {
			t.Fatal(err)
		}
		z, err := datapack.NewZone(f)
		if err != nil {
			t.Fatal(err)
		}
		return z
	}
	tests := []struct {
		name  string
		at    Point
		zones []datapack.Zone
		want  bool
	}{
		{"the circle", Point{X: 2000 + botclient.StoreTownRadius}, nil, true},
		{"past the circle", Point{X: 2000 + botclient.StoreTownRadius + 1}, nil, false},
		{"the zone past the circle", Point{X: 2000 + botclient.StoreTownRadius + 500}, []datapack.Zone{box(0, 7000)}, true},
		{"a zone with no town in it, past the circle", Point{X: 2000 + botclient.StoreTownRadius + 500}, []datapack.Zone{box(4000, 7000)}, false},
		{"a zone with no town in it, in the circle", Point{X: 2000 + botclient.StoreTownRadius}, []datapack.Zone{box(4500, 7000)}, true},
		{"out of the zone", Point{X: 2000 + botclient.StoreTownRadius + 500}, []datapack.Zone{box(0, 5000)}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, 0, tc.at, townGates()[:1], nil)
			e.cfg.Travel = mapWithZones(tc.zones, townGates()[:1]...)
			if got := e.s.inTown(t0); got != tc.want {
				t.Errorf("inTown at %v = %v, want %v", tc.at, got, tc.want)
			}
		})
	}
}

// TestDue holds what due adds to the triggers: the stash read only while the
// warehouse's stash is open, the farming spell and the hunting spell over (in that
// order, after every trigger), the read every supplyCheck and the gap after a trip.
func TestDue(t *testing.T) {
	yes := func() bool { return true }
	over := func(time.Time) bool { return true }
	// A join member in the half-speed band: the stash trigger holds.
	band := func(e *env) {
		e.p.Supply.ReturnLoad = 40
		e.w.Self.MaxLoad, e.w.Self.Load = 1000, 700
	}
	tests := []struct {
		name  string
		hooks Hooks
		setup func(e *env)
		want  Cause
	}{
		{"no hook", Hooks{}, nil, CauseNone},
		{"the stash, no open hook", Hooks{Stash: yes}, band, CauseNone},
		{"the stash, closed", Hooks{Stash: yes, StashOpen: func(time.Time) bool { return false }}, band, CauseNone},
		{"the stash, open", Hooks{Stash: yes, StashOpen: over}, band, CauseStash},
		{"the stash, closed, the spell over", Hooks{Stash: yes, StashOpen: func(time.Time) bool { return false }, FarmOver: over}, band, CauseRotation},
		{"the farming spell over", Hooks{FarmOver: over}, nil, CauseRotation},
		{"the hunting spell over", Hooks{HuntOver: over}, nil, CauseWorkshop},
		{"both spells over", Hooks{FarmOver: over, HuntOver: over}, nil, CauseRotation},
		{"a trigger before a spell", Hooks{DemandFound: yes, FarmOver: over}, nil, CauseSale},
		{"the gap after a trip", Hooks{FarmOver: over}, func(e *env) { e.s.endedAt = t0.Add(-supplyTripGap + time.Second) }, CauseNone},
		{"past the gap", Hooks{FarmOver: over}, func(e *env) { e.s.endedAt = t0.Add(-supplyTripGap) }, CauseRotation},
		{"no travel map", Hooks{FarmOver: over}, func(e *env) { e.cfg.Travel = nil }, CauseNone},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := joinEnv(t, false)
			e.s.d.Hooks = tc.hooks
			if tc.setup != nil {
				tc.setup(e)
			}
			if got := e.s.due(t0); got != tc.want {
				t.Errorf("due = %d, want %d", got, tc.want)
			}
		})
	}
	e := joinEnv(t, false)
	e.s.d.Hooks.FarmOver = over
	if e.s.due(t0) != CauseRotation || e.s.due(t0.Add(supplyCheck-time.Second)) != CauseNone || e.s.due(t0.Add(supplyCheck)) != CauseRotation {
		t.Error("the triggers are not read once every supplyCheck")
	}
}

// TestRuleTellsTheSale holds the call Rule makes when a trip for CauseSale starts: the
// market is told once, and for no other cause.
func TestRuleTellsTheSale(t *testing.T) {
	tests := []struct {
		name  string
		hooks func(told *int) Hooks
		want  int
		cause Cause
	}{
		{"a sale", func(told *int) Hooks {
			return Hooks{DemandFound: func() bool { return true }, DemandTripped: func(time.Time) { *told++ }}
		}, 1, CauseSale},
		{"a customer's buy", func(told *int) Hooks {
			return Hooks{BuyCalled: func(time.Time) bool { return true }, DemandTripped: func(time.Time) { *told++ }}
		}, 0, CauseBuy},
		{"a spell over", func(told *int) Hooks {
			return Hooks{FarmOver: func(time.Time) bool { return true }, DemandTripped: func(time.Time) { *told++ }}
		}, 0, CauseRotation},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := joinEnv(t, false)
			var told int
			e.s.d.Hooks = tc.hooks(&told)
			e.s.Rule(t0)
			if told != tc.want {
				t.Errorf("the sale was told %d times, want %d", told, tc.want)
			}
			// The trip started (and ended at once here: no town it can walk to).
			if e.s.cause != tc.cause && e.s.endedAt.IsZero() {
				t.Errorf("cause %d, want %d", e.s.cause, tc.cause)
			}
		})
	}
}
