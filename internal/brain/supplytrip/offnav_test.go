package supplytrip

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// offNav is a point past the built navigation.
var offNav = Point{X: 4500, Y: 200000}

// TestTripPastAPlaceOffTheNavigation (#1720): with its town past Spots.MaxTravel and an
// end off the navigation the trip asks for a gatekeeper; with none to take it walks, and
// the walker's answer ends it: one give-up, no second trip within supplyTripGap.
func TestTripPastAPlaceOffTheNavigation(t *testing.T) {
	tests := []struct {
		name     string
		at, town Point
	}{
		{"the bot off the navigation", offNav, Point{X: 2000}},
		{"the town off the navigation", Point{X: 4500}, offNav},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gates := []gate{{npc: 30006, at: tc.town, dests: []dest{{index: 2, at: Point{X: travelDest}, price: 1000}}}}
			e := newEnv(t, 5000, tc.at, gates, splitNav(t), spotAt("s", 0, 0, 3, 6, 9))
			e.started(CauseRunOut)
			now := at(time.Minute)
			var a botclient.Action
			var ok bool
			for range 3 {
				if a, ok = e.s.Rule(now); !e.s.Active() {
					break
				}
				now = now.Add(time.Second)
			}
			if ok || a.Kind() != 0 || e.s.Active() || e.tr.Active() {
				t.Fatalf("Rule = %v %v, trip %v, gatekeeper trip %v: want the trip over with no send", a.Kind(), ok, e.s.Active(), e.tr.Active())
			}
			if n := bytes.Count(e.logs.Bytes(), []byte("errand: gave up")); n != 1 || !e.gaveUp(errand.StepWalk, errand.ReasonUnreachable) {
				t.Errorf("%d give-ups, want one at the walk, unreachable: %s", n, e.logs)
			}
			e.s.d.Hooks.FarmOver = func(time.Time) bool { return true }
			if got := e.s.due(now.Add(supplyTripGap - time.Second)); got != CauseNone {
				t.Errorf("due within the gap = %d, want none", got)
			}
		})
	}
}
