package trade

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The sale a side ends leaves the board, and the walks that kept a trade from settling (#1658).

const salePrice = int32(500)

// seller is a rig that sells its skin to the other bot, which claimed the post and stands ready
// at x.
func seller(t *testing.T, x int32) (*rig, *botclient.StoreRegistry, int) {
	t.Helper()
	r := newRig(t, botclient.Item{ObjectID: stackObj, TemplateID: skinID, Count: 1, Category: 4, SubCategory: 5})
	reg := board(r, x)
	id := reg.PostItemSale(selfID, skinID, 0, []int32{otherID}, salePrice, botclient.SaleRosterTTL, t0)
	h := r.tr.Hand()
	h.ID, h.Sale, h.Price, h.Sells = id, skinID, salePrice, true
	if !reg.ClaimHandover(id, otherID, 0, t0) || !reg.ReadyHandover(id, otherID, Point{X: x}, t0) {
		t.Fatal("no ready claim")
	}
	return r, reg, id
}

// ask has the seller send its one trade request at now.
func (r *rig) ask(now time.Time) {
	r.t.Helper()
	a, ok := r.tr.HandoverRule(now)
	if !ok || a.Kind() != botclient.ActTradeRequest {
		r.t.Fatalf("%v %v, want the request", a.Kind(), ok)
	}
	r.tr.Sent(a, now)
}

// other stands the other bot at p.
func (r *rig) other(p Point, now time.Time) {
	r.world.Apply(botclient.TeleportToLocation{ObjectID: otherID, Pos: p, Fast: true}, now)
}

func (r *rig) onBoard(id int, now time.Time) bool {
	_, ok := r.tr.boardHandover(id, now)
	return ok
}

// TestSaleEndTakesItOffTheBoard: each end of the seller's side takes its claimed sale off the board,
// which the claimer's next decision reads.
func TestSaleEndTakesItOffTheBoard(t *testing.T) {
	away := botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 50000}, Fast: true}
	tests := []struct {
		name string
		x    int32
		end  func(r *rig) time.Time
	}{
		{"request unanswered", 60, func(r *rig) time.Time {
			r.ask(t0)
			r.tr.HandoverRule(at(botclient.TradeRequestTimeout))
			return at(botclient.TradeRequestTimeout)
		}},
		{"request refused", 60, func(r *rig) time.Time {
			r.ask(t0)
			r.tr.Message(botclient.SystemMessage{ID: msgTradeDeclined}, t0)
			return t0
		}},
		{"trade unsettled", 60, func(r *rig) time.Time {
			r.ask(t0)
			r.world.Apply(botclient.TradeStart{PartnerID: otherID}, t0)
			r.tr.Done(botclient.SendTradeDone{}, t0)
			return t0
		}},
		{"another trade done while the request waits", 60, func(r *rig) time.Time {
			r.ask(t0)
			r.tr.Done(botclient.SendTradeDone{Success: true}, t0)
			return t0
		}},
		{"no way to the claimer", 60, func(r *rig) time.Time {
			r.other(Point{X: 30, Z: 300}, t0)
			r.tr.HandoverRule(t0)
			return t0
		}},
		{"item gone", 60, func(r *rig) time.Time {
			r.world.Apply(botclient.ItemList{}, t0)
			r.tr.HandoverRule(t0)
			return t0
		}},
		{"dropped for no buyer", 60, func(r *rig) time.Time {
			r.tr.DropHandover("no buyer")
			return t0
		}},
		{"died", 60, func(r *rig) time.Time {
			r.world.Self.Dead = true
			r.tr.HandoverTick(t0)
			return t0
		}},
		{"left town", 60, func(r *rig) time.Time {
			r.world.Apply(away, t0)
			r.tr.HandoverTick(t0)
			r.tr.HandoverTick(at(leftTownAfter))
			return at(leftTownAfter)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _, id := seller(t, tt.x)
			now := tt.end(r)
			if r.onBoard(id, now) {
				t.Fatalf("the sale is on the board, logs %q", r.logs)
			}
		})
	}
}

// TestSaleStaysOnTheBoard: a step out of town shorter than leftTownAfter, a death with the trade
// open and a drop while the request's trade is open leave the sale where it is.
func TestSaleStaysOnTheBoard(t *testing.T) {
	away := botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 50000}, Fast: true}
	home := botclient.TeleportToLocation{ObjectID: selfID, Fast: true}
	open := func(r *rig) {
		r.ask(t0)
		r.world.Apply(botclient.TradeStart{PartnerID: otherID}, t0)
	}
	tests := []struct {
		name string
		run  func(r *rig) time.Time
	}{
		{"a step out of town and back", func(r *rig) time.Time {
			r.world.Apply(away, t0)
			r.tr.HandoverTick(t0)
			r.world.Apply(home, t0)
			r.tr.HandoverTick(at(leftTownAfter - time.Second))
			r.world.Apply(away, t0)
			r.tr.HandoverTick(at(leftTownAfter + time.Second))
			return at(leftTownAfter + time.Second)
		}},
		{"dead with the trade open", func(r *rig) time.Time {
			open(r)
			r.world.Self.Dead = true
			r.tr.HandoverTick(t0)
			return t0
		}},
		{"dropped with the trade open", func(r *rig) time.Time {
			open(r)
			r.tr.DropHandover("no buyer")
			return t0
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _, id := seller(t, 60)
			now := tt.run(r)
			if !r.onBoard(id, now) || r.tr.Hand().ID != id {
				t.Fatalf("on board %v, own %d, want the sale %d kept", r.onBoard(id, now), r.tr.Hand().ID, id)
			}
		})
	}
}

