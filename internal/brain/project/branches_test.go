package project

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang/shared/opcode"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The extra recipes of the gap tests: rProd2 makes a second margin project from a matA, rAlt a second
// recipe of the mid scroll at a high level, rHigh a level four recipe of shirt's grade.
const (
	rProd2, rAlt, rHigh int32 = 17, 15, 16
	scProd2, scHigh     int32 = 1106, 1105
	prod2               int32 = 7021
)

// withRecipes is the cast with the extra recipes and the items they name.
func withRecipes() *datapack.Datapack {
	dp := datapackOf()
	for id, price := range map[int32]int32{prod2: 300000, scProd2: 80000, scHigh: 70000} {
		dp.Items[id] = datapack.Item{ID: id, Price: price, Weight: 1}
		dp.Prices[id] = price
	}
	dp.Grades[prod2] = 1
	dp.Grades[shirt] = 1
	dp.Recipes[rProd2] = datapack.Recipe{ID: rProd2, ScrollID: scProd2, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: matA, Count: 1}}, Product: datapack.Ingredient{ItemID: prod2, Count: 1}}
	dp.Recipes[rAlt] = datapack.Recipe{ID: rAlt, ScrollID: scMid, Level: 4, MPCost: 10, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: matB, Count: 1}}, Product: datapack.Ingredient{ItemID: mid, Count: 1}}
	dp.Recipes[rHigh] = datapack.Recipe{ID: rHigh, ScrollID: scHigh, Level: 4, MPCost: 10, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: matB, Count: 1}}, Product: datapack.Ingredient{ItemID: shirt, Count: 1}}
	return dp
}

// withAdena is the cast whose mid costs adena too: a lack that is never bought, hunted or kept.
func withAdena() *datapack.Datapack {
	dp := datapackOf()
	r := dp.Recipes[rMid]
	r.Materials = append(slices.Clone(r.Materials), datapack.Ingredient{ItemID: adenaID, Count: 50})
	dp.Recipes[rMid] = r
	return dp
}

// TestTickStartRecord is the project a tick starts: the recipe, its product and when it started; of two
// scrolls the better value.
func TestTickStartRecord(t *testing.T) {
	r := newRigDP(t, withRecipes(), nil, nil, adena(5000), scrollOf(15, scProd), scrollOf(16, scProd2))
	r.tick(at(5 * time.Second))
	if o := r.book.Open(); o.Recipe != rProd || o.Product != prod || !o.Started.Equal(at(5*time.Second)) {
		t.Fatalf("open %+v, want the better recipe %d making %d from the tick's time", o, rProd, prod)
	}
	r = newRigDP(t, withRecipes(), &botclient.Project{Recipe: rProd2, Product: prod2, Started: t0}, nil, adena(5000), scrollOf(15, scProd), scrollOf(16, scProd2))
	r.tick(at(5 * time.Second))
	if r.opened() != rProd {
		t.Fatalf("open %d, want the better one to replace the open", r.opened())
	}
}

// TestTickDropped is that an abandoned recipe starts no project again.
func TestTickDropped(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r.pj.Abandon()
	r.tick(at(time.Second))
	if r.opened() != 0 {
		t.Fatalf("open %d, want no project of an abandoned recipe", r.opened())
	}
}

// TestEndForgets is what an ended project forgets: the clan deposit's tally, the hand-over of its
// scroll, the plan.
func TestEndForgets(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r.tick(at(time.Second))
	r.pj.clanMoved = map[int32]int64{gem: 1}
	r.tr.Hand().ID, r.tr.Hand().Handed = 7, rProd
	r.pj.End("done")
	if r.pj.clanMoved != nil || r.tr.Hand().ID != 0 || r.tr.Hand().Handed != 0 || r.pj.planFor != 0 {
		t.Fatalf("an ended project keeps moved %v, hand-over %+v, plan for %d", r.pj.clanMoved, r.tr.Hand(), r.pj.planFor)
	}
}

// TestMarginPrices is the chain's margin when its materials cost adena (one each) and its product makes
// several.
func TestMarginPrices(t *testing.T) {
	r := newRigDP(t, withAdena(), nil, nil, adena(5000))
	if got, ok := r.pj.margin(rProd); !ok || got != 500000-100-50-50-600 {
		t.Fatalf("margin = %d, %v, want the adena counted at one", got, ok)
	}
	dp := datapackOf()
	pr := dp.Recipes[rProd]
	pr.Product.Count = 2
	dp.Recipes[rProd] = pr
	r = newRigDP(t, dp, nil, nil, adena(5000))
	if got, ok := r.pj.margin(rProd); !ok || got != 2*500000-100-50-600 {
		t.Fatalf("margin = %d, %v, want the product's count in", got, ok)
	}
}

