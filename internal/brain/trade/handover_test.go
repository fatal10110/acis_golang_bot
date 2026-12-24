package trade

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// msgTradeDeclined is the system message of a declined trade request (S1 declined).
const msgTradeDeclined = 119

func scroll() botclient.Item {
	return botclient.Item{ObjectID: scrollObj, TemplateID: scrollID, Count: 1, Category: 4, SubCategory: 5}
}

// board is a market board with one town at the origin, the other bot in sight at x.
func board(r *rig, x int32) *botclient.StoreRegistry {
	reg := botclient.NewStoreRegistry([]Point{{}}, r.cfg.Travel, 5, 50)
	r.cfg.Market = reg
	r.world.Apply(botclient.CharInfo{ObjectID: otherID, Name: "other", Pos: Point{X: x}, RunSpeed: 100, Running: true}, t0)
	return reg
}

// customer is a rig that plays a recipe project: it posts the hand-over of the open one, which
// names the other bot as the crafter.
func customer(t *testing.T, x int32) (*rig, *botclient.StoreRegistry) {
	r := newRig(t, scroll())
	reg := board(r, x)
	h := r.tr.Hooks()
	h.ProjectsOn = func() bool { return true }
	h.ProjectRecipe = func() int32 { return recipeID }
	h.ProjectScroll = func() int32 { return scrollID }
	r.tr.Hand().ID = reg.PostHandover(selfID, recipeID, 0, []int32{otherID}, 0, t0)
	return r, reg
}

func (r *rig) gaveUp(step, reason string) bool {
	return strings.Contains(r.logs.String(), "errand: gave up") && strings.Contains(r.logs.String(), "step="+step) &&
		strings.Contains(r.logs.String(), "reason="+reason)
}

// TestCustomerWalksAndAsks: a hand-over posted waits, one claimed waits, one ready walks to the
// crafter (out of sight, to where it stands ready), sends one request within reach, and gives up
// when no trade comes.
func TestCustomerWalksAndAsks(t *testing.T) {
	r, reg := customer(t, 500)
	id := r.tr.Hand().ID
	if a, ok := r.tr.HandoverRule(t0); !ok || a.Kind() != 0 {
		t.Fatalf("posted: %v %v, want a hold with no frame", a.Kind(), ok)
	}
	reg.ClaimHandover(id, otherID, 0, t0)
	if a, ok := r.tr.HandoverRule(t0); !ok || a.Kind() != 0 {
		t.Fatalf("claimed: %v %v, want a hold with no frame", a.Kind(), ok)
	}
	reg.ReadyHandover(id, otherID, Point{X: 500}, t0)
	if a, ok := r.tr.HandoverRule(t0); !ok || a.Kind() != botclient.ActMove {
		t.Fatalf("ready, crafter far: %v %v, want a walk", a.Kind(), ok)
	}
	r.world.Apply(botclient.CharInfo{ObjectID: otherID, Name: "other", Pos: Point{X: 60}, RunSpeed: 100, Running: true}, t0)
	a, ok := r.tr.HandoverRule(t0)
	if !ok || a.Kind() != botclient.ActTradeRequest || a.Object() != otherID {
		t.Fatalf("crafter near: %v %v, want its one request", a.Kind(), ok)
	}
	r.tr.Sent(a, t0)
	if r.tr.Hand().Sent != t0 {
		t.Fatalf("the request's time is %v", r.tr.Hand().Sent)
	}
	if a, ok := r.tr.HandoverRule(t0.Add(botclient.TradeRequestTimeout - time.Second)); !ok || a.Kind() != 0 {
		t.Errorf("request out: %v %v, want a hold", a.Kind(), ok)
	}
	if _, ok := r.tr.HandoverRule(t0.Add(botclient.TradeRequestTimeout)); ok || !r.tr.Hand().Failed || !r.gaveUp("request", "unanswered") {
		t.Errorf("past the expiry: failed %v, logs %q, want the give-up", r.tr.Hand().Failed, r.logs)
	}
	if _, ok := r.tr.HandoverRule(t0.Add(time.Minute)); ok {
		t.Error("a failed hand-over holds the turn")
	}
}

