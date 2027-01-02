package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// leaderHP is the party window's row of the leader at hp.
func (r *srig) leaderHP(hp int32, now time.Time) {
	m := row(leadID, "Leader", 25)
	m.HP = hp
	r.w.Apply(botclient.PartySmallWindowUpdate{Member: m}, now)
}

// off fails the test unless p is off the rig's navigation.
func (r *srig) off(p Point) Point {
	r.t.Helper()
	if _, ok := r.wk.Locate(p); ok {
		r.t.Fatalf("%v is on the navigation", p)
	}
	return p
}

// TestTripPastAPlaceOffTheNavigation (#1720): beyond Spots.MaxTravel a leader or a
// member off the navigation is not on foot. The trip goes to the leader's town when a
// teleport lands there; with none the member walks on, and one off the navigation
// itself takes none, neither leaving its party.
func TestTripPastAPlaceOffTheNavigation(t *testing.T) {
	const y = 200000 // past the built navigation
	t.Run("the leader, a landed town", func(t *testing.T) {
		r := tripToBotRig(t, tripFee, 9500)
		r.report(leadID, r.off(Point{X: 9500, Y: y}), t0)
		r.p.TripToBotLeader(at(time.Second))
		if !r.tr.Follow() || r.left() {
			t.Fatalf("trip %v, left %v", r.tr.Follow(), r.left())
		}
	})
	// The walking reach once covered such a leader at any range: no trip costs no
	// member its party, and the search is spaced.
	t.Run("the leader, a landed town, short of the fare", func(t *testing.T) {
		r := tripToBotRig(t, tripFee-1, 9500)
		r.report(leadID, r.off(Point{X: 9500, Y: y}), t0)
		r.p.TripToBotLeader(at(time.Second))
		if r.tr.Active() || r.left() || r.p.away.held != holdLeaderOffNav {
			t.Fatalf("trip %v, left %v, held %q\n%s", r.tr.Active(), r.left(), holdNames[r.p.away.held], r.logs.String())
		}
		r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000060, TemplateID: adenaTpl, Count: tripFee}}}, t0)
		r.p.TripToBotLeader(at(townTripRetry))
		if r.tr.Active() {
			t.Fatal("searched again inside townTripRetry")
		}
		r.p.TripToBotLeader(at(time.Second + townTripRetry))
		if !r.tr.Follow() {
			t.Fatal("no search townTripRetry on")
		}
	})
	t.Run("the leader, no way back", func(t *testing.T) {
		r := tripToBotRig(t, tripFee+899, 9500)
		homeByTheFirstTown(r)
		r.report(leadID, r.off(Point{X: 9500, Y: y}), t0)
		r.p.TripToBotLeader(at(time.Second))
		if r.tr.Active() || r.left() || r.p.away.held != holdLeaderOffNav {
			t.Fatalf("trip %v, left %v, held %q\n%s", r.tr.Active(), r.left(), holdNames[r.p.away.held], r.logs.String())
		}
	})
	t.Run("the leader, an outbound town", func(t *testing.T) {
		r := shortRig(t, tripFee, outOnly(), mateTown, sendLeader, spotBy("home", sendTown))
		r.report(leadID, r.off(Point{X: sideTown.X, Y: y}), t0)
		r.p.TripToBotLeader(at(time.Second))
		if r.tr.Active() || r.left() || r.p.away.held != holdLeaderOffNav {
			t.Fatalf("trip %v, left %v, held %q\n%s", r.tr.Active(), r.left(), holdNames[r.p.away.held], r.logs.String())
		}
	})
	t.Run("the leader, near", func(t *testing.T) {
		r := tripToBotRig(t, tripFee, 1500)
		if !r.p.mateOnFoot(Point{}, r.off(Point{Y: -1000})) {
			t.Fatal("within reach, off the navigation, is not left to the walker")
		}
	})
	t.Run("the member", func(t *testing.T) {
		r := tripToBotRig(t, tripFee-1, 9500)
		r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: r.off(Point{Y: y})}, t0)
		for i := range 5 {
			r.p.TripToBotLeader(at(time.Duration(i) * time.Second))
		}
		if r.tr.Active() || r.left() || r.p.away.held != holdOffNav {
			t.Fatalf("trip %v, left %v, held %q", r.tr.Active(), r.left(), holdNames[r.p.away.held])
		}
	})
}