// TestAdenaIsNoMaterial is that a chain that costs adena keeps, hunts, lacks and orders without it.
func TestAdenaIsNoMaterial(t *testing.T) {
	r := newRigDP(t, withAdena(), &botclient.Project{Recipe: rProd, Product: prod, Started: t0}, nil, adena(10), scrollOf(15, scProd))
	if r.pj.Keeps(adenaID) || r.pj.KeepSet()[adenaID] {
		t.Error("the project keeps adena")
	}
	r.workshop(0x7001, 100, 99, rMid)
	r.tick(at(time.Second))
	if r.pj.Hunt()[adenaID] {
		t.Error("the project hunts adena")
	}
	r.keeperInSight()
	r.know()
	r.tick(at(2 * time.Second))
	for _, sold := range []bool{true, false} {
		for _, row := range r.pj.Lacks(sold) {
			if row.Item == adenaID {
				t.Errorf("Lacks(%v) holds adena", sold)
			}
		}
	}
	// An order lacking nothing but adena is one: the workshop takes it from the customer.
	r.carry(adena(10), scrollOf(15, scProd), stack(10, matA, 1), stack(11, matB, 1), stack(12, gem, 2))
	r.w.Apply(botclient.CharInfo{ObjectID: 0x7002, Name: "crafter", Pos: Point{X: 50}, StoreType: botclient.StoreTypeManufacture}, t0)
	r.mk.Order(botclient.RecipeShopSellList{CrafterID: 0x7002, MaxMP: 500, Offered: []botclient.WorkshopOffer{{RecipeID: rProd, Cost: 10}, {RecipeID: rMid, Cost: 10}}}, at(3*time.Second))
	inv, stock := r.mk.ChainStock()
	if !r.pj.WorkshopOrder(r.mk.KnownWorkshops(at(4*time.Second)), inv, stock) {
		t.Error("a chain lacking only adena is no order")
	}
}

// TestLostHolds is that a scroll is not lost while the warehouse answers or a hand-over holds it.
func TestLostHolds(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000))
	r.keeperInSight()
	r.know()
	if !r.pj.lost() {
		t.Fatal("a scroll neither carried nor stored is not lost")
	}
	r.tr.Hand().Handed = rProd
	if r.pj.lost() {
		t.Error("a scroll the workshop holds is lost")
	}
	r.tr.Hand().Handed = 0
	r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, at(time.Hour))
	if !r.wh.Running() || r.pj.lost() {
		t.Errorf("running %v, lost %v: a request under way may still carry the scroll", r.wh.Running(), r.pj.lost())
	}
}

// TestLacksNet is the lacks net of what came since the plan, and of the carried stock at the plan.
func TestLacksNet(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd), stack(10, matA, 1), stack(12, gem, 1))
	r.workshop(0x7001, 100, 99, rMid)
	r.keeperInSight()
	r.know()
	r.tick(at(time.Second))
	if got := r.pj.Lacks(false); len(got) != 2 || got[0].Count != 1 || got[1].Count != 1 {
		t.Fatalf("lacks %v with a matA and a gem carried, want a matB and a gem", got)
	}
	r.carry(adena(5000), scrollOf(15, scProd), stack(12, gem, 0))
	if got := r.pj.Lacks(false); len(got) != 2 || got[1].Count != 1 || got[0].Count != 1 {
		t.Fatalf("lacks %v after a gem was spent, want them as planned", got)
	}
}