// TestCustomerGivesUp: a crafter no walk reaches, a refusal of the request, an unsettled trade
// and a board entry dropped with no trade each end the hand-over with their own record.
func TestCustomerGivesUp(t *testing.T) {
	ready := func(r *rig, reg *botclient.StoreRegistry) {
		id := r.tr.Hand().ID
		reg.ClaimHandover(id, otherID, 0, t0)
		reg.ReadyHandover(id, otherID, Point{X: 60}, t0)
	}
	tests := []struct {
		name         string
		run          func(r *rig, reg *botclient.StoreRegistry)
		step, reason string
	}{
		{"refused", func(r *rig, reg *botclient.StoreRegistry) {
			ready(r, reg)
			a, _ := r.tr.HandoverRule(t0)
			r.tr.Sent(a, t0)
			r.tr.Message(botclient.SystemMessage{ID: msgTradeDeclined}, t0)
		}, "request", "refused"},
		{"other messages leave it", func(r *rig, reg *botclient.StoreRegistry) {
			ready(r, reg)
			a, _ := r.tr.HandoverRule(t0)
			r.tr.Sent(a, t0)
			r.tr.Message(botclient.SystemMessage{ID: 1}, t0)
			if r.tr.Hand().Failed {
				t.Error("an unrelated message failed the hand-over")
			}
		}, "", ""},
		{"unsettled", func(r *rig, reg *botclient.StoreRegistry) {
			ready(r, reg)
			a, _ := r.tr.HandoverRule(t0)
			r.tr.Sent(a, t0)
			r.world.Apply(botclient.TradeStart{PartnerID: otherID, Items: []TradeItem{rowOf(scroll())}}, t0)
			r.tr.Done(botclient.SendTradeDone{Success: false}, t0)
		}, "request", "unsettled"},
		{"dropped off the board", func(r *rig, reg *botclient.StoreRegistry) {
			r.tr.HandoverRule(t0.Add(time.Hour))
		}, "post", "timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := customer(t, 60)
			tt.run(r, reg)
			if tt.step != "" && !r.gaveUp(tt.step, tt.reason) {
				t.Errorf("no give-up %s/%s in %q", tt.step, tt.reason, r.logs)
			}
			if tt.step == "" && strings.Contains(r.logs.String(), "gave up") {
				t.Errorf("a give-up recorded: %q", r.logs)
			}
		})
	}
}

// TestCustomerTrade: the customer adds its one scroll, takes nothing, confirms after the crafter
// did, and a settled trade marks the board done and keeps the project's scroll gone.
func TestCustomerTrade(t *testing.T) {
	r, reg := customer(t, 60)
	id := r.tr.Hand().ID
	reg.ClaimHandover(id, otherID, 0, t0)
	reg.ReadyHandover(id, otherID, Point{X: 60}, t0)
	a, _ := r.tr.HandoverRule(t0)
	r.send2(a, t0)
	r.world.Apply(botclient.TradeStart{PartnerID: otherID, Items: []TradeItem{rowOf(scroll())}}, t0)
	if a, ok := r.tr.Rule(t0); !ok || a.Kind() != botclient.ActTradeAdd {
		t.Fatalf("trade open: %v %v, want the scroll's add", a.Kind(), ok)
	}
	r.tr.Sent(botclient.AddTradeItemAction(rowOf(scroll())), t0)
	r.world.Apply(botclient.TradeOwnAdd{Item: TradeItem{ObjectID: scrollObj, TemplateID: scrollID, Count: 1}}, t0)
	if a, _ := r.tr.Rule(t0); a.Kind() != 0 {
		t.Errorf("before the crafter confirms: %v", a.Kind())
	}
	r.world.Apply(botclient.TradePressOtherOk{}, t0)
	if a, _ := r.tr.Rule(t0); a.Kind() != botclient.ActTradeConfirm {
		t.Errorf("after the crafter confirms: %v, want the confirm", a.Kind())
	}
	r.tr.Done(botclient.SendTradeDone{Success: true}, t0)
	if r.tr.Hand().Handed != recipeID || !r.tr.HandoverHanded() {
		t.Errorf("handed %d, want the recipe's scroll gone", r.tr.Hand().Handed)
	}
	if e, ok := r.tr.boardHandover(id, t0); !ok || e.State() != botclient.HandoverDone {
		t.Errorf("board entry %v %v, want done", e.State(), ok)
	}
}

