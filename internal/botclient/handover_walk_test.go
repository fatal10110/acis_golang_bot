package botclient

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestHandoverWalksToReadyCrafter checks the customer's way to a crafter
// that stood ready out of its sight (#921): a store place two regions
// from where the customer stands, which the server never shows it. The
// board keeps where the crafter stands ready (readyHandover); the customer
// walks there, holds once there while the crafter is still unseen (the
// claim's TTL bounds it), and sends the one trade request once the crafter
// is in sight next to it.
func TestHandoverWalksToReadyCrafter(t *testing.T) {
	stand := Point{X: 300, Y: 200}
	tests := []struct {
		name string
		// custAt is where the customer stands; seen whether it sees the
		// crafter.
		custAt Point
		seen   bool
		kind   actionKind
		want   []byte
	}{
		{name: "out of sight", custAt: Point{X: 5000}, kind: actMove},
		{name: "at the place, crafter unseen", custAt: stand},
		{name: "in sight", custAt: stand, seen: true, kind: actTradeRequest, want: botwire.EncodeTradeRequest(selfID)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := newSalePair(t, 3, saleListing)
			cust, ws := p.cust, p.ws
			hoDeliver(t, cust, t0, DeleteObject{ObjectID: selfID})

			now := at(time.Second)
			if _, ok := cust.ruleHandover(now); !ok || cust.hand.id == 0 {
				t.Fatalf("customer hand-over %+v, want posted and held", cust.hand)
			}
			now = at(2 * time.Second)
			if name, a := ws.decide(now); name != "store" || a.kind != actStoreQuit {
				t.Fatalf("workshop rule %q kind %v, want the store quit", name, a.kind)
			}
			ws.store = storeState{kind: storeSell, nextAt: now}
			ws.world.Self.move = stopAt(stand)
			ws.world.Self.StoreType, ws.world.Self.Sitting = 0, false
			now = at(3 * time.Second)
			ws.decide(now)
			v, _ := p.r.snapshot(0, now)
			if len(v.handovers) != 1 || v.handovers[0].state != handoverReady || v.handovers[0].at != stand {
				t.Fatalf("board %+v, want the hand-over ready at %v", v.handovers, stand)
			}

			cust.world.Self.move = stopAt(tc.custAt)
			if tc.seen {
				hoDeliver(t, cust, now, CharInfo{ObjectID: selfID, Name: "workshop", Pos: stand})
			}
			now = at(4 * time.Second)
			a, ok := cust.ruleHandover(now)
			// The walk's route plan may take a decision or more before its
			// first step goes out.
			for i := 0; tc.kind == actMove && ok && a.kind == 0 && i < 20; i++ {
				now = now.Add(100 * time.Millisecond)
				a, ok = cust.ruleHandover(now)
			}
			if !ok || a.kind != tc.kind {
				t.Fatalf("customer action %+v %v, want kind %v held (walk %v %v to %v, nav %v)", a, ok, tc.kind, cust.walk.status, cust.walk.reason, cust.walk.dest, cust.walk.nav != nil)
			}
			if tc.kind == actMove && cust.walk.dest != stand {
				t.Errorf("customer walks to %v, want the crafter's place %v", cust.walk.dest, stand)
			}
			if tc.want != nil && !reflect.DeepEqual(a.payload, tc.want) {
				t.Errorf("customer payload % x, want % x", a.payload, tc.want)
			}
		})
	}
}
