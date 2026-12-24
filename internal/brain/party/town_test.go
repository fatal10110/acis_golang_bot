package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// A compile-time check that the party is what errand's visitor asks for.
var _ errand.Party = (*Party)(nil)

// TestTownOfAndNoMap: the town is the travel map's town within the store radius; no
// travel map has none.
func TestTownOfAndNoMap(t *testing.T) {
	f := newFrig(t, frigOpts{travel: leashMap(t)})
	for _, tc := range []struct {
		at   Point
		want bool
	}{{townGK, true}, {Point{X: townGK.X + 100, Y: townGK.Y}, true}, {Point{X: townGK.X + 50000}, false}} {
		if got, ok := f.p.TownOf(tc.at); ok != tc.want || ok && got != townGK {
			t.Errorf("TownOf(%v) = %v %v, want %v", tc.at, got, ok, tc.want)
		}
	}
	if _, ok := newFrig(t, frigOpts{}).p.TownOf(townGK); ok {
		t.Error("a brain with no travel map has a town")
	}
}

// townLed is a member of a player's party standing at the gatekeeper of the town,
// its leader in sight 100 east of it.
func townLed(t testing.TB) *frig {
	t.Helper()
	f := newFrig(t, frigOpts{travel: leashMap(t)})
	f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: townGK, Fast: true}, t0)
	f.join(Point{X: townGK.X + 100, Y: townGK.Y})
	return f
}

// TestTownLeashAndSpawnWalk: a member of a player's party with its leader in its town
// is leashed to the town (the spawns it may walk to are the town's); with its leader
// elsewhere it is let go; in a bot party, or with no party, none.
func TestTownLeashAndSpawnWalk(t *testing.T) {
	far := Point{X: townGK.X + 50000, Y: townGK.Y}
	f := townLed(t)
	if got := f.p.TownLeash(t0); got != errand.LeashTown {
		t.Fatalf("leash with the leader in town = %v, want the town", got)
	}
	walk := f.p.SpawnWalk(t0)
	if !walk(Point{X: townGK.X + 500, Y: townGK.Y}) || walk(far) {
		t.Error("the spawns allowed are not the town's")
	}
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: far}, at(time.Second))
	if got := f.p.TownLeash(at(time.Second)); got != errand.LeashLeft {
		t.Errorf("leash with the leader out of town = %v, want left", got)
	}
	if f.p.SpawnWalk(at(time.Second))(Point{X: townGK.X + 500, Y: townGK.Y}) {
		t.Error("a spawn is allowed to a member whose leader left town")
	}
	// A bot party's member is no player's.
	f.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandJoin, Arg: "Lead"})
	if got := f.p.TownLeash(at(time.Second)); got != errand.LeashNone || !f.p.SpawnWalk(at(time.Second))(far) {
		t.Errorf("leash in a bot party = %v, want none and every spawn", got)
	}
	g := newFrig(t, frigOpts{travel: leashMap(t)})
	if g.p.TownLeash(t0) != errand.LeashNone || !g.p.SpawnWalk(t0)(far) {
		t.Error("a bot in no party is leashed")
	}
}

// TestTownTickDropsTheErrandsOfALeaderThatLeft: a member whose leader left its town
// finishes the step in flight, then drops every town errand, and the turn goes to
// rule "follow"; the Newbie Guide's visit (#1519) is ended at once, as its rule no
// longer runs (TestTownTickEndsAVisitBelowOfALeaderThatLeft); with its leader in town
// nothing is dropped.
func TestTownTickDropsTheErrandsOfALeaderThatLeft(t *testing.T) {
	far := Point{X: townGK.X + 50000, Y: townGK.Y}
	shop := &fakeErrand{name: "shop", active: true, town: true}
	bank := &fakeErrand{name: "warehouse", active: true, town: true}
	guide := &fakeVisit{fakeErrand{name: "newbie", active: true, town: true}}
	f := townLed(t)
	f.errands = []errand.Errand{shop, bank, guide}

	if f.p.TownTick(t0) {
		t.Error("ticked with its leader in town")
	}
	if shop.dropped+bank.dropped != 0 {
		t.Fatalf("dropped the town errands (%d, %d) with its leader in town", shop.dropped, bank.dropped)
	}
	if guide.dropped != 0 {
		t.Errorf("the Newbie Guide visit was dropped %d times with its leader in town, want it held (#1519)", guide.dropped)
	}
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: far}, at(time.Second))
	// A visit awaiting its answer is a step in flight.
	v := errand.NewVisit(30006, townGK)
	v.Await(at(30 * time.Second))
	shop.visits = []*errand.Visit{&v}
	if f.p.TownTick(at(2 * time.Second)) {
		t.Error("dropped the errands with a step in flight")
	}
	if shop.dropped != 0 {
		t.Fatal("the shop was dropped mid-step")
	}
	shop.visits = nil
	if !f.p.TownTick(at(3 * time.Second)) {
		t.Fatal("did not take the turn for its leader that left town")
	}
	if shop.dropped != 1 || bank.dropped != 1 || guide.dropped != 1 {
		t.Errorf("dropped shop %d, warehouse %d, guide %d, want each once", shop.dropped, bank.dropped, guide.dropped)
	}
}