// TestLacksStale is that no lack holds for a project the plan was not made for, and that a map with no
// keeper has no private warehouse to wait for.
func TestLacksStale(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd), scrollOf(16, scProd2))
	r.workshop(0x7001, 100, 99, rMid)
	r.keeperInSight()
	r.know()
	r.tick(at(time.Second))
	if len(r.pj.Lacks(true)) == 0 {
		t.Fatal("no lacks to go stale")
	}
	r.book.SetOpen(botclient.Project{Recipe: rShirt, Product: shirt, Started: t0})
	if got := r.pj.Lacks(true); got != nil {
		t.Errorf("lacks %v for a project the plan was not made for", got)
	}
	dp := datapackOf()
	dp.Spawnlist.Makers[0].Spawns = dp.Spawnlist.Makers[0].Spawns[:1]
	r = newRigDP(t, dp, &botclient.Project{Recipe: rProd, Product: prod, Started: t0}, nil, adena(5000), scrollOf(15, scProd))
	r.workshop(0x7001, 100, 99, rMid)
	r.tick(at(time.Second))
	if got := r.pj.Lacks(true); len(got) != 1 || got[0].Item != matA {
		t.Errorf("lacks %v with no keeper, want the matA: no warehouse may hold it", got)
	}
}

// TestPlanForNewProject plans again at once when the open project changed inside the replan window, and
// clears the plan of no project.
func TestPlanForNewProject(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r.tick(at(time.Second))
	if r.pj.planFor != rProd {
		t.Fatalf("planned for %d", r.pj.planFor)
	}
	r.book.SetOpen(botclient.Project{Recipe: rShirt, Product: shirt, Started: t0})
	r.pj.plan(at(2 * time.Second))
	if r.pj.planFor != rShirt {
		t.Errorf("planned for %d, want the new project's within the window", r.pj.planFor)
	}
	r.book.SetOpen(botclient.Project{})
	r.pj.plan(at(3 * time.Second))
	if r.pj.planFor != 0 || r.pj.nextPlan != (time.Time{}) || r.pj.lacks != nil {
		t.Errorf("plan %d %v %v kept with no project", r.pj.planFor, r.pj.nextPlan, r.pj.lacks)
	}
}

// TestQueueHoldsDue is that a hold keeps the due open for the next try.
func TestQueueHoldsDue(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r.keeperInSight()
	r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, at(time.Hour))
	r.drive(at(time.Hour))
	r.pj.Arrived()
	r.pj.Queue(at(time.Hour + 5*time.Second))
	if !r.pj.due || r.wh.Running() {
		t.Fatalf("due %v running %v, want the open kept inside the gap", r.pj.due, r.wh.Running())
	}
	r.pj.Queue(at(time.Hour + 10*time.Minute))
	if r.pj.due || !r.wh.Running() {
		t.Fatalf("due %v running %v, want the request started once the gap is over", r.pj.due, r.wh.Running())
	}
}

// TestQueueRowCap is the most rows a deposit carries, and that a stale step flag is cleared by it.
func TestQueueRowCap(t *testing.T) {
	items := []botclient.Item{adena(1000000), scrollOf(2, scProd)}
	for i := range int32(warehouseMaxRows + 5) {
		items = append(items, stack(100+i, matA, 1))
	}
	r := open(t, rProd, prod, nil, items...)
	r.keeperInSight()
	r.know()
	r.pj.more = true
	r.pj.Arrived()
	r.pj.Queue(at(time.Hour))
	a, ok := r.drive(at(time.Hour))
	if !ok || a.Kind() != botclient.ActWarehouseDeposit {
		t.Fatalf("no deposit: %v %v", a.Kind(), ok)
	}
	if want := len(requestOf(byte(opcode.GameClientSendWarehouseDeposit), make([]botwire.WarehouseRow, warehouseMaxRows)...)); len(a.Payload()) != want {
		t.Errorf("deposit of %d bytes, want the %d of the cap %d rows", len(a.Payload()), want, warehouseMaxRows)
	}
	if r.pj.more {
		t.Error("a collecting visit left the steps due")
	}
}

// TestWithdrawStale is that a withdrawal starts from no steps due and counts what a clan deposit moved.
func TestWithdrawStale(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000))
	r.keeperInSight()
	r.know(stored(900, scProd, 1), stored(901, matA, 1), stored(902, matB, 1), stored(903, gem, 2))
	r.pj.more = true
	rows := r.pj.withdraw()
	if r.pj.more || len(rows) != 4 {
		t.Fatalf("more %v rows %v, want the whole chain and no step due", r.pj.more, rows)
	}
	r.pj.clanMoved = map[int32]int64{scProd: 1}
	for _, row := range r.pj.withdraw() {
		if row.TemplateID == scProd {
			t.Error("the scroll a clan deposit moved is withdrawn again")
		}
	}
}