// TestTripKeepsTheLeadersPlaceOutOfThePlaceTable: the place table never evicts, so the
// walking reach of a leader is not asked of it.
func TestTripKeepsTheLeadersPlaceOutOfThePlaceTable(t *testing.T) {
	r := tripToBotRig(t, tripFee, 1500)
	r.report(leadID, Point{X: 1234, Y: 777}, t0)
	before := r.wk.Nav().Hier.Stats().PlaceCells
	r.p.TripToBotLeader(at(time.Second))
	if got := r.wk.Nav().Hier.Stats().PlaceCells; got != before {
		t.Fatalf("place cells %d, want %d", got, before)
	}
}

// TestTripToBotLeaderDead (#1720): a dead member plans no trip and stays in its party,
// whatever recall it had; raised or restarted it decides again.
func TestTripToBotLeaderDead(t *testing.T) {
	for _, adena := range []int32{tripFee, tripFee - 1} {
		r := tripToBotRig(t, adena, 9500)
		r.p.follow.recall = townRecall{due: true, asked: t0}
		r.w.Apply(botclient.Die{ObjectID: selfID}, t0)
		r.p.TripToBotLeader(at(time.Second))
		if r.tr.Active() || r.left() || r.p.away.held != holdDead || r.p.follow.recall != (townRecall{}) {
			t.Fatalf("adena %d dead: trip %v, left %v, recall %+v", adena, r.tr.Active(), r.left(), r.p.follow.recall)
		}
		r.w.Apply(botclient.Revive{ObjectID: selfID}, at(2*time.Second))
		r.p.TripToBotLeader(at(2 * time.Second))
		if r.tr.Follow() != (adena == tripFee) || r.left() != (adena < tripFee) {
			t.Fatalf("adena %d alive: trip %v, left %v", adena, r.tr.Follow(), r.left())
		}
	}
}

// TestTripWhileTheLeaderLiesDead (#1720): a member that would leave while its leader
// lies dead stays, searching again townTripRetry on; a trip it can pay goes on.
func TestTripWhileTheLeaderLiesDead(t *testing.T) {
	adena := func(r *srig, n int32) {
		r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000060, TemplateID: adenaTpl, Count: n}}}, t0)
	}
	t.Run("the fare carried", func(t *testing.T) {
		r := tripToBotRig(t, tripFee, 9500)
		r.leaderHP(0, t0)
		r.p.TripToBotLeader(at(time.Second))
		if !r.tr.Follow() {
			t.Fatal("no trip toward the leader lying dead")
		}
	})
	t.Run("short of the fare", func(t *testing.T) {
		r := tripToBotRig(t, tripFee-1, 9500)
		r.leaderHP(0, t0)
		r.p.TripToBotLeader(at(time.Second))
		if r.left() || r.p.away.held != holdLeaderDead {
			t.Fatalf("left %v, held %q", r.left(), holdNames[r.p.away.held])
		}
		adena(r, tripFee)
		r.p.TripToBotLeader(at(townTripRetry))
		if r.tr.Active() || r.p.away.held != holdLeaderDead {
			t.Fatalf("searched again inside townTripRetry: trip %v", r.tr.Active())
		}
		r.p.TripToBotLeader(at(time.Second + townTripRetry))
		if !r.tr.Follow() {
			t.Fatal("no search townTripRetry on")
		}
	})
	// The plan it drops is no trip of its own: a Travel.Gap above townTripRetry, as
	// shipped, holds neither the next search nor the one a new report allows.
	noWayBack := func(t *testing.T) *srig {
		r := tripToBotRig(t, tripFee+899, 9500)
		r.cfg.Persona.Travel.Gap = 5 * townTripRetry
		homeByTheFirstTown(r)
		r.leaderHP(0, t0)
		r.p.TripToBotLeader(at(time.Second))
		if r.left() || r.tr.Active() || r.p.away.held != holdLeaderDead {
			t.Fatalf("left %v, trip %v, held %q", r.left(), r.tr.Active(), holdNames[r.p.away.held])
		}
		adena(r, tripFee+900)
		return r
	}
	t.Run("no way back, searching again", func(t *testing.T) {
		r := noWayBack(t)
		r.p.TripToBotLeader(at(time.Second + townTripRetry))
		if !r.tr.Follow() {
			t.Fatalf("no search townTripRetry on, held %q", holdNames[r.p.away.held])
		}
	})
	t.Run("no way back, the leader stood up", func(t *testing.T) {
		r := noWayBack(t)
		r.leaderHP(100, at(2*time.Second))
		r.report(leadID, Point{X: 9500}, at(3*time.Second))
		r.p.TripToBotLeader(at(3 * time.Second))
		if !r.tr.Follow() {
			t.Fatalf("no trip on a new report, held %q", holdNames[r.p.away.held])
		}
	})
}

