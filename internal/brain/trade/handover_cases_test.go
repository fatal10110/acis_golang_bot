package trade

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	mtravel "github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang/shared/model/zone"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The cases of the hand-over the first tests leave out: the workshop's holds once the scroll
// came in, the settled trades of each kind, the claims of a sale and of crafting rows, the
// trade's steps on each side, and the board's town past the registry's radius.

// workshop is a rig that plays a workshop in its town spell's sessions step with no post on the
// board: the posts are the test's.
func workshop(t *testing.T, items ...botclient.Item) (*rig, *botclient.StoreRegistry) {
	r := newRig(t, items...)
	r.persona.Workshop.TownMax = 1
	reg := board(r, 60)
	h := r.tr.Hooks()
	h.WorkshopSessions = func() bool { return true }
	h.Learnable = func(int32) bool { return true }
	return r, reg
}

// TestHandoverHoldsTraded: once the scroll came in, the workshop is held until it is registered; the
// book having the recipe, the scroll gone or its learning refused makes the next session a
// workshop one, once; a scroll bought one craft level up and a crafting hand-over's rows have
// no registration to wait for.
func TestHandoverHoldsTraded(t *testing.T) {
	tests := []struct {
		name       string
		carries    bool
		edit       func(r *rig)
		hold       bool
		forces     int
		wantForced bool
		// sale is a sale's claim (a price): once its registration is over the workshop forgets it
		// (endSale), so Forced is no more.
		sale bool
	}{
		{name: "waiting for its registration", carries: true, hold: true},
		{name: "the book has the recipe", carries: true, edit: func(r *rig) { r.world.Recipes.Common = []int32{recipeID} }, forces: 1, wantForced: true},
		{name: "the scroll is gone", edit: func(*rig) {}, forces: 1, wantForced: true},
		{name: "the server refused to learn it", carries: true, edit: func(r *rig) {
			r.tr.Hooks().ScrollRefused = func(s int32) bool { return s == scrollID }
		}, forces: 1, wantForced: true},
		{name: "a bought scroll one level up", carries: true, edit: func(r *rig) {
			r.tr.Hand().Pays = 1200
			r.tr.Hooks().Learnable = func(int32) bool { return false }
			r.tr.Hooks().RecipeScrolls = func() map[int32][]int32 { return map[int32][]int32{scrollID: {recipeID}} }
		}, sale: true},
		{name: "a bought scroll a recipe can register", carries: true, edit: func(r *rig) {
			r.tr.Hand().Pays = 1200
			r.tr.Hooks().RecipeScrolls = func() map[int32][]int32 { return map[int32][]int32{scrollID: {recipeID}} }
		}, hold: true},
		{name: "the book has the recipe, a sale", carries: true, edit: func(r *rig) {
			r.tr.Hand().Pays = 1200
			r.world.Recipes.Common = []int32{recipeID}
		}, forces: 1, sale: true},
		{name: "a bought scroll no recipe takes", carries: true, edit: func(r *rig) { r.tr.Hand().Pays = 1200 }, sale: true},
		{name: "crafting rows", carries: true, edit: func(r *rig) { r.tr.Hand().Takes = []BuyRow{{Item: potionID, Count: 1}} }},
		{name: "already forced", carries: true, edit: func(r *rig) { r.tr.Hand().Forced = true }, wantForced: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := workshop(t, potions(), scroll())
			reg.PostHandover(otherID, recipeID, 0, []int32{selfID}, 0, t0)
			forced := 0
			r.tr.Hooks().ForceWorkshop = func() { forced++ }
			if !r.tr.HandoverHolds(t0) {
				t.Fatal("the claim is not held")
			}
			r.tr.Hand().Traded = true
			if !tt.carries {
				r.world.Apply(botclient.ItemList{Items: []botclient.Item{potions()}}, t0)
			}
			if tt.edit != nil {
				tt.edit(r)
			}
			if got := r.tr.HandoverHolds(t0); got != tt.hold {
				t.Errorf("holds %v, want %v", got, tt.hold)
			}
			r.tr.HandoverHolds(t0)
			if forced != tt.forces || r.tr.Hand().Forced != tt.wantForced {
				t.Errorf("forced the workshop %d times, Forced %v; want %d, %v", forced, r.tr.Hand().Forced, tt.forces, tt.wantForced)
			}
			if forgot := r.tr.Hand().Claim == 0; forgot != tt.sale {
				t.Errorf("claim forgotten %v, want %v", forgot, tt.sale)
			}
		})
	}
}