func (r *rig) send2(a Action, now time.Time) { r.tr.Sent(a, now) }

// TestCustomerCancels: a customer that adds a second row, takes an item or is offered a trade
// out of time cancels it.
func TestCustomerCancels(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig)
	}{
		{"takes an item", func(r *rig) { r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(5)}, t0) }},
		{"the crafter locked before the add", func(r *rig) { r.world.Apply(botclient.TradePressOtherOk{}, t0) }},
		{"in combat", func(r *rig) { r.world.Self.InCombat = true }},
		{"no scroll to add", func(r *rig) { r.world.Trade.Offerable = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := customer(t, 60)
			id := r.tr.Hand().ID
			reg.ClaimHandover(id, otherID, 0, t0)
			reg.ReadyHandover(id, otherID, Point{X: 60}, t0)
			a, _ := r.tr.HandoverRule(t0)
			r.tr.Sent(a, t0)
			r.world.Apply(botclient.TradeStart{PartnerID: otherID, Items: []TradeItem{rowOf(scroll())}}, t0)
			tt.edit(r)
			if a, _ := r.tr.Rule(t0); a.Kind() != botclient.ActTradeCancel {
				t.Errorf("got %v, want the cancel", a.Kind())
			}
		})
	}
}

// TestPostResetOutOfTown: the visit's post is armed by an arrival and lost outside a board town.
func TestPostResetOutOfTown(t *testing.T) {
	r := newRig(t)
	board(r, 60)
	r.tr.Arrived()
	if _, ok := r.tr.HandoverRule(t0); ok || !r.tr.Hand().Post {
		t.Fatalf("in town: ok %v post %v, want the post kept and no decision", ok, r.tr.Hand().Post)
	}
	r.world.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 90000}, Fast: true}, t0)
	r.tr.HandoverRule(t0)
	if r.tr.Hand().Post {
		t.Error("the post survived out of town")
	}
	if _, ok := r.tr.BoardTown(t0); ok {
		t.Error("BoardTown out of every town")
	}
	r.cfg.Market = nil
	if _, ok := r.tr.BoardTown(t0); ok {
		t.Error("BoardTown without a board")
	}
}

// TestPostProject: a visit that holds the complete scroll and finds a crafter posts one hand-over.
func TestPostProject(t *testing.T) {
	r := newRig(t, scroll())
	reg := board(r, 60)
	h := r.tr.Hooks()
	h.ProjectsOn = func() bool { return true }
	h.ProjectRecipe = func() int32 { return recipeID }
	h.ProjectScroll = func() int32 { return scrollID }
	h.ProjectComplete = func() bool { return true }
	h.ProjectOrderable = func(_, _ StockByItem, _ time.Time) bool { return false }
	h.ChainStock = func() (StockByItem, StockByItem) { return nil, nil }
	h.WorkshopCovers = func(botclient.MarketListing, int32, StockByItem, StockByItem) bool { return true }
	r.tr.Arrived()
	if _, ok := r.tr.HandoverRule(t0); ok {
		t.Fatal("posted with no workshop on the board")
	}
	claim, ok := reg.Claim(Point{X: 60}, true)
	var l botclient.MarketListing
	l.SetKind(botclient.ListingManufacture)
	l.SetOwner(otherID)
	if !ok || !reg.Publish(claim, l, t0) {
		t.Fatal("the workshop's listing is not on the board")
	}
	for name, edit := range map[string]func(){
		"a clan crafter takes it": func() { h.MemberActive = func() bool { return true } },
		"the chain is orderable":  func() { h.ProjectOrderable = func(_, _ StockByItem, _ time.Time) bool { return true } },
		"incomplete":              func() { h.ProjectComplete = func() bool { return false } },
		"no crafter covers it": func() {
			h.WorkshopCovers = func(botclient.MarketListing, int32, StockByItem, StockByItem) bool { return false }
		},
		"no scroll": func() { r.world.Inventory.Items = nil },
	} {
		items := r.world.Inventory.Items
		edit()
		r.tr.Arrived()
		if r.tr.postProject(t0) || r.tr.Hand().ID != 0 {
			t.Errorf("%s: posted", name)
		}
		h.MemberActive, h.ProjectComplete = nil, func() bool { return true }
		h.ProjectOrderable = func(_, _ StockByItem, _ time.Time) bool { return false }
		h.WorkshopCovers = func(botclient.MarketListing, int32, StockByItem, StockByItem) bool { return true }
		r.world.Inventory.Items = items
	}
	r.tr.Arrived()
	if !r.tr.postProject(t0) || r.tr.Hand().ID == 0 || r.tr.Hand().Post {
		t.Fatalf("not posted: %+v", r.tr.Hand())
	}
	e, ok := r.tr.boardHandover(r.tr.Hand().ID, t0)
	if !ok || e.Customer() != selfID || len(e.Crafters()) != 1 || e.Crafters()[0] != otherID || e.Recipe() != recipeID {
		t.Errorf("board entry %+v %v, want the recipe's, naming the workshop", e, ok)
	}
}

