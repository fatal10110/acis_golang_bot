package errand

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPlayerTurn holds ER5's turn guard: a trade open or a request out holds the turn, the
// request's expiry ends it unanswered, a partner out of sight is walked towards from the last
// place known, one in sight is walked to and asked once, and a walk that gave up is unreachable.
func TestPlayerTurn(t *testing.T) {
	const partner = int32(0x10000091)
	here := Point{}
	seen := func(x int32) botclient.Event {
		return botclient.CharInfo{ObjectID: partner, Name: "buyer", Pos: Point{X: x}, RunSpeed: 100, Running: true}
	}
	tests := []struct {
		name     string
		setup    func(r *rig)
		sent     time.Time
		last     Point
		want     Verdict
		wantKind botclient.ActionKind
	}{
		{name: "partner far in sight walks", setup: func(r *rig) { r.handle(t0, seen(900)) }, want: TurnHold, wantKind: botclient.ActMove},
		{name: "partner near is asked once", setup: func(r *rig) { r.handle(t0, seen(60)) }, want: TurnRequest, wantKind: botclient.ActTradeRequest},
		{name: "out of sight walks to the last place", last: Point{X: 900}, want: TurnHold, wantKind: botclient.ActMove},
		{name: "out of sight, at the last place, waits", last: here, want: TurnHold},
		{name: "a trade open holds", setup: func(r *rig) { r.handle(t0, seen(60), botclient.TradeStart{PartnerID: partner}) }, want: TurnHold},
		{name: "a request out holds", setup: func(r *rig) { r.handle(t0, seen(60)) }, sent: t0.Add(-RequestTimeout + time.Second), want: TurnHold},
		{name: "a request past its expiry is unanswered", setup: func(r *rig) { r.handle(t0, seen(60)) }, sent: t0.Add(-RequestTimeout), want: TurnUnanswered},
		{name: "no route is unreachable", setup: func(r *rig) { r.handle(t0, seen(6000000)) }, want: TurnUnreachable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, testNav(t), here, nil)
			if tt.setup != nil {
				tt.setup(r)
			}
			p := &Player{World: r.world, Walker: r.walker}
			r.walker.BeginDecision()
			a, v := p.Turn(partner, tt.last, tt.sent, t0)
			if v != tt.want || a.Kind() != tt.wantKind {
				t.Errorf("Turn = %v, %v, want %v, %v", a.Kind(), v, tt.wantKind, tt.want)
			}
			if v == TurnRequest && a.Object() != partner {
				t.Errorf("the request names %d", a.Object())
			}
		})
	}
}

// TestPlayerNil: a nil Player holds the turn with no action.
func TestPlayerNil(t *testing.T) {
	var p *Player
	if a, v := p.Turn(1, Point{}, time.Time{}, t0); a.Kind() != 0 || v != TurnHold {
		t.Errorf("Turn = %v, %v", a.Kind(), v)
	}
	if a, v := (&Player{}).Turn(1, Point{}, time.Time{}, t0); a.Kind() != 0 || v != TurnHold {
		t.Errorf("Turn of an empty Player = %v, %v", a.Kind(), v)
	}
}