// TestTownTickHoldsTheErrandTown: a member on an errand outside every town that
// started it in town keeps its leash to that town while the errand runs (#974).
func TestTownTickHoldsTheErrandTown(t *testing.T) {
	f := townLed(t)
	f.errands = []errand.Errand{&fakeErrand{name: "shop", active: true, town: true}}
	f.p.TownTick(t0)
	if !f.p.follow.town.errandHeld || f.p.follow.town.errand != townGK {
		t.Fatalf("the errand's town is not held: %+v", f.p.follow.town)
	}
	outside := Point{X: townGK.X + 8000, Y: townGK.Y}
	f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: outside, Fast: true}, at(time.Second))
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: Point{X: townGK.X + 100, Y: townGK.Y}}, at(time.Second))
	if got := f.p.TownLeash(at(time.Second)); got != errand.LeashTown {
		t.Errorf("leash outside the town on its errand = %v, want the town (#974)", got)
	}
	f.errands = nil
	f.p.TownTick(at(2 * time.Second))
	if f.p.follow.town.errandHeld {
		t.Error("the errand's town is held after it ended")
	}
}

// TestTownTickEndsItsOwnTrip: a bot that became a member of a player's party ends a
// gatekeeper trip of its own, and keeps its leader's.
func TestTownTickEndsItsOwnTrip(t *testing.T) {
	f := newFrig(t, frigOpts{travel: turekMap(), trip: true})
	f.join(Point{X: home.X + 100, Y: home.Y})
	f.trip.Begin(0, trip.Destination{})
	f.p.TownTick(t0)
	if f.trip.Active() {
		t.Error("kept its own gatekeeper trip as a player's member")
	}
	f.trip.BeginFollow(0, trip.Destination{})
	f.p.TownTick(at(time.Second))
	if !f.trip.Active() {
		t.Error("ended its leader's trip")
	}
}

// recallRig is a member of a player's party at the Turek spot (out of town, nearest
// Gludin, its restart town Gludio) whose leader teleported to land at 10 s; the bot
// carries a Scroll of Escape when scroll is set.
func recallRig(t testing.TB, scroll bool, land Point) *frig {
	t.Helper()
	f := newFrig(t, frigOpts{travel: turekMap(), trip: true})
	f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: turek, Fast: true}, t0)
	f.join(Point{X: turek.X + 100, Y: turek.Y})
	if scroll {
		f.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: scrollObj, TemplateID: scrollOfEscape, Count: 2}}}, t0)
	}
	f.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: land}, at(10*time.Second))
	f.feed(botclient.DeleteObject{ObjectID: leaderID}, at(10*time.Second))
	if v := f.death.Watch(); !v.Teleported || v.Landing != land {
		t.Fatalf("watch = %+v, want the leader's teleport to %v", v, land)
	}
	return f
}

// TestChaseRecallToItsOwnEscapeTown (#1225): on the Turek spot, nearest Gludin and
// restart town Gludio, the member recalls after a leader that landed in Gludio, by
// scroll else /unstuck, and after one that landed in Gludin by /unstuck only: the
// scroll is a RECALL skill landing at the member's own restart town, so it is not
// read; /unstuck, the way with no scroll, takes the member to that town, whence
// TownTick plans the gatekeeper trip to the leader's.
func TestChaseRecallToItsOwnEscapeTown(t *testing.T) {
	tests := []struct {
		name         string
		scroll       bool
		land         Point
		wantScroll   bool
		wantRecalled bool
	}{
		{"a scroll, the leader lands in the restart town", true, gludioGK, true, true},
		{"a scroll, the leader lands in the nearest town", true, gludinGK, false, true},
		{"no scroll, the leader lands in the restart town", false, gludioGK, false, true},
		{"no scroll, the leader lands in the nearest town", false, gludinGK, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := recallRig(t, tc.scroll, tc.land)
			if scroll, ok := f.p.ChaseRecall(at(11 * time.Second)); scroll || ok {
				t.Errorf("recalled %v %v before leaderRecallDelay", scroll, ok)
			}
			scroll, ok := f.p.ChaseRecall(at(10*time.Second + leaderRecallDelay))
			if scroll != tc.wantScroll || ok != tc.wantRecalled {
				t.Errorf("ChaseRecall = scroll %v ok %v, want scroll %v ok %v", scroll, ok, tc.wantScroll, tc.wantRecalled)
			}
		})
	}
}