// TestHandoverHoldsReady: a workshop is held while a store is up or opening, and once standing
// ready for the wait's length only while its customer's trade is open.
func TestHandoverHoldsReady(t *testing.T) {
	tests := []struct {
		name string
		edit func(r *rig)
		at   time.Duration
		want bool
		// ready is whether the board marks the claim ready.
		ready bool
	}{
		{name: "a store opening", edit: func(r *rig) { r.tr.Hooks().StoreActive = func() bool { return true } }, want: true},
		{name: "a store open", edit: func(r *rig) { r.world.Self.StoreType = 1 }, want: true},
		{name: "ready, within the wait", ready: true, want: true},
		{name: "ready, past the wait", ready: true, at: botclient.HandoverWait},
		{name: "ready, past the wait, its customer's trade open", ready: true, at: botclient.HandoverWait, want: true, edit: func(r *rig) {
			r.world.Apply(botclient.TradeStart{PartnerID: otherID}, t0)
		}},
		{name: "ready, past the wait, another's trade open", ready: true, at: botclient.HandoverWait, edit: func(r *rig) {
			r.world.Apply(botclient.TradeStart{PartnerID: buyer}, t0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := workshop(t, potions())
			id := reg.PostHandover(otherID, recipeID, 0, []int32{selfID}, 0, t0)
			if tt.edit != nil {
				tt.edit(r)
			}
			// A store holds the claim before it stands ready.
			if got := r.tr.HandoverHolds(t0); !got {
				t.Fatal("the claim is not held at first")
			}
			if e, _ := r.tr.boardHandover(id, t0); tt.ready != (e.State() == botclient.HandoverReady) {
				t.Errorf("board state %v, ready want %v", e.State(), tt.ready)
			}
			if tt.at != 0 {
				if got := r.tr.HandoverHolds(t0.Add(tt.at)); got != tt.want {
					t.Errorf("holds %v at %v, want %v", got, tt.at, tt.want)
				}
			}
		})
	}
}

// TestHandoverDoneCustomer: a settled trade of each kind of hand-over marks the board done, ends
// the customer's hand-over and tells what ended it: the rows kept aside, the claim on a sold
// scroll or item.
func TestHandoverDoneCustomer(t *testing.T) {
	rows := []BuyRow{{Item: potionID, Count: 1}}
	tests := []struct {
		name      string
		edit      func(r *rig)
		asideDone bool
		saleOver  int32
	}{
		{name: "crafting rows", edit: func(r *rig) { r.tr.Hand().Rows = rows }, asideDone: true},
		{name: "a customer sale", edit: func(r *rig) { r.tr.Hand().Sale, r.tr.Hand().Sells = potionID, true }, saleOver: potionID},
		{name: "a scroll sale", edit: func(r *rig) { r.tr.Hand().Sale, r.tr.Hand().Price = scrollID, 1200 }, saleOver: scrollID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := customer(t, 60)
			id := r.tr.Hand().ID
			reg.ClaimHandover(id, otherID, 0, t0)
			reg.ReadyHandover(id, otherID, Point{X: 60}, t0)
			r.tr.Hand().Sent = t0
			tt.edit(r)
			var aside int
			var over int32
			r.tr.Hooks().CraftAsideDone = func(got []BuyRow) { aside += len(got) }
			r.tr.Hooks().WantSaleOver = func(s int32) { over = s }
			r.world.Apply(botclient.TradeStart{PartnerID: otherID}, t0)
			r.tr.Done(botclient.SendTradeDone{Success: true}, t0)
			if e, ok := r.tr.boardHandover(id, t0); !ok || e.State() != botclient.HandoverDone {
				t.Errorf("board entry %v %v, want done", e.State(), ok)
			}
			if r.tr.Hand().ID != 0 || (aside > 0) != tt.asideDone || over != tt.saleOver {
				t.Errorf("hand-over %d, rows kept aside ended %d, sale over %d; want it ended, %v, %d", r.tr.Hand().ID, aside, over, tt.asideDone, tt.saleOver)
			}
		})
	}
}