// TestProjectHandoverStays: a project's hand-over is no sale: its failed request leaves the entry.
func TestProjectHandoverStays(t *testing.T) {
	r, reg := customer(t, 60)
	id := r.tr.Hand().ID
	reg.ClaimHandover(id, otherID, 0, t0)
	reg.ReadyHandover(id, otherID, Point{X: 60}, t0)
	r.ask(t0)
	r.tr.HandoverRule(at(botclient.TradeRequestTimeout))
	r.world.Self.Dead = true
	r.tr.HandoverTick(at(botclient.TradeRequestTimeout))
	if !r.onBoard(id, at(botclient.TradeRequestTimeout)) {
		t.Fatal("the project's hand-over left the board")
	}
}

// TestLateWindowCancels: a window the server opened for a request whose sale ended is cancelled, not
// traded as with any player; a later one with that player, or one after the request's own window
// ended, is an ordinary trade.
func TestLateWindowCancels(t *testing.T) {
	for _, tt := range []struct {
		name   string
		came   bool // the request's window came and ended with no trade
		opened time.Duration
		cancel bool
	}{
		{"the request's", false, botclient.TradeRequestTimeout + time.Second, true},
		{"a later one", false, lapseAfter, false},
		{"one after the request's ended", true, botclient.TradeRequestTimeout + time.Second, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _, _ := seller(t, 60)
			r.persona.Trade.Exempt = func(*botclient.World, int32) bool { return true } // an ordinary trade waits for the partner
			r.ask(t0)
			if tt.came {
				r.world.Apply(botclient.TradeStart{PartnerID: otherID}, t0)
				r.tr.Done(botclient.SendTradeDone{}, t0)
				r.world.Apply(botclient.SendTradeDone{}, t0)
			}
			r.tr.HandoverRule(at(botclient.TradeRequestTimeout))
			r.tr.HandoverRule(at(botclient.TradeRequestTimeout))
			if r.tr.Hand().ID != 0 {
				t.Fatal("the sale is not dropped")
			}
			r.world.Apply(botclient.TradeStart{PartnerID: otherID}, at(tt.opened))
			a, _ := r.tr.Rule(at(tt.opened))
			if got := a.Kind() == botclient.ActTradeCancel; got != tt.cancel {
				t.Fatalf("frame %v, cancel want %v", a.Kind(), tt.cancel)
			}
		})
	}
}

// TestSellerAsksAStandingClaimerInRange: a claimer on its way, or out of the trade's range, gets no
// request yet: the seller follows it, and asks once it stands within reach.
func TestSellerAsksAStandingClaimerInRange(t *testing.T) {
	tests := []struct {
		name  string
		stand func(r *rig)
		want  botclient.ActionKind
	}{
		{"out of range", func(r *rig) { r.other(Point{X: 130}, t0) }, botclient.ActMove},
		{"walking past", func(r *rig) {
			r.world.Apply(botclient.MoveToLocation{ObjectID: otherID, Origin: Point{X: 60}, Dest: Point{X: 800}}, t0)
		}, botclient.ActMove},
		{"walking, already beside it", func(r *rig) {
			r.other(Point{X: 30}, t0)
			r.world.Apply(botclient.MoveToLocation{ObjectID: otherID, Origin: Point{X: 30}, Dest: Point{X: 35}}, t0)
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _, id := seller(t, 60)
			tt.stand(r)
			a, ok := r.tr.HandoverRule(t0)
			if !ok || a.Kind() != tt.want {
				t.Fatalf("%v %v, want frame %v with the turn held", a.Kind(), ok, tt.want)
			}
			if !r.onBoard(id, t0) || r.tr.Hand().Failed {
				t.Fatal("the sale gave up")
			}
		})
	}
}

// claimer is a workshop that claimed the other bot's item sale and stands ready.
func claimer(t *testing.T) (*rig, *botclient.StoreRegistry, int) {
	t.Helper()
	r := newRig(t, potions())
	r.persona.Workshop.TownMax = 1
	reg := board(r, 60)
	h := r.tr.Hooks()
	h.WorkshopSessions = func() bool { return true }
	h.BuysItem = func(botclient.MarketHandover) bool { return true }
	id := reg.PostItemSale(otherID, skinID, 0, []int32{selfID}, salePrice, botclient.SaleRosterTTL, t0)
	if !r.tr.HandoverHolds(t0) || r.tr.Hand().ReadyAt != t0 {
		t.Fatalf("claim %+v, want it ready", r.tr.Hand())
	}
	return r, reg, id
}