// TestChaseRecallStops: the recall ends with the leader seen again or back in town,
// the bot's own landing, a short fee, the server's refusal of /unstuck (no scroll),
// an attacker (the scroll is not read, /unstuck is) and a leader's trip; with no trip
// feature the escape town is the nearest, as the trip's own fallback.
func TestChaseRecallStops(t *testing.T) {
	after := at(10*time.Second + leaderRecallDelay)
	t.Run("seen again", func(t *testing.T) {
		f := recallRig(t, true, gludioGK)
		f.feed(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: turek}, after)
		if scroll, ok := f.p.ChaseRecall(after); scroll || ok {
			t.Error("recalled after a leader in sight")
		}
	})
	t.Run("landed", func(t *testing.T) {
		f := recallRig(t, true, gludioGK)
		f.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludioSpawn}, after)
		if scroll, ok := f.p.ChaseRecall(after); scroll || ok {
			t.Error("recalled after the bot landed")
		}
	})
	t.Run("in town", func(t *testing.T) {
		f := recallRig(t, true, gludioGK)
		f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludinGK, Fast: true}, after)
		if scroll, ok := f.p.ChaseRecall(after); scroll || ok {
			t.Error("recalled from a town")
		}
	})
	t.Run("broke", func(t *testing.T) {
		f := recallRig(t, true, gludioGK)
		f.death.MarkBroke()
		if scroll, ok := f.p.ChaseRecall(after); scroll || ok {
			t.Error("recalled short of its leader's fee")
		}
	})
	t.Run("refused", func(t *testing.T) {
		f := recallRig(t, false, gludioGK)
		if _, ok := f.p.ChaseRecall(after); !ok {
			t.Fatal("no /unstuck before the refusal")
		}
		f.death.EscapeSent(Action{}, after)
		f.feed(botclient.SystemMessage{ID: 1043}, after)
		if scroll, ok := f.p.ChaseRecall(after.Add(time.Second)); scroll || ok {
			t.Error("asked /unstuck again after the server refused it")
		}
	})
	t.Run("attacked", func(t *testing.T) {
		f := recallRig(t, true, gludioGK)
		f.w.Apply(botclient.NPCInfo{ObjectID: mobID, NPCID: mobNPC, Attackable: true, Pos: Point{X: turek.X + 50, Y: turek.Y}}, after)
		f.w.Apply(botclient.Attack{AttackerID: mobID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}, after)
		if scroll, ok := f.p.ChaseRecall(after); scroll || !ok {
			t.Errorf("attacked: scroll %v ok %v, want /unstuck", scroll, ok)
		}
	})
	t.Run("on its leader's trip", func(t *testing.T) {
		f := recallRig(t, true, gludioGK)
		f.trip.BeginFollow(0, trip.Destination{})
		if scroll, ok := f.p.ChaseRecall(after); scroll || ok {
			t.Error("recalled on its leader's gatekeeper trip")
		}
	})
	t.Run("no trip feature: the nearest town", func(t *testing.T) {
		f := recallRig(t, true, gludinGK)
		f.p.trip = nil
		scroll, ok := f.p.ChaseRecall(after)
		if !scroll || !ok {
			t.Errorf("with no trip: scroll %v ok %v, want the nearest town (Gludin) the escape town", scroll, ok)
		}
	})
}

// TestRecallAfterLeaderReadsTheScrollOnce: the member stands up, waits out a cast and
// the stand-up's settle, reads the scroll once, and holds while it casts and escapeRetry
// after.
func TestRecallAfterLeaderReadsTheScrollOnce(t *testing.T) {
	f := recallRig(t, true, gludioGK)
	now := at(10*time.Second + leaderRecallDelay)
	f.w.Self.Sitting = true
	if a := f.p.RecallAfterLeader(now); a.Kind() != botclient.ActSitStand {
		t.Fatalf("sitting: %v, want the stand-up", a.Kind())
	}
	f.w.Self.Sitting = false
	stood := now
	f.p.follow.d.StoodAt = func() time.Time { return stood }
	if a := f.p.RecallAfterLeader(now.Add(time.Second)); a.Kind() != 0 {
		t.Fatalf("within the stand-up's settle: %v, want to wait", a.Kind())
	}
	read := now.Add(storeStandSettle)
	a := f.p.RecallAfterLeader(read)
	if a.Kind() != botclient.ActUseItem || a.Item() != scrollOfEscape {
		t.Fatalf("after the settle: %v item %d, want the scroll", a.Kind(), a.Item())
	}
	f.death.ScrollSent(a, read)
	if f.p.RecallAfterLeader(read.Add(time.Second)).Kind() != 0 || f.p.RecallAfterLeader(read.Add(escapeRetry-time.Second)).Kind() != 0 {
		t.Error("read the scroll again within escapeRetry")
	}
	if a := f.p.RecallAfterLeader(read.Add(escapeRetry + time.Second)); a.Kind() != botclient.ActUseItem {
		t.Errorf("no teleport came: %v, want the scroll again", a.Kind())
	}
}

// TestLeaderReported: a member whose leader teleported knows where it is once a
// PartyMemberPosition came after the loss, unless it is short of the fee.
func TestLeaderReported(t *testing.T) {
	f := recallRig(t, true, gludioGK)
	if f.p.LeaderReported() {
		t.Fatal("reported with no report since the loss")
	}
	f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: gludioGK}}}, at(20*time.Second))
	if !f.p.LeaderReported() {
		t.Fatal("not reported after a PartyMemberPosition since the loss")
	}
	f.death.MarkBroke()
	if f.p.LeaderReported() {
		t.Error("reported while short of the fee")
	}
}