// crafter is a rig that plays a workshop in its town spell's sessions step, the other bot being
// the customer whose hand-over names it.
func crafter(t *testing.T) (*rig, *botclient.StoreRegistry, int) {
	r := newRig(t, potions())
	r.persona.Workshop.TownMax = 1
	reg := board(r, 60)
	h := r.tr.Hooks()
	h.WorkshopSessions = func() bool { return true }
	h.Learnable = func(int32) bool { return true }
	id := reg.PostHandover(otherID, recipeID, 0, []int32{selfID}, 0, t0)
	return r, reg, id
}

// TestCrafterClaims: the workshop claims the post that names it, which ends its store session once
// and holds it out of any store while it stands ready, for the wait and no longer.
func TestCrafterClaims(t *testing.T) {
	r, _, id := crafter(t)
	ended := 0
	r.tr.Hooks().EndSession = func() { ended++ }
	if a, ok := r.tr.HandoverStoreRule(t0); ok || a.Kind() != 0 || ended != 1 {
		t.Fatalf("store rule: %v %v ended %d, want no decision and the session ended", a.Kind(), ok, ended)
	}
	if r.tr.Hand().Claim != id || r.tr.Hand().Scroll != scrollID || r.tr.Hand().Customer != otherID {
		t.Fatalf("claim %+v", r.tr.Hand())
	}
	if !r.tr.HandoverHolds(t0) || r.tr.Hand().ReadyAt != t0 {
		t.Fatalf("holds %v ready %v, want it ready now", r.tr.HandoverHolds(t0), r.tr.Hand().ReadyAt)
	}
	if e, _ := r.tr.boardHandover(id, t0); e.State() != botclient.HandoverReady {
		t.Errorf("board state %v, want ready", e.State())
	}
	// Standing ready for the wait's length ends its hold, and the store rule stops ending sessions.
	late := t0.Add(botclient.HandoverWait)
	r.tr.HandoverStoreRule(late)
	if ended != 1 || r.tr.HandoverHolds(late) {
		t.Errorf("past the wait: ended %d holds %v", ended, r.tr.HandoverHolds(late))
	}
}

// TestCrafterClaimExpires: a claim the board dropped is forgotten with a give-up on the claim.
func TestCrafterClaimExpires(t *testing.T) {
	r, _, _ := crafter(t)
	if !r.tr.HandoverHolds(t0) {
		t.Fatal("no claim")
	}
	if r.tr.ClaimLive(t0.Add(time.Hour)) || r.tr.Hand().Claim != 0 || !r.gaveUp("claim", "timeout") {
		t.Errorf("claim %d, logs %q, want it forgotten and given up", r.tr.Hand().Claim, r.logs)
	}
}