// TestClaimerFreedBySeller: a claim its seller released, or whose seller left the board (the
// connection's end), is gone at the claimer's next decision.
func TestClaimerFreedBySeller(t *testing.T) {
	for _, tt := range []struct {
		name string
		end  func(reg *botclient.StoreRegistry, id int)
	}{
		{"released", func(reg *botclient.StoreRegistry, id int) { reg.ReleaseHandover(id, otherID) }},
		{"disconnected", func(reg *botclient.StoreRegistry, _ int) { reg.Leave(otherID) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, reg, id := claimer(t)
			tt.end(reg, id)
			if r.tr.ClaimLive(at(time.Second)) || r.tr.Hand().Claim != 0 {
				t.Fatalf("claim %d, want it forgotten", r.tr.Hand().Claim)
			}
		})
	}
}

// TestClaimKeptWhileItsTradeIsOpen: the board dropping the entry under an open window keeps the
// claim, which the trade's end settles.
func TestClaimKeptWhileItsTradeIsOpen(t *testing.T) {
	r, reg, id := claimer(t)
	r.world.Apply(botclient.TradeStart{PartnerID: otherID}, t0)
	reg.ReleaseHandover(id, otherID)
	if !r.tr.ClaimLive(at(time.Second)) || r.tr.Hand().Claim != id {
		t.Fatal("the claim is forgotten under its open window")
	}
	r.world.Apply(botclient.SendTradeDone{}, at(time.Second))
	if r.tr.ClaimLive(at(2 * time.Second)) {
		t.Fatal("the claim outlived its window")
	}
}

// TestClaimerGivesUpAHolderNotInSight: a customer sale's holder out of sight HandoverWait after the
// claimer stood ready costs the claim, which leaves the board; one in sight keeps it.
func TestClaimerGivesUpAHolderNotInSight(t *testing.T) {
	for _, tt := range []struct {
		name string
		gone bool
		at   time.Duration
		live bool
	}{
		{"not in sight, within the wait", true, botclient.HandoverWait - time.Second, true},
		{"not in sight past the wait", true, botclient.HandoverWait, false},
		{"in sight past the wait", false, botclient.HandoverWait, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _, id := claimer(t)
			if tt.gone {
				r.world.Apply(botclient.DeleteObject{ObjectID: otherID}, t0)
			}
			if got := r.tr.ClaimLive(at(tt.at)); got != tt.live || r.onBoard(id, at(tt.at)) != tt.live {
				t.Fatalf("live %v, on board %v, want %v", got, r.onBoard(id, at(tt.at)), tt.live)
			}
			if !tt.live && !r.gaveUp("claim", "timeout") {
				t.Errorf("logs %q, want the claim's give-up", r.logs)
			}
		})
	}
}

// TestClaimerStandsReadyOnlyStill: a workshop on its way stands ready once it stands still.
func TestClaimerStandsReadyOnlyStill(t *testing.T) {
	r, reg, id := crafter(t)
	r.world.Apply(botclient.MoveToLocation{ObjectID: selfID, Dest: Point{X: 100}}, t0)
	if !r.tr.HandoverHolds(t0) || !r.tr.Hand().ReadyAt.IsZero() {
		t.Fatalf("holds with ready %v, want the claim held and not ready", r.tr.Hand().ReadyAt)
	}
	if e, _ := r.tr.boardHandover(id, t0); e.State() != botclient.HandoverClaimed {
		t.Fatalf("board %v, want claimed", e.State())
	}
	if !r.tr.HandoverHolds(at(2*time.Second)) || r.tr.Hand().ReadyAt != at(2*time.Second) {
		t.Fatalf("ready %v, want it once it stands", r.tr.Hand().ReadyAt)
	}
	v, _ := reg.Snapshot(0, at(2*time.Second))
	if e := v.Handovers()[0]; e.State() != botclient.HandoverReady {
		t.Fatalf("board %v, want ready", e.State())
	}
}

// TestTimedOutTradeSaysWhy: a hand-over trade that runs out of time logs what it waited for.
func TestTimedOutTradeSaysWhy(t *testing.T) {
	r, _, _ := claimer(t)
	r.world.Apply(botclient.TradeStart{PartnerID: otherID}, t0)
	if a, _ := r.tr.Rule(at(r.persona.Trade.Timeout)); a.Kind() != botclient.ActTradeCancel {
		t.Fatalf("frame %v, want the cancel", a.Kind())
	}
	for _, want := range []string{`msg="hand-over trade timed out"`, "side=crafter", "own=0 other=0", "distance=60", "in_range=true", "partner_walking=false"} {
		if !strings.Contains(r.logs.String(), want) {
			t.Errorf("logs %q lack %q", r.logs, want)
		}
	}
}

// at is d after the rig's start.
func at(d time.Duration) time.Time { return t0.Add(d) }
