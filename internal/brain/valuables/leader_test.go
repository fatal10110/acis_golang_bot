package valuables

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestLeaderCalls (D71 row 32): with the panel orders off (Deps.LeaderCalls) a party leader other
// than the bot calls it away, as the store's called reads it; with them on the orders' Followed and
// Assisted alone say it, and the party is not read.
func TestLeaderCalls(t *testing.T) {
	tests := []struct {
		name        string
		leaderCalls bool
		leader      int32
		followed    int32
		want        bool
	}{
		{name: "a leader other than the bot", leaderCalls: true, leader: buyerID, want: true},
		{name: "the bot leads", leaderCalls: true, leader: selfID},
		{name: "no party", leaderCalls: true},
		{name: "the orders read: the party is not", leader: buyerID},
		{name: "the orders read: a follow is", followed: buyerID, want: true},
		{name: "no orders: a follow is not read", leaderCalls: true, followed: buyerID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.v.d.LeaderCalls = tt.leaderCalls
			r.world.Party.LeaderID, r.followed = tt.leader, tt.followed
			if got := r.v.Called(); got != tt.want {
				t.Errorf("Called = %v, want %v", got, tt.want)
			}
			if got := r.v.TradeReady(t0); got == tt.want {
				t.Errorf("TradeReady = %v with Called %v, want the opposite", got, tt.want)
			}
		})
	}
}

// TestLeaderCutsTheLook: a look under way is given up when the party leader calls the bot away
// with the panel orders off.
func TestLeaderCutsTheLook(t *testing.T) {
	r := newRig(t, item(swordObj, sword))
	r.keeperAt(300)
	r.v.d.LeaderCalls = true
	r.v.Sync(t0)
	if _, ok := r.v.Rule(t0); !ok || !r.wh.Running() || r.v.look.phase != lookRunning {
		t.Fatalf("the look did not start: running %v phase %d", r.wh.Running(), r.v.look.phase)
	}
	r.world.Party.LeaderID = buyerID
	if a, ok := r.v.Rule(t0.Add(time.Second)); ok || r.v.look.phase != lookIdle {
		t.Errorf("called by the leader: %v %v phase %d, want the look given up", a.Kind(), ok, r.v.look.phase)
	}
}

// TestLeaderCutsTheRound: a round whose deposit request went out is cut off when the party leader
// calls the bot away with the panel orders off: the turn is held for the answer, then let go.
func TestLeaderCutsTheRound(t *testing.T) {
	r := roundDepositRig(t, false)
	r.v.d.LeaderCalls = true
	now := r.atKeeper(t, r.stepRound, keeperID, t0)
	r.feed(page(keeperID, "DepositP", "WithdrawP"), now)
	a, ok := r.stepRound(now)
	wantKind(t, "the private deposit link", a, ok, botclient.ActBypass, keeperID)
	now = now.Add(time.Second)
	r.feed(botclient.WarehouseDepositList{Type: 1, Adena: 100000, Items: []botclient.WarehouseItem{{ObjectID: swordObj, TemplateID: sword, Count: 1}}}, now)
	a, ok = r.stepRound(now)
	wantKind(t, "the deposit request", a, ok, botclient.ActWarehouseDeposit, keeperID)
	r.world.Party.LeaderID = buyerID
	a, ok = r.stepRound(now)
	if !ok || a.Kind() == botclient.ActMove || r.v.round.phase != roundHold {
		t.Fatalf("called by the leader: %v %v phase %d, want the turn held, no move", a.Kind(), ok, r.v.round.phase)
	}
	if r.book.Round().Open() {
		t.Error("the round is still open after the cut-off")
	}
}
