package party

import (
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

var (
	splitOnce   sync.Once
	splitShared *botclient.Nav
	splitErr    error
)

// splitNav is the navigation of open ground cut in two by a wall at the cells 512 to
// 515 (X about 8200): each half is one SCC, the two are not, so a town on the far
// side is out of walking reach whatever the straight line. Built once.
func splitNav(tb testing.TB) *botclient.Nav {
	tb.Helper()
	splitOnce.Do(func() {
		t := (&geotest.Terrain{}).Raise(512, 0, 515, block.RegionBlocksY*block.CellsY-1, geotest.Wall)
		splitShared, splitErr = buildTestNav(t, navWindow(0, 0, 3, 1))
	})
	if splitErr != nil {
		tb.Fatal(splitErr)
	}
	return splitShared
}

// farGK is the second town of towns, across the wall.
var farGK = Point{X: 12000, Y: 2000}

// tripRig is a member of a player's party in the town at townGK, carrying adena, its
// leader reported by a PartyMemberPosition in the town across the wall (out of its
// sight and walking reach) at 1 s, and a town errand of its own under way.
func tripRig(t testing.TB, adena int32) (*frig, *fakeErrand) {
	t.Helper()
	f := newFrig(t, frigOpts{travel: townMap([]Point{townGK, farGK}, false), nav: true, split: true, trip: true})
	f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: townGK, Fast: true}, t0)
	f.join(Point{X: townGK.X + 100, Y: townGK.Y})
	f.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000001, TemplateID: 57, Count: adena}}}, t0)
	shop := &fakeErrand{name: "shop", active: true, town: true}
	f.errands = []errand.Errand{shop}
	f.feed(botclient.DeleteObject{ObjectID: leaderID}, at(time.Second))
	f.feed(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: Point{X: farGK.X + 30, Y: farGK.Y}}}}, at(time.Second))
	return f, shop
}

// TestTownTickTakesAGatekeeperToItsLeadersTown (#941, rule 3): a member whose leader
// is reported in another town out of its walking reach plans the gatekeeper trip
// there, as its leader's (PartyTrip), and drops its town errands; with the fare
// short it plans none and waits townTripRetry.
func TestTownTickTakesAGatekeeperToItsLeadersTown(t *testing.T) {
	f, shop := tripRig(t, 5000)
	if !f.p.TownTick(at(2 * time.Second)) {
		t.Fatal("did not take the turn for its leader that left town")
	}
	if !f.p.PartyTrip() || !f.trip.Active() || !f.trip.Follow() {
		t.Fatalf("trip active %v follow %v, want its leader's gatekeeper trip", f.trip.Active(), f.trip.Follow())
	}
	if shop.dropped != 1 {
		t.Errorf("the shop errand was dropped %d times, want once", shop.dropped)
	}

	// Short of the fare it plans none: no trip, the errands dropped all the same.
	f, shop = tripRig(t, 5)
	if !f.p.TownTick(at(2*time.Second)) || f.trip.Active() || f.p.PartyTrip() {
		t.Fatalf("short of the fare: trip active %v, want none", f.trip.Active())
	}
	if shop.dropped != 1 {
		t.Errorf("the shop errand was dropped %d times, want once", shop.dropped)
	}
}

// TestTownTickPlansTheTripAgainAfterTownTripRetry: the member that found no trip to
// its leader's town plans none again before townTripRetry, then plans one once the
// fare is carried.
func TestTownTickPlansTheTripAgainAfterTownTripRetry(t *testing.T) {
	f, _ := tripRig(t, 5)
	start := at(2 * time.Second)
	f.p.TownTick(start)
	if got := f.p.follow.town.leaderTownAt; !got.Equal(start.Add(townTripRetry)) {
		t.Fatalf("next plan at %v, want now+%v", got.Sub(start), townTripRetry)
	}
	f.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000001, TemplateID: 57, Count: 5000}}}, start)
	for d := 5 * time.Second; d < townTripRetry; d += 5 * time.Second {
		if f.p.TownTick(start.Add(d)); f.trip.Active() {
			t.Fatalf("at +%v: a trip planned within townTripRetry", d)
		}
	}
	f.p.TownTick(start.Add(townTripRetry))
	if !f.p.PartyTrip() {
		t.Fatal("no trip planned past townTripRetry")
	}
}

// TestTownTickWalksToATownInReach: a leader reported in another town the member can
// walk to (one half of the ground, within reach) plans no trip: rule "follow" walks.
func TestTownTickWalksToATownInReach(t *testing.T) {
	f, _ := tripRig(t, 5000)
	near := Point{X: townGK.X + 1500, Y: townGK.Y}
	f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: near}}}, at(2*time.Second))
	f.p.follow.town.leaderTownAt = time.Time{}
	f.p.tripToLeaderTown(at(3 * time.Second))
	if f.trip.Active() {
		t.Error("planned a gatekeeper trip to a town it walks to")
	}
}