// TestClanToLater is a later deposit of a withdrawal by steps: no scroll in it, steps due, the next
// withdrawal is due; and the order it posts has its materials in.
func TestClanToLater(t *testing.T) {
	r := clanAsked(t, chainBot()[:4]...)
	r.pj.ClanTo(map[int32]int64{matA: 1, matB: 1})
	if !r.pj.due {
		t.Error("a later step's deposit does not make the next withdrawal due")
	}
	r = clanAsked(t, chainBot()...)
	r.pj.more = false
	r.pj.ClanTo(map[int32]int64{scProd: 1, matA: 1, matB: 1, gem: 2})
	orders := r.cfg.CraftBoard.Orders(memberClan, at(time.Hour))
	if len(orders) != 1 || orders[0].State != botclient.OrderMaterialsIn || orders[0].Count != 1 || orders[0].Product != prod {
		t.Fatalf("orders %+v, want one of the product with its materials in", orders)
	}
}

// TestSaleRecipes is the recipe a scroll that teaches two is sold as, the levels it asks of a workshop
// and the wants that name it.
func TestSaleRecipes(t *testing.T) {
	scroll := []botclient.Item{adena(5000), scrollOf(10, scMid)}
	tests := []struct {
		name   string
		items  []botclient.Item
		setup  func(r *rig)
		posted bool
		recipe int32
		price  int32
		to     []int32
	}{
		{name: "the lowest recipe of a scroll", items: scroll, setup: func(r *rig) { r.workshop(shopA, 100, 1, rShirt) }, posted: true, recipe: rMid, price: 40000, to: []int32{shopA}},
		{name: "a workshop at the lowest level of its recipes", items: scroll, setup: func(r *rig) { r.workshop(shopA, 100, 1, rShirt) }, posted: true, recipe: rMid, price: 40000, to: []int32{shopA}},
		{name: "a level four scroll to a level three workshop", items: []botclient.Item{adena(5000), scrollOf(10, scHigh)}, setup: func(r *rig) { r.workshop(shopA, 100, 3, rShirt) }, posted: true, recipe: rHigh, price: 70000, to: []int32{shopA}},
		{name: "a level four scroll to a level two workshop", items: []botclient.Item{adena(5000), scrollOf(10, scHigh)}, setup: func(r *rig) { r.workshop(shopA, 100, 2, rShirt) }},
		{name: "a workshop listed twice", items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.workshop(shopA, 1500, 1, rShirt)
		}, posted: true, recipe: rMid, price: 40000, to: []int32{shopA}},
		{name: "the owners sorted", items: scroll, setup: func(r *rig) {
			r.workshop(shopB, 100, 1, rShirt)
			r.workshop(shopA, 1500, 1, rShirt)
		}, posted: true, recipe: rMid, price: 40000, to: []int32{shopA, shopB}},
		{name: "the bot's own roster entry", items: scroll, setup: func(r *rig) { r.rosterOf(selfID, 0, 1, nil, nil) }},
		{name: "a want of another item", items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(gem, 99000)})
		}, posted: true, recipe: rMid, price: 40000, to: []int32{shopA}},
		{name: "the highest of a workshop's wants", items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000), want(scMid, 60000), want(scMid, 50000)})
		}, posted: true, recipe: rMid, price: 60000, to: []int32{shopA}},
		{name: "a want over the price field", items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 1<<40)})
		}, posted: true, recipe: rMid, price: math.MaxInt32, to: []int32{shopA}},
		{name: "the wanting workshop only", items: scroll, setup: func(r *rig) {
			r.workshop(shopA, 100, 1, rShirt)
			r.workshop(shopB, 1500, 1, rShirt)
			r.board().SetWants(shopB, []botclient.WantPiece{want(scMid, 55000)})
		}, posted: true, recipe: rMid, price: 55000, to: []int32{shopB}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRigDP(t, withRecipes(), nil, nil, tt.items...)
			tt.setup(r)
			r.armPost()
			now := at(time.Minute)
			if got := r.pj.PostScrollSale(now); got != tt.posted {
				t.Fatalf("PostScrollSale = %v, want %v", got, tt.posted)
			}
			if !tt.posted {
				return
			}
			got := r.mk.Board(now).Handovers()
			if len(got) != 1 || got[0].Recipe() != tt.recipe || got[0].Price() != tt.price || !slices.Equal(got[0].Crafters(), tt.to) {
				t.Fatalf("hand-overs %+v, want recipe %d at %d to %v", got, tt.recipe, tt.price, tt.to)
			}
		})
	}
}