// TestHandoverDoneCrafter: the workshop's settled trade marks the board done; a bought item is
// forgotten at once, a scroll and crafting rows stay claimed for their registration; a trade
// that did not settle changes nothing.
func TestHandoverDoneCrafter(t *testing.T) {
	tests := []struct {
		name    string
		edit    func(r *rig)
		success bool
		traded  bool
		claimed bool
	}{
		{name: "the scroll", success: true, traded: true, claimed: true},
		{name: "rows", edit: func(r *rig) { r.tr.Hand().Takes = []BuyRow{{Item: potionID, Count: 1}} }, success: true, traded: true, claimed: true},
		{name: "an item bought", edit: func(r *rig) { r.tr.Hand().Buys = true }, success: true},
		{name: "unsettled", claimed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, reg := workshop(t, potions())
			id := reg.PostHandover(otherID, recipeID, 0, []int32{selfID}, 0, t0)
			r.tr.HandoverHolds(t0)
			if tt.edit != nil {
				tt.edit(r)
			}
			var bought []int32
			r.tr.Hooks().ItemBought = func(item, _ int32, _ time.Time) { bought = append(bought, item) }
			var want []int32
			if tt.name == "an item bought" {
				want = []int32{r.tr.Hand().Scroll}
			}
			r.world.Apply(botclient.TradeStart{PartnerID: otherID}, t0)
			r.tr.Done(botclient.SendTradeDone{Success: tt.success}, t0)
			e, _ := r.tr.boardHandover(id, t0)
			if done := e.State() == botclient.HandoverDone; done != tt.success {
				t.Errorf("board done %v, want %v", done, tt.success)
			}
			if h := r.tr.Hand(); h.Traded != tt.traded || (h.Claim != 0) != tt.claimed {
				t.Errorf("traded %v claim %d, want traded %v claimed %v", h.Traded, h.Claim, tt.traded, tt.claimed)
			}
			if !slices.Equal(bought, want) {
				t.Errorf("items bought %v, want %v", bought, want)
			}
		})
	}
}

// TestHandoverDoneNoTrade: a SendTradeDone with no hand-over trade open ends the customer's wait
// after its request, the unsettled one with a record.
func TestHandoverDoneNoTrade(t *testing.T) {
	for _, success := range []bool{false, true} {
		r, _ := customer(t, 60)
		r.tr.Hand().Sent = t0
		r.tr.Done(botclient.SendTradeDone{Success: success}, t0)
		if !r.tr.Hand().Failed {
			t.Errorf("success %v: the wait went on", success)
		}
		if got := r.gaveUp("request", "unsettled"); got == success {
			t.Errorf("success %v: unsettled record %v", success, got)
		}
	}
	// With no request out the trade of a stranger is none of the hand-over's.
	r, _ := customer(t, 60)
	r.tr.Done(botclient.SendTradeDone{}, t0)
	if r.tr.Hand().Failed {
		t.Error("a trade done with no request out failed the hand-over")
	}
}

// TestErrandsOfHandover: what each kind of hand-over is recorded as, on each side.
func TestErrandsOfHandover(t *testing.T) {
	rows := []BuyRow{{Item: potionID, Count: 1}}
	tests := []struct {
		name      string
		run       Run
		cust, cla errand.ID
	}{
		{"a project's", Run{}, errand.Handover, errand.Handover},
		{"crafting rows", Run{Rows: rows, Takes: rows}, errand.CraftHandover, errand.CraftHandover},
		{"a customer sale", Run{Sells: true, Sale: 5, Buys: true}, errand.ItemSale, errand.ItemSale},
		{"a scroll sale", Run{Sale: 5, Pays: 100}, errand.ScrollSale, errand.ScrollSale},
	}
	for _, tt := range tests {
		if got := tt.run.customerErrand(); got != tt.cust {
			t.Errorf("%s: the customer's errand %v, want %v", tt.name, got, tt.cust)
		}
		if got := tt.run.claimErrand(); got != tt.cla {
			t.Errorf("%s: the claim's errand %v, want %v", tt.name, got, tt.cla)
		}
	}
}

