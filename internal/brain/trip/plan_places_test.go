package trip

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// churnRig is newPlanRig on a navigation whose cluster result LRU keeps
// nothing, as a fleet's churn leaves it: every Locate of an unpinned cluster
// computes. The gatekeeper stands in another cluster than the bot, its
// destinations in others again.
func churnRig(tb testing.TB) (*rig, *botclient.Nav) {
	tb.Helper()
	nv, err := buildTestNav(wallTerrain(), navWindow(0, 0, 3, 1), 0)
	if err != nil {
		tb.Fatal(err)
	}
	r := newRig(tb, 50000)
	r.nav = nv
	r.w.SetGround(nv.Engine)
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{}}, t0)
	g := roxxy()
	g.at = Point{X: 5000}
	// The datapack's points lie off the ground's height.
	g.dests[1].at.Z = 40
	r.cfg.Travel = mapOf(nil, g)
	r.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
	r.p.Spots.MaxTravel = 6000
	return r, nv
}

// TestTripSearchPlaces checks that a search locates the gatekeepers and their
// destinations through the place table (#1613): once a search has placed them,
// another computes no cluster for them, and answers the same label.
func TestTripSearchPlaces(t *testing.T) {
	tests := []struct {
		name string
		q    Query
		// places is the answers the second search reads from the place
		// table: the gatekeeper's and each destination's it looks at.
		places uint64
	}{
		{name: "to a landing", q: Query{Budget: 50000, Landing: func(l Label) bool { return l.Key.At.X == travelDest }}, places: 3},
		{name: "no way", q: Query{Budget: 50000, Landing: func(Label) bool { return false }}, places: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, nv := churnRig(t)
			tr := r.take()
			here := r.here()
			first, ok := tr.SearchPath(here, at(time.Second), tt.q)
			before := nv.Hier.Stats()
			second, again := tr.SearchPath(here, at(2*time.Second), tt.q)
			after := nv.Hier.Stats()
			if n := after.Computed - before.Computed; n != 0 {
				t.Errorf("the second search computed %d cluster results, want none", n)
			}
			if n := after.Places - before.Places; n != tt.places {
				t.Errorf("the second search read %d places, want %d", n, tt.places)
			}
			if ok != again || first.Key != second.Key || first.Cost != second.Cost || first.Price != second.Price ||
				first.Hops != second.Hops || first.Place.At != second.Place.At {
				t.Errorf("second search %+v %v, want %+v %v", second, again, first, ok)
			}
			// The place is on the ground as Locate places it.
			if ok {
				at, located := r.wk.Locate(first.Place.At)
				if !located || at.At != first.Place.At || !nv.Hier.SameSCC(at.M, first.Place.M) {
					t.Errorf("landing %v, Locate places it at %v", first.Place.At, at.At)
				}
			}
		})
	}
}

// BenchmarkTripSearch searches the same way again and again with the cluster
// result LRU keeping nothing (#1613).
func BenchmarkTripSearch(b *testing.B) {
	r, nv := churnRig(b)
	tr := r.take()
	here := r.here()
	q := Query{Budget: 50000, Landing: func(l Label) bool { return l.Key.At.X == travelDest }}
	start := nv.Hier.Stats().Computed
	b.ReportAllocs()
	for b.Loop() {
		if _, ok := tr.SearchPath(here, at(time.Second), q); !ok {
			b.Fatal("no way")
		}
	}
	b.ReportMetric(float64(nv.Hier.Stats().Computed-start)/float64(b.N), "computes/op")
}