// TestHandoverOrderKinds is that only a priced sale of a shot recipe goes first, and the rest keep the
// board's order whatever their number.
func TestHandoverOrderKinds(t *testing.T) {
	r := newRig(t, nil, nil, adena(5000))
	r.shotsOn()
	board := r.board()
	board.PostHandover(0x100, rShot, 0, []int32{shopA}, 0, t0)
	for i := range int32(14) {
		board.PostHandover(0x200+i, rShirt, 0, []int32{shopA}, 9000, t0)
	}
	hs := r.mk.Board(t0).Handovers()
	before := make([]int, len(hs))
	for i, h := range hs {
		before[i] = h.ID()
	}
	var got []int
	for _, h := range r.pj.HandoverOrder(hs) {
		got = append(got, h.ID())
	}
	if !slices.Equal(got, before) {
		t.Fatalf("order %v, want the board's %v: a shot recipe with no price is no sale", got, before)
	}
	board.PostHandover(0x300, rShot, 0, []int32{shopA}, 60000, t0)
	hs = r.mk.Board(t0).Handovers()
	out := r.pj.HandoverOrder(hs)
	if out[0].Recipe() != rShot || out[0].Price() != 60000 {
		t.Fatalf("first %d at %d, want the shot recipe's sale", out[0].Recipe(), out[0].Price())
	}
	var rest, want []int
	for _, h := range out[1:] {
		rest = append(rest, h.ID())
	}
	for _, h := range hs {
		if h.Price() != 60000 {
			want = append(want, h.ID())
		}
	}
	if !slices.Equal(rest, want) {
		t.Fatalf("rest %v, want the board's %v", rest, want)
	}
	r.cfg.Travel = nil
	if got := r.pj.HandoverOrder(hs); len(got) != len(hs) {
		t.Fatalf("no travel map: %d hand-overs, want the board's %d", len(got), len(hs))
	}
}

// TestSaleTownNoRegistry is a sale town with no market board: none, and no panic.
func TestSaleTownNoRegistry(t *testing.T) {
	r := tripRig(t, 1000, nil, adena(5000), scrollOf(10, scMid))
	r.cfg.Market = nil
	if got := r.pj.SaleTown(at(time.Minute)); got != (Point{}) {
		t.Fatalf("SaleTown = %v with no board", got)
	}
}

// TestSaleTownCheapest is the cheapest fare of the towns that take the scroll.
func TestSaleTownCheapest(t *testing.T) {
	dp := townsDP(1000)
	maker := dp.Spawnlist.Makers[0]
	for _, g := range []struct {
		npc  int32
		at   int32
		dest int32
		fare int
	}{{30003, 2 * farX, 0, 1000}} {
		dp.NPCs[g.npc] = datapack.NPC{ID: g.npc, Type: "Gatekeeper"}
		maker.Spawns = append(maker.Spawns, datapack.Spawn{NPCID: g.npc, Positions: []datapack.Position{{X: g.at}}})
		dp.Teleports[int(g.npc)] = []travel.Teleport{{Kind: travel.KindStandard, PriceID: 57, PriceCount: g.fare, Location: location.Location{X: int(g.dest)}}}
	}
	// The home gatekeeper leads to the far town for 3000 and to the farthest for 1000.
	dp.Teleports[int(gateHome)] = []travel.Teleport{
		{Kind: travel.KindStandard, PriceID: 57, PriceCount: 3000, Location: location.Location{X: int(farX)}},
		{Kind: travel.KindStandard, PriceID: 57, PriceCount: 1000, Location: location.Location{X: int(2 * farX)}},
	}
	r := newRigDP(t, dp, nil, nil, adena(50000), scrollOf(10, scMid))
	st := status.New(status.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	r.pj.d.Trip = trip.New(trip.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Status: st})
	r.cfg.Market = botclient.NewStoreRegistry(r.tm.Towns(), nil, 5, 150)
	r.workshop(shopA, farX+100, 1, rShirt)
	r.workshop(shopB, 2*farX+100, 1, rShirt)
	if got := r.pj.SaleTown(at(time.Minute)); got != (Point{X: 2 * farX}) {
		t.Fatalf("SaleTown = %v, want the farthest town: its fare is the cheapest", got)
	}
}