// TestWorkshopClaimsPosts: a workshop claims a customer sale's item when it buys it, crafting rows
// when it takes them, a scroll sale when it buys the scroll and the adena past its floor pays; it
// claims none of them with the hook off.
func TestWorkshopClaimsPosts(t *testing.T) {
	rows := []BuyRow{{Item: potionID, Count: 1}}
	tests := []struct {
		name  string
		items []botclient.Item
		post  func(reg *botclient.StoreRegistry) int
		hook  func(h *Hooks)
		want  func(h *Run) bool
	}{
		{
			name: "an item", post: func(reg *botclient.StoreRegistry) int {
				return reg.PostItemSale(otherID, potionID, 0, []int32{selfID}, 300, time.Hour, t0)
			},
			hook: func(h *Hooks) {
				h.BuysUnits = func(e Handover) int32 {
					if e.Item() != potionID {
						return 0
					}
					return 1
				}
			},
			want: func(h *Run) bool { return h.Buys && h.Scroll == potionID && h.Pays == 300 },
		},
		{
			name: "rows", post: func(reg *botclient.StoreRegistry) int {
				return reg.PostCraftHandover(otherID, selfID, 0, rows, t0)
			},
			hook: func(h *Hooks) { h.TakesCraft = func(got []BuyRow) bool { return len(got) == 1 } },
			want: func(h *Run) bool { return len(h.Takes) == 1 && !h.Buys },
		},
		{
			name: "a scroll sale", items: []botclient.Item{{ObjectID: adenaObj, TemplateID: adenaID, Count: 5000}},
			post: func(reg *botclient.StoreRegistry) int {
				return reg.PostHandover(otherID, recipeID, 0, []int32{selfID}, 1200, t0)
			},
			hook: func(h *Hooks) { h.BuysScroll = func(s int32) bool { return s == scrollID } },
			want: func(h *Run) bool { return h.Pays == 1200 && h.Scroll == scrollID },
		},
		{
			name: "a scroll sale the adena does not pay", items: []botclient.Item{{ObjectID: adenaObj, TemplateID: adenaID, Count: 1100}},
			post: func(reg *botclient.StoreRegistry) int {
				return reg.PostHandover(otherID, recipeID, 0, []int32{selfID}, 1200, t0)
			},
			hook: func(h *Hooks) { h.BuysScroll = func(int32) bool { return true } },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The hook off claims nothing.
			r, reg := workshop(t, tt.items...)
			tt.post(reg)
			if r.tr.HandoverHolds(t0) || r.tr.Hand().Claim != 0 {
				t.Fatalf("claimed with the hook off: %+v", r.tr.Hand())
			}
			tt.hook(r.tr.Hooks())
			if got := r.tr.HandoverHolds(t0); got != (tt.want != nil) {
				t.Fatalf("holds %v, want %v", got, tt.want != nil)
			}
			if tt.want != nil && !tt.want(r.tr.Hand()) {
				t.Errorf("claim %+v", r.tr.Hand())
			}
		})
	}
}