// TestCrafterTrade: the customer's request is accepted past an exempt rule, the scroll in one row
// takes the confirm, anything else cancels, and the settled trade is told to the board.
func TestCrafterTrade(t *testing.T) {
	scrollRow := TradeItem{ObjectID: scrollObj, TemplateID: scrollID, Count: 1}
	tests := []struct {
		name string
		rows []TradeItem
		want botclient.ActionKind
	}{
		{"the scroll", []TradeItem{scrollRow}, botclient.ActTradeConfirm},
		{"nothing yet", nil, 0},
		{"two units", []TradeItem{{ObjectID: scrollObj, TemplateID: scrollID, Count: 2}}, botclient.ActTradeCancel},
		{"another item", []TradeItem{{ObjectID: 5, TemplateID: swordID, Count: 1}}, botclient.ActTradeCancel},
		{"two rows", []TradeItem{scrollRow, scrollRow}, botclient.ActTradeCancel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _, id := crafter(t)
			r.tr.HandoverHolds(t0)
			r.world.Apply(botclient.SendTradeRequest{SenderID: otherID}, t0)
			if a, _ := r.tr.Rule(t0); a.Kind() != botclient.ActAnswerTrade || a.Object() != otherID {
				t.Fatalf("the customer's request: %v %d, want it accepted", a.Kind(), a.Object())
			}
			r.world.Apply(botclient.TradeStart{PartnerID: otherID}, t0)
			for _, row := range tt.rows {
				r.world.Apply(botclient.TradeOtherAdd{Item: row}, t0)
			}
			if a, _ := r.tr.Rule(t0); a.Kind() != tt.want {
				t.Errorf("got %v, want %v", a.Kind(), tt.want)
			}
			if tt.want != botclient.ActTradeConfirm {
				return
			}
			r.tr.Done(botclient.SendTradeDone{Success: true}, t0)
			if !r.tr.Hand().Traded {
				t.Error("the scroll's arrival is not recorded")
			}
			if e, _ := r.tr.boardHandover(id, t0); e.State() != botclient.HandoverDone {
				t.Errorf("board state %v, want done", e.State())
			}
		})
	}
}

// TestCrafterSale: a sale post (a price) is claimed only when the scroll is bought and the adena
// past the floor pays; the crafter then adds the price row first and confirms once the scroll is in.
func TestCrafterSale(t *testing.T) {
	r := newRig(t, botclient.Item{ObjectID: adenaObj, TemplateID: adenaID, Count: 5000})
	r.persona.Workshop.TownMax = 1
	reg := board(r, 60)
	h := r.tr.Hooks()
	h.WorkshopSessions = func() bool { return true }
	h.BuysScroll = func(int32) bool { return true }
	reg.PostHandover(otherID, recipeID, 0, []int32{selfID}, 1200, t0)
	if !r.tr.HandoverHolds(t0) || r.tr.Hand().Pays != 1200 {
		t.Fatalf("sale not claimed: %+v", r.tr.Hand())
	}
	r.world.Apply(botclient.TradeStart{PartnerID: otherID, Items: []TradeItem{{ObjectID: adenaObj, TemplateID: adenaID, Count: 5000}}}, t0)
	a, _ := r.tr.Rule(t0)
	if a.Kind() != botclient.ActTradeAdd {
		t.Fatalf("got %v, want the price row's add", a.Kind())
	}
	r.tr.Sent(a, t0)
	r.world.Apply(botclient.TradeOwnAdd{Item: TradeItem{ObjectID: adenaObj, TemplateID: adenaID, Count: 1200}}, t0)
	if a, _ := r.tr.Rule(t0); a.Kind() != 0 {
		t.Errorf("before the scroll: %v", a.Kind())
	}
	r.world.Apply(botclient.TradeOtherAdd{Item: TradeItem{ObjectID: scrollObj, TemplateID: scrollID, Count: 1}}, t0)
	if a, _ := r.tr.Rule(t0); a.Kind() != botclient.ActTradeConfirm {
		t.Errorf("scroll in: %v, want the confirm", a.Kind())
	}
}
