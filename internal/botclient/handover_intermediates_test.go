package botclient

import (
	"reflect"
	"testing"
	"time"
)

// hoRows are craft rows listing recipes, each at fee 100.
func hoRows(recipes ...int32) []marketCraftRow {
	rows := make([]marketCraftRow, 0, len(recipes))
	for _, r := range recipes {
		rows = append(rows, marketCraftRow{recipe: r, product: projRecipes[r].Product.ItemID, fee: 100})
	}
	return rows
}

// hoFees are workshop fees listing recipes, each at 100.
func hoFees(recipes ...int32) map[int32]int32 {
	fees := make(map[int32]int32, len(recipes))
	for _, r := range recipes {
		fees[r] = 100
	}
	return fees
}

// TestHandoverTargetListsSteps checks the hand-over target (section 7.4,
// "Completion" step 2, #831): a board workshop is one only when its
// listing, or the window a click on its crafter read since, lists every
// step of the chain but the scroll's recipe, which the hand-over registers;
// a step the stock already covers needs no listing. Without one the
// customer posts no hand-over.
func TestHandoverTargetListsSteps(t *testing.T) {
	tests := []struct {
		name  string
		craft []int32 // the board listing's recipes
		seen  []int32 // non-nil: the window a click read lists these
		mids  bool    // the customer carries the 2 intermediates and 1 part
		want  bool
	}{
		{name: "every step listed", craft: []int32{wsSwordRcp, projMidRecipe}, want: true},
		{name: "intermediate not listed", craft: []int32{wsSwordRcp}},
		{name: "only the scroll's recipe listed", craft: []int32{projRecipe}},
		{name: "window lists the intermediate", craft: []int32{wsSwordRcp}, seen: []int32{wsSwordRcp, projMidRecipe}, want: true},
		{name: "window dropped the intermediate", craft: []int32{wsSwordRcp, projMidRecipe}, seen: []int32{wsSwordRcp}},
		{name: "intermediates carried", craft: []int32{wsSwordRcp}, mids: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newHandoverPairListing(t, hoRows(tt.craft...))
			cust := p.cust
			if tt.seen != nil {
				cust.chain.seen = map[int32]seenWorkshop{selfID: {fees: hoFees(tt.seen...), maxMP: 300, read: t0}}
			}
			if tt.mids {
				cust.world.Apply(InventoryUpdate{Changes: []ItemChange{
					{State: ItemRemoved, Item: lootStack(111, projPart, 7)},
					{State: ItemAdded, Item: lootStack(112, projPart, 1)},
					{State: ItemAdded, Item: lootStack(113, projMid, 2)},
				}}, t0)
			}
			now := at(time.Second)
			if !cust.projectComplete() {
				t.Fatal("project not complete")
			}
			_, held := cust.ruleHandover(now)
			_, posted := p.state(now)
			if held != tt.want || posted != tt.want || (cust.hand.id != 0) != tt.want {
				t.Fatalf("held %v posted %v hand-over %+v, want posted %v", held, posted, cust.hand, tt.want)
			}
		})
	}
}

// TestProjectCompletionUnlistedStep checks a complete project whose only
// board workshop does not list its intermediate (section 7.4, "Completion"
// step 3, #831): the visit keeps the stored parts and deposits the carried
// scroll to wait, instead of withdrawing for a hand-over the customer could
// not order after.
func TestProjectCompletionUnlistedStep(t *testing.T) {
	p := newHandoverPairListing(t, hoRows(wsSwordRcp))
	cust := p.cust
	cust.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemRemoved, Item: lootStack(111, projPart, 7)}}}, t0)
	cust.wh.private.Contents = []WarehouseItem{{ObjectID: 202, TemplateID: projPart, Count: 7}}
	cust.persona.Warehouse.Reach = privReach
	cust.queueProject(at(time.Hour))
	if !cust.wh.running || cust.wh.from != sourceProject {
		t.Fatal("no project request")
	}
	got, want := cust.wh.req, privateReq(WarehouseRequest{Deposit: []WarehouseRow{{TemplateID: projScroll, Count: 1, Object: hoScroll}}})
	got.Anchor = Point{}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("request %+v, want %+v", got, want)
	}
}