// TestCustomerRuleEnds: the customer's rule runs a customer sale's claim first, ends when the
// crafter cannot be walked to or the board drops the entry after the request, and drops a
// hand-over whose goods are gone.
func TestCustomerRuleEnds(t *testing.T) {
	t.Run("a customer sale's claim goes first", func(t *testing.T) {
		r := newRig(t)
		want := botclient.TradeRequestAction(buyer)
		r.tr.Hooks().ItemBuy = func(time.Time) (Action, bool) { return want, true }
		if a, ok := r.tr.HandoverRule(t0); !ok || a.Kind() != botclient.ActTradeRequest {
			t.Errorf("got %v %v, want the claim's action", a.Kind(), ok)
		}
	})
	t.Run("no walk to a far crafter", func(t *testing.T) {
		r, reg := customer(t, 6000000)
		id := r.tr.Hand().ID
		reg.ClaimHandover(id, otherID, 0, t0)
		reg.ReadyHandover(id, otherID, Point{X: 6000000}, t0)
		if a, ok := r.tr.HandoverRule(t0); ok || a.Kind() != 0 || !r.tr.Hand().Failed || !r.gaveUp("walk", "unreachable") {
			t.Errorf("got %v %v failed %v logs %q, want the walk's give-up", a.Kind(), ok, r.tr.Hand().Failed, r.logs)
		}
	})
	t.Run("the board drops the entry after the request", func(t *testing.T) {
		r, reg := customer(t, 60)
		id := r.tr.Hand().ID
		reg.ClaimHandover(id, otherID, 0, t0)
		reg.ReadyHandover(id, otherID, Point{X: 60}, t0)
		a, _ := r.tr.HandoverRule(t0)
		r.tr.Sent(a, t0)
		if _, ok := r.tr.HandoverRule(t0.Add(time.Hour)); ok || !r.gaveUp("request", "timeout") || r.tr.Hand().ID != 0 {
			t.Errorf("logs %q id %d, want the request's timeout and the hand-over dropped", r.logs, r.tr.Hand().ID)
		}
	})
	t.Run("goods gone", func(t *testing.T) {
		tests := []struct {
			name string
			edit func(r *rig)
			over int32
		}{
			{name: "rows no longer kept aside", edit: func(r *rig) { r.tr.Hand().Rows = []BuyRow{{Item: potionID, Count: 1}} }},
			{name: "the sale's scroll gone", edit: func(r *rig) { r.tr.Hand().Sale = potionID }, over: potionID},
		}
		for _, tt := range tests {
			r, _ := customer(t, 60)
			var over int32
			r.tr.Hooks().WantSaleOver = func(s int32) { over = s }
			tt.edit(r)
			if _, ok := r.tr.HandoverRule(t0); ok || r.tr.Hand().ID != 0 || over != tt.over {
				t.Errorf("%s: ok %v id %d over %d, want it dropped, over %d", tt.name, ok, r.tr.Hand().ID, over, tt.over)
			}
		}
	})
	t.Run("a sale's scroll still carried holds", func(t *testing.T) {
		r, _ := customer(t, 60)
		r.tr.Hand().Sale = scrollID
		if a, ok := r.tr.HandoverRule(t0); !ok || a.Kind() != 0 {
			t.Errorf("got %v %v, want a hold", a.Kind(), ok)
		}
	})
}

// TestHandoverStepRows: a crafting hand-over's trade is the party's on each side; with the party
// off its hooks are nil and the trade is cancelled; a timeout or a fight cancels first.
func TestHandoverStepRows(t *testing.T) {
	rows := []BuyRow{{Item: potionID, Count: 1}}
	move := botclient.TradeConfirmAction()
	for _, crafter := range []bool{true, false} {
		for _, hooked := range []bool{true, false} {
			r := newRig(t, potions())
			r.open(t0)
			if crafter {
				r.tr.Hand().Takes = rows
				if hooked {
					r.tr.Hooks().CraftTakeStep = func(time.Time) Action { return move }
				}
			} else {
				r.tr.Hand().Rows = rows
				if hooked {
					r.tr.Hooks().CraftHandStep = func(time.Time) Action { return move }
				}
			}
			want := botclient.ActTradeCancel
			if hooked {
				want = botclient.ActTradeConfirm
			}
			if a := r.tr.handoverStep(crafter, t0); a.Kind() != want {
				t.Errorf("crafter %v hooked %v: %v, want %v", crafter, hooked, a.Kind(), want)
			}
		}
	}
	r := newRig(t, potions())
	r.open(t0)
	r.world.Trade.At = t0.Add(-time.Hour)
	if a := r.tr.handoverStep(true, t0); a.Kind() != botclient.ActTradeCancel {
		t.Errorf("a trade timed out: %v", a.Kind())
	}
	r = newRig(t, potions())
	r.open(t0)
	r.world.Self.InCombat = true
	if a := r.tr.handoverStep(false, t0); a.Kind() != botclient.ActTradeCancel {
		t.Errorf("in combat: %v", a.Kind())
	}
}