// TestTripAfterTheLeaderStoodUp (#1720): both lay dead and restarted seconds apart, so
// the report is still the corpse's: nothing is planned until the next one.
func TestTripAfterTheLeaderStoodUp(t *testing.T) {
	for _, adena := range []int32{tripFee, tripFee - 1} {
		r := tripToBotRig(t, adena, 9500)
		r.leaderHP(0, t0)
		r.w.Apply(botclient.Die{ObjectID: selfID}, t0)
		r.p.TripToBotLeader(at(time.Second))
		r.w.Apply(botclient.Revive{ObjectID: selfID}, at(2*time.Second))
		r.leaderHP(100, at(2*time.Second))
		r.p.TripToBotLeader(at(2 * time.Second))
		if r.tr.Active() || r.left() || r.p.away.held != holdStale {
			t.Fatalf("adena %d, the corpse's place: trip %v, left %v, held %q", adena, r.tr.Active(), r.left(), holdNames[r.p.away.held])
		}
		r.report(leadID, Point{X: 9500}, at(3*time.Second))
		r.p.TripToBotLeader(at(3 * time.Second))
		if r.tr.Follow() != (adena == tripFee) || r.left() != (adena < tripFee) {
			t.Fatalf("adena %d, reported anew: trip %v, left %v", adena, r.tr.Follow(), r.left())
		}
	}
}

// TestBehindHold (#1720): the line of a member left behind names the return of
// TripToBotLeader that held the trip longest while the leader was farther than
// Spots.MaxTravel, here 2000.
func TestBehindHold(t *testing.T) {
	const near, far = int32(1800), int32(3000)
	s := func(n int) time.Time { return at(time.Duration(n) * time.Second) }
	r := newBehindRig(t)
	step := func(x int32, now time.Time, held tripHold) {
		r.tick(x, now)
		r.p.away.held = held
	}
	step(far, t0, holdSameTown)
	step(far, s(10), holdGap)
	step(near, s(40), holdOnFoot) // from here within reach: not counted
	step(far, s(140), holdNone)   // a trip planned: no hold
	step(far, s(200), holdWalkOn)
	r.tick(far, s(205))
	line := r.line()
	if line["trip_held"] != "gap" || line["trip_held_for"] != "30s" {
		t.Errorf("trip_held = %v for %v, want gap for 30s (all: %v)", line["trip_held"], line["trip_held_for"], line)
	}

	// The decision stores its return.
	r = newBehindRig(t)
	r.report(leadID, Point{X: far}, t0)
	r.p.TripToBotLeader(t0)
	want := holdNames[r.p.away.held]
	r.p.TripToBotLeader(s(10))
	if line := r.line(); want == "" || line["trip_held"] != want || line["trip_held_for"] != "10s" {
		t.Errorf("trip_held = %v for %v, want %q for 10s", line["trip_held"], line["trip_held_for"], want)
	}
}