// TestProjectWorkshopListsSteps checks the buy gate's board workshop
// (section 7.4, "Priority", #831): capable at its Create Item only when it
// lists every step of the chain but the project's recipe, which a
// hand-over registers.
func TestProjectWorkshopListsSteps(t *testing.T) {
	tests := []struct {
		name  string
		craft []int32
		want  bool
	}{
		{name: "intermediate listed", craft: []int32{projMidRecipe}, want: true},
		{name: "every step listed", craft: []int32{projRecipe, projMidRecipe}, want: true},
		{name: "intermediate not listed", craft: []int32{projRecipe}},
		{name: "nothing of the chain listed", craft: []int32{wsSwordRcp}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPriorityBrain(t, 400000, false, func(b *Brain) {
				l := marketListing{kind: storeManufacture, owner: crafterObj, createItem: 3, maxMP: 500, craft: hoRows(tt.craft...)}
				b.board = marketView{version: 1, listings: []marketListing{l}}
			})
			b.projectPlan(t0)
			if b.proj.capable != tt.want {
				t.Fatalf("capable %v, want %v", b.proj.capable, tt.want)
			}
		})
	}
}

// TestHandoverClaimNamedWorkshop checks the hand-over's claimants (section
// 7.4, "Hand-over", #831): the post names the board workshops of the town
// whose listing covers the chain, and a workshop it does not name never
// claims it, so the customer sends no trade and keeps its scroll while a
// named workshop may claim.
func TestHandoverClaimNamedWorkshop(t *testing.T) {
	const other int32 = 0x10000c03 // a second workshop of the town
	tests := []struct {
		name      string
		craft     []int32 // the claiming workshop's (selfID) listing
		want      []int32 // the post's claimants
		wantClaim bool
	}{
		{name: "only the other workshop lists the intermediate", craft: []int32{wsSwordRcp}, want: []int32{other}},
		{name: "both list it", craft: []int32{wsSwordRcp, projMidRecipe}, want: []int32{selfID, other}, wantClaim: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newHandoverPairListing(t, hoRows(tt.craft...))
			cust, ws := p.cust, p.ws
			claim, ok := p.r.claim(Point{X: 400}, true)
			if !ok || !p.r.publish(claim, marketListing{kind: storeManufacture, owner: other, createItem: 3, maxMP: 300, craft: hoRows(wsSwordRcp, projMidRecipe)}, t0) {
				t.Fatal("second workshop listing not published")
			}

			now := at(time.Second)
			if _, ok := cust.ruleHandover(now); !ok || cust.hand.id == 0 {
				t.Fatalf("customer hand-over %+v, want posted and held", cust.hand)
			}
			v, _ := p.r.snapshot(0, now)
			if len(v.handovers) != 1 || !reflect.DeepEqual(v.handovers[0].crafters, tt.want) {
				t.Fatalf("hand-overs %+v, want one naming %v", v.handovers, tt.want)
			}

			now = at(2 * time.Second)
			ws.decide(now)
			st, _ := p.state(now)
			if claimed := ws.hand.claim != 0; claimed != tt.wantClaim || (st == handoverClaimed) != tt.wantClaim {
				t.Fatalf("board %v claim %+v, want claimed %v", st, ws.hand, tt.wantClaim)
			}
			if tt.wantClaim {
				return
			}
			now = at(4 * time.Second)
			if a, held := cust.ruleHandover(now); !held || a.kind != 0 {
				t.Fatalf("customer action %+v held %v, want held with no trade request", a, held)
			}
			if cust.carried(projScroll) != 1 || cust.hand.handed != 0 {
				t.Fatalf("scroll carried %d handed %d, want kept", cust.carried(projScroll), cust.hand.handed)
			}
		})
	}
}