// TestHandoverStepSaleCrafter: the workshop buying a scroll adds the price in one adena row, first
// and only from adena past its floor, takes only the one scroll, and confirms once it is in.
func TestHandoverStepSaleCrafter(t *testing.T) {
	adena := func(n int32) botclient.Item { return botclient.Item{ObjectID: adenaObj, TemplateID: adenaID, Count: n} }
	tests := []struct {
		name  string
		held  int32
		pays  int32
		offer []TradeItem
		edit  func(r *rig)
		want  botclient.ActionKind
	}{
		{name: "the price row first", held: 5000, pays: 1200, offer: []TradeItem{adenaRow(5000)}, want: botclient.ActTradeAdd},
		{name: "adena spent since the claim", held: 1100, pays: 1200, offer: []TradeItem{adenaRow(1100)}, want: botclient.ActTradeCancel},
		{name: "no adena row covers it", held: 5000, pays: 1200, offer: []TradeItem{adenaRow(1000)}, want: botclient.ActTradeCancel},
		{name: "a wrong row of its own", held: 5000, pays: 1200, offer: []TradeItem{adenaRow(5000)}, want: botclient.ActTradeCancel, edit: func(r *rig) {
			r.world.Apply(botclient.TradeOwnAdd{Item: adenaRow(1000)}, t0)
		}},
		{name: "a scroll trade offers nothing", held: 5000, offer: []TradeItem{adenaRow(5000)}, want: botclient.ActTradeCancel, edit: func(r *rig) {
			r.world.Apply(botclient.TradeOwnAdd{Item: adenaRow(1000)}, t0)
		}},
		{name: "two units of the scroll", held: 5000, pays: 1200, offer: []TradeItem{adenaRow(5000)}, want: botclient.ActTradeCancel, edit: func(r *rig) {
			r.world.Apply(botclient.TradeOtherAdd{Item: TradeItem{ObjectID: scrollObj, TemplateID: scrollID, Count: 2}}, t0)
		}},
		{name: "price in, the scroll in", held: 5000, pays: 1200, offer: []TradeItem{adenaRow(5000)}, want: botclient.ActTradeConfirm, edit: func(r *rig) {
			r.tr.Sent(botclient.AddTradeItemAction(TradeItem{ObjectID: adenaObj, Count: 1200}), t0)
			r.world.Apply(botclient.TradeOwnAdd{Item: adenaRow(1200)}, t0)
			r.world.Apply(botclient.TradeOtherAdd{Item: TradeItem{ObjectID: scrollObj, TemplateID: scrollID, Count: 1}}, t0)
		}},
		{name: "price in, no scroll yet", held: 5000, pays: 1200, offer: []TradeItem{adenaRow(5000)}, want: 0, edit: func(r *rig) {
			r.tr.Sent(botclient.AddTradeItemAction(TradeItem{ObjectID: adenaObj, Count: 1200}), t0)
			r.world.Apply(botclient.TradeOwnAdd{Item: adenaRow(1200)}, t0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, adena(tt.held))
			r.tr.Hand().Scroll, r.tr.Hand().Pays = scrollID, tt.pays
			r.open(t0, tt.offer...)
			if tt.edit != nil {
				tt.edit(r)
			}
			if a := r.tr.handoverStep(true, t0); a.Kind() != tt.want {
				t.Errorf("got %v, want %v", a.Kind(), tt.want)
			}
		})
	}
}

// TestHandoverStepSaleCustomer: the customer selling a scroll waits for the price row, takes only
// that row at its price or more, adds its one scroll, and confirms after the crafter did.
func TestHandoverStepSaleCustomer(t *testing.T) {
	scrollRow := TradeItem{ObjectID: scrollObj, TemplateID: scrollID, Count: 1}
	tests := []struct {
		name string
		edit func(r *rig)
		want botclient.ActionKind
	}{
		{name: "the price row comes first", want: 0},
		{name: "a price short", edit: func(r *rig) { r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(1199)}, t0) }, want: botclient.ActTradeCancel},
		{name: "the price in", edit: func(r *rig) { r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(1200)}, t0) }, want: botclient.ActTradeAdd},
		{name: "the crafter locked first", edit: func(r *rig) {
			r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(1200)}, t0)
			r.world.Apply(botclient.TradePressOtherOk{}, t0)
		}, want: botclient.ActTradeCancel},
		{name: "a second row of its own", edit: func(r *rig) {
			r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(1200)}, t0)
			r.world.Apply(botclient.TradeOwnAdd{Item: scrollRow}, t0)
			r.world.Apply(botclient.TradeOwnAdd{Item: scrollRow}, t0)
		}, want: botclient.ActTradeCancel},
		{name: "added, the crafter confirms", edit: func(r *rig) {
			r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(1200)}, t0)
			r.tr.Sent(botclient.AddTradeItemAction(scrollRow), t0)
			r.world.Apply(botclient.TradeOwnAdd{Item: scrollRow}, t0)
			r.world.Apply(botclient.TradePressOtherOk{}, t0)
		}, want: botclient.ActTradeConfirm},
		{name: "added, the crafter has not confirmed", edit: func(r *rig) {
			r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(1200)}, t0)
			r.tr.Sent(botclient.AddTradeItemAction(scrollRow), t0)
			r.world.Apply(botclient.TradeOwnAdd{Item: scrollRow}, t0)
		}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, scroll())
			r.tr.Hand().Sale, r.tr.Hand().Price = scrollID, 1200
			r.open(t0, scrollRow)
			if tt.edit != nil {
				tt.edit(r)
			}
			a := r.tr.handoverStep(false, t0)
			if a.Kind() != tt.want {
				t.Fatalf("got %v, want %v", a.Kind(), tt.want)
			}
			if tt.want == botclient.ActTradeAdd && string(a.Payload()) != string(botwire.EncodeAddTradeItem(scrollObj, 1)) {
				t.Errorf("the add is %x, want the one scroll", a.Payload())
			}
		})
	}
}

// TestBoardTownZone: past the registry's radius of the town's point the bot is still in its town
// while it stands inside the town zone of the nearest town (#1060), and in none outside it.
func TestBoardTownZone(t *testing.T) {
	const keeper = int32(30006)
	form, err := zone.NewCuboid(-100, 5000, -100, 100, -100, 100)
	if err != nil {
		t.Fatal(err)
	}
	z, err := datapack.NewZone(form)
	if err != nil {
		t.Fatal(err)
	}
	z.TownID = 7
	r := newRig(t)
	reg := board(r, 60)
	r.cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		Restarts:  &restart.Table{},
		NPCs:      map[int32]datapack.NPC{keeper: {ID: keeper, Type: "Gatekeeper"}},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{{NPCID: keeper, Positions: []datapack.Position{{}}}}}}},
		Teleports: mtravel.TeleportTable{int(keeper): {{Kind: mtravel.KindStandard, PriceID: 57, PriceCount: 100, Location: location.Location{X: 1}}}},
		Zones:     datapack.Zones{Towns: []datapack.Zone{z}},
	}, botclient.SupplyConfig{})
	if _, ok := reg.Town(Point{X: 4000}); ok {
		t.Fatal("the fixture's point is inside the registry's radius")
	}
	for _, tt := range []struct {
		x    int32
		want bool
	}{{x: 4000, want: true}, {x: 6000}} {
		r.world.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: tt.x}, Fast: true}, t0)
		if town, ok := r.tr.BoardTown(t0); ok != tt.want || town != 0 {
			t.Errorf("at x %d: town %d %v, want in town %v", tt.x, town, ok, tt.want)
		}
	}
}

// TestHandoverSaleNextScroll is the visit's second scroll for the one workshop (#1551): once the first
// sale's registration is over the workshop holds no claim, and it claims the customer's next post at
// once; the board keeps the first entry, done, for its claim's end.
func TestHandoverSaleNextScroll(t *testing.T) {
	money := botclient.Item{ObjectID: adenaObj, TemplateID: adenaID, Count: 5000}
	r, reg := workshop(t, money, scroll())
	r.tr.Hooks().BuysScroll = func(int32) bool { return true }
	first := reg.PostHandover(otherID, recipeID, 0, []int32{selfID}, 1200, t0)
	if !r.tr.HandoverHolds(t0) || r.tr.Hand().Claim != first {
		t.Fatalf("the sale is not claimed: %+v", r.tr.Hand())
	}
	r.tr.Hand().Traded = true
	reg.DoneHandover(first, selfID, t0)                                           // the board's ready step is the claim's, here already past
	r.world.Apply(botclient.ItemList{Items: []botclient.Item{money}}, t0)         // the scroll is learned
	second := reg.PostHandover(otherID, recipeID+1, 0, []int32{selfID}, 1500, t0) // another scroll: the board keeps one entry a recipe
	if r.tr.HandoverHolds(t0) {
		t.Fatal("the workshop holds a claim past its registration")
	}
	if !r.tr.HandoverHolds(t0.Add(time.Second)) || r.tr.Hand().Claim != second || r.tr.Hand().Pays != 1500 {
		t.Fatalf("the next scroll's post is not claimed: %+v", r.tr.Hand())
	}
	if e, ok := r.tr.boardHandover(first, t0); !ok || e.State() != botclient.HandoverDone {
		t.Errorf("the first entry %v %v, want it done on the board", e.State(), ok)
	}
}
