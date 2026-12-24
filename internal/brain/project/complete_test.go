package project

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// requestOf is the warehouse request frame of rows for the opcode op.
func requestOf(op byte, rows ...botwire.WarehouseRow) []byte {
	return botwire.EncodeWarehouseRequest(op, rows)
}

// chainBot is a bot carrying the whole chain of the margin project, the scroll too.
func chainBot() []botclient.Item {
	return []botclient.Item{adena(5000), scrollOf(15, scProd), stack(10, matA, 1), stack(11, matB, 1), stack(12, gem, 2)}
}

// TestQueueDeposits is the project's request while it collects: the carried stock deposited, a look
// first while the private warehouse is unknown, as many rows as the adena pays the fee for.
func TestQueueDeposits(t *testing.T) {
	items := []botclient.Item{adena(5000), scrollOf(15, scProd), stack(10, matA, 1), stack(12, gem, 1)}
	row := func(obj, tmpl, n int32) botwire.WarehouseRow {
		return botwire.WarehouseRow{Object: obj, Item: tmpl, Count: n}
	}
	tests := []struct {
		name  string
		items []botclient.Item
		know  bool
		want  [][]byte // the frames the request sends: the deposit, if any
	}{
		{name: "a look and the deposit", items: items, want: [][]byte{requestOf(byte(opcode.GameClientSendWarehouseDeposit), row(10, matA, 1), row(12, gem, 1), row(15, scProd, 1))}},
		{name: "the warehouse known: the deposit alone", items: items, know: true, want: [][]byte{requestOf(byte(opcode.GameClientSendWarehouseDeposit), row(10, matA, 1), row(12, gem, 1), row(15, scProd, 1))}},
		{name: "the fees pay two rows", items: append([]botclient.Item{adena(2*warehouseFee + 29)}, items[1:]...), know: true, want: [][]byte{requestOf(byte(opcode.GameClientSendWarehouseDeposit), row(10, matA, 1), row(12, gem, 1))}},
		{name: "no adena for a row: a look alone", items: append([]botclient.Item{adena(29)}, items[1:]...)},
		{name: "nothing carried: a look alone", items: []botclient.Item{adena(5000)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := open(t, rProd, prod, nil, tt.items...)
			r.keeperInSight()
			if tt.know {
				r.know()
			}
			r.pj.Arrived()
			r.pj.Queue(at(time.Hour))
			if r.pj.due {
				t.Error("the due open is not spent")
			}
			started := r.wh.Running() && r.wh.From() == warehouse.SourceProject
			if wantStart := tt.know && len(tt.want) > 0 || !tt.know; started != wantStart {
				t.Fatalf("started %v, want %v", started, wantStart)
			}
			if !started {
				return
			}
			a, ok := r.drive(at(time.Hour))
			if len(tt.want) == 0 {
				if ok {
					t.Fatalf("a look sent %v, want no request", a.Kind())
				}
				return
			}
			if !ok || string(a.Payload()) != string(tt.want[0]) {
				t.Fatalf("deposit %x %v, want %x", a.Payload(), ok, tt.want[0])
			}
		})
	}
}

// TestQueueHolds starts nothing while the request is not the project's to make: not due, a request
// running or queued ahead, the open not due, the shop's visit, no project, no keeper. A due open that
// is spent on no project, or on a missing keeper, is not asked again.
func TestQueueHolds(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		spent bool // the due is spent without a request
	}{
		{name: "not due", setup: func(r *rig) { r.pj.due = false }},
		{name: "a request running", setup: func(r *rig) {
			r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, at(time.Hour))
		}},
		{name: "the open is not due", setup: func(r *rig) {
			r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, at(time.Hour))
			r.drive(at(time.Hour))
		}},
		{name: "no project", setup: func(r *rig) { r.book.SetOpen(botclient.Project{}) }, spent: true},
		{name: "the option off", setup: func(r *rig) { r.p.Project.Enabled = false }, spent: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
			r.keeperInSight()
			r.pj.Arrived()
			tt.setup(r)
			from, running, was := r.wh.From(), r.wh.Running(), r.pj.due
			r.pj.Queue(at(time.Hour + 5*time.Second))
			if want := was && !tt.spent; r.pj.due != want {
				t.Fatalf("due %v after the hold, want %v: a hold keeps the open for the next try", r.pj.due, want)
			}
			if r.wh.Running() != running || r.wh.From() != from || r.wh.Running() && r.wh.From() == warehouse.SourceProject {
				t.Fatalf("the project's request started: running %v from %v", r.wh.Running(), r.wh.From())
			}
		})
	}
}

// TestQueueNoKeeper spends the due open on a map with no warehouse keeper.
func TestQueueNoKeeper(t *testing.T) {
	dp := datapackOf()
	dp.Spawnlist.Makers[0].Spawns = dp.Spawnlist.Makers[0].Spawns[:1]
	r := newRigDP(t, dp, &botclient.Project{Recipe: rProd, Product: prod}, nil, adena(5000), scrollOf(15, scProd))
	r.pj.Arrived()
	r.pj.Queue(at(time.Hour))
	if r.pj.due || r.wh.Running() {
		t.Fatalf("due %v running %v, want the open spent and no request", r.pj.due, r.wh.Running())
	}
}

// TestQueueSpends is the due open: spent when the project has no scroll to keep, kept when a request
// holds it off.
func TestQueueSpends(t *testing.T) {
	r := newRig(t, nil, nil, adena(5000))
	r.keeperInSight()
	r.pj.Arrived()
	r.pj.Queue(at(time.Hour))
	if r.pj.due || r.wh.Running() {
		t.Fatalf("due %v running %v, want the open spent on no project", r.pj.due, r.wh.Running())
	}
	r = open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r.pj.Arrived()
	r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, at(time.Hour))
	r.pj.Queue(at(time.Hour))
	if !r.pj.due {
		t.Error("a due open was spent while a request ran")
	}
}

// TestQueueUnlinked asks again at once after a keeper that links no private warehouse.
func TestQueueUnlinked(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r.keeperInSight()
	r.pj.Unlinked(at(time.Hour))
	if !r.wh.Running() || r.wh.From() != warehouse.SourceProject {
		t.Fatalf("running %v from %v, want the project's request at the next keeper", r.wh.Running(), r.wh.From())
	}
}

// completeAtWorkshop is a bot carrying the stored chain's scroll in the warehouse and the chain's rest
// on it, a workshop of the board listing recipes.
func completeAtWorkshop(t *testing.T, listed ...int32) *rig {
	t.Helper()
	r := open(t, rProd, prod, nil, adena(5000), stack(10, matA, 1), stack(11, matB, 1), stack(12, gem, 1))
	r.workshop(0x7001, 100, 99, listed...)
	r.keeperInSight()
	r.know(stored(900, scProd, 1), stored(901, gem, 1), stored(902, matA, 4))
	return r
}

// TestQueueWithdraws is a complete project's withdrawal: from the keeper to a known workshop that
// lists every step, taking from the warehouse the scroll and what the carried stock lacks; nothing to
// withdraw starts nothing; a workshop that lists no step leaves the stock in the warehouse and
// deposits again.
func TestQueueWithdraws(t *testing.T) {
	r := completeAtWorkshop(t, rProd, rMid)
	if !r.pj.Complete() || !r.pj.workable(at(time.Hour)) {
		t.Fatal("the chain is not complete at a workshop that lists its steps")
	}
	r.pj.Arrived()
	r.pj.Queue(at(time.Hour))
	if !r.wh.Running() || r.wh.From() != warehouse.SourceProject {
		t.Fatalf("running %v from %v, want the project's withdrawal", r.wh.Running(), r.wh.From())
	}
	a, ok := r.drive(at(time.Hour), stored(900, scProd, 1), stored(901, gem, 1), stored(902, matA, 4))
	want := requestOf(byte(opcode.GameClientSendWarehouseWithdraw), botwire.WarehouseRow{Object: 900, Item: scProd, Count: 1}, botwire.WarehouseRow{Object: 901, Item: gem, Count: 1})
	if !ok || string(a.Payload()) != string(want) {
		t.Fatalf("withdrawal %x %v, want the scroll and the gem %x", a.Payload(), ok, want)
	}
	if r.pj.more {
		t.Error("a withdrawal that fits is by steps")
	}
	// A workshop that lists no step is none to order at: the stock waits and the carried stock goes back.
	r = completeAtWorkshop(t, rShirt)
	r.pj.Arrived()
	if r.pj.workable(at(time.Hour)) {
		t.Fatal("a workshop that lists no step of the chain is workable")
	}
	r.pj.Queue(at(time.Hour))
	if r.wh.Running() && r.wh.From() == warehouse.SourceProject {
		a, ok := r.drive(at(time.Hour), stored(900, scProd, 1), stored(901, gem, 1), stored(902, matA, 4))
		if !ok || a.Kind() != botclient.ActWarehouseDeposit {
			t.Fatalf("request %v %v, want the carried stock deposited", a.Kind(), ok)
		}
	}
}

// TestWorkable is when a complete project goes to a workshop: one known listing every step (it is
// orderable), or none but a board workshop of the bot's town that could register the scroll and lists
// every other step (the hand-over); a project that is not complete, or a clan member's, goes nowhere.
func TestWorkable(t *testing.T) {
	now := at(time.Hour)
	tests := []struct {
		name      string
		listed    []int32
		workable  bool
		orderable bool
	}{
		{name: "a workshop that lists every step", listed: []int32{rProd, rMid}, workable: true, orderable: true},
		{name: "a workshop that lists every step but the scroll's recipe", listed: []int32{rMid}, workable: true},
		{name: "a workshop that lists a step of none", listed: []int32{rShirt}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := completeAtWorkshop(t, tt.listed...)
			inv, stock := r.mk.ChainStock()
			if got := r.pj.workable(now); got != tt.workable {
				t.Errorf("workable = %v, want %v", got, tt.workable)
			}
			if got := r.pj.Orderable(inv, stock, now); got != tt.orderable {
				t.Errorf("Orderable = %v, want %v", got, tt.orderable)
			}
		})
	}
	t.Run("not complete", func(t *testing.T) {
		r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
		r.workshop(0x7001, 100, 99, rProd, rMid)
		if r.pj.workable(now) {
			t.Error("a project short of its chain is workable")
		}
	})
	t.Run("a clan member's", func(t *testing.T) {
		r := completeAtWorkshop(t, rProd, rMid)
		r.useClan()
		if r.pj.workable(now) {
			t.Error("a clan member's project goes to a workshop")
		}
	})
	t.Run("the option off", func(t *testing.T) {
		r := completeAtWorkshop(t, rProd, rMid)
		inv, stock := r.mk.ChainStock()
		r.p.Project.Enabled = false
		if r.pj.Orderable(inv, stock, now) || r.pj.WorkshopOrder(r.mk.KnownWorkshops(now), inv, stock) {
			t.Error("an option that is off orders at a workshop")
		}
	})
}

// TestWorkshopOrderNeedsCover is the order's cover: a workshop that lists every step counts only when
// the stock covers the chain but adena.
func TestWorkshopOrderNeedsCover(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000))
	r.workshop(0x7001, 100, 99, rProd, rMid)
	ws := r.mk.KnownWorkshops(at(time.Hour))
	full := map[int32]int64{scProd: 1, matA: 1, matB: 1, gem: 2}
	if !r.pj.WorkshopOrder(ws, full, nil) {
		t.Error("a stock that covers the chain is no order")
	}
	if r.pj.WorkshopOrder(ws, map[int32]int64{scProd: 1, matA: 1, matB: 1, gem: 1}, nil) {
		t.Error("a stock a gem short is an order")
	}
	if r.pj.WorkshopOrder(nil, full, nil) {
		t.Error("an order with no workshop")
	}
}

// TestWithdrawSteps is what the withdrawal takes: the scroll when it is not carried, what the chain
// takes from the warehouse; by steps, bottom-up, once the whole would put the bot in the half-speed
// band, which sets more; a first step too heavy alone goes as far as its rows keep the bot out of it.
func TestWithdrawSteps(t *testing.T) {
	stock := []botclient.WarehouseItem{stored(900, scProd, 1), stored(901, matA, 1), stored(902, matB, 1), stored(903, gem, 2)}
	tests := []struct {
		name    string
		maxLoad int32
		want    []int32 // the objects withdrawn
		more    bool
	}{
		{name: "light enough: the whole chain", maxLoad: 1000, want: []int32{900, 901, 902, 903}},
		{name: "the band stops the top step", maxLoad: 6, want: []int32{900, 901, 902}, more: true},
		{name: "the first step is too heavy alone", maxLoad: 4, want: []int32{900, 901}, more: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := open(t, rProd, prod, nil, adena(5000))
			r.keeperInSight()
			r.know(stock...)
			r.w.Self.Load, r.w.Self.MaxLoad = 0, tt.maxLoad
			rows := r.pj.withdraw()
			var got []int32
			for _, row := range rows {
				got = append(got, row.Object)
			}
			if !slices.Equal(got, tt.want) || r.pj.more != tt.more {
				t.Fatalf("withdrew objects %v more %v, want %v and %v", got, r.pj.more, tt.want, tt.more)
			}
		})
	}
	t.Run("the scroll carried: the chain's rest", func(t *testing.T) {
		r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd), stack(10, matA, 1))
		r.keeperInSight()
		r.know(stored(901, matA, 1), stored(902, matB, 1), stored(903, gem, 2))
		r.w.Self.MaxLoad = 1000
		var got []int32
		for _, row := range r.pj.withdraw() {
			got = append(got, row.TemplateID)
		}
		if !slices.Equal(got, []int32{matB, gem}) {
			t.Fatalf("withdrew %v, want the matB and the gems: the scroll and a matA are carried", got)
		}
	})
	t.Run("a chain the stock does not cover", func(t *testing.T) {
		r := open(t, rProd, prod, nil, adena(5000))
		r.keeperInSight()
		r.know(stored(900, scProd, 1))
		if rows := r.pj.withdraw(); rows != nil {
			t.Fatalf("withdrew %v from a stock that does not cover the chain", rows)
		}
	})
}

// TestMore is the market's question as a workshop visit ends: steps still stored make the next
// withdrawal due and free the owner; none leave things as they are.
func TestMore(t *testing.T) {
	r := open(t, rProd, prod, nil)
	if r.pj.More() || r.pj.due {
		t.Fatal("More answered with no step left")
	}
	r.pj.more = true
	if !r.pj.More() || !r.pj.due {
		t.Fatalf("More = false, due %v, want the next withdrawal due", r.pj.due)
	}
	r.pj.due = false
	r.book.SetOpen(botclient.Project{})
	if r.pj.More() || r.pj.due {
		t.Error("More answered for a project that ended")
	}
}

// TestClanRows are the rows the member's visit deposits for the project: the carried stock, once
// it covers the chain or a withdrawal by steps is under way.
func TestClanRows(t *testing.T) {
	complete := append(chainBot(), stack(13, shirt, 1))
	tests := []struct {
		name  string
		items []botclient.Item
		setup func(r *rig)
		want  []int32
	}{
		{name: "the carried stock covers the chain", items: complete, want: []int32{scProd, matA, matB, gem}},
		{name: "short of the chain", items: chainBot()[:4]},
		{name: "short but stepping", items: chainBot()[:4], setup: func(r *rig) { r.pj.more = true }, want: []int32{scProd, matA, matB}},
		{name: "short with a clan deposit moved", items: chainBot()[:4], setup: func(r *rig) { r.pj.clanMoved = map[int32]int64{gem: 1} }, want: []int32{scProd, matA, matB}},
		{name: "stepping with nothing carried", items: []botclient.Item{adena(5000)}, setup: func(r *rig) { r.pj.more = true }},
		{name: "no crafter on the board", items: complete, setup: func(r *rig) { r.cfg.CraftBoard = botclient.NewCraftBoard() }},
		{name: "no project", items: complete, setup: func(r *rig) { r.book.SetOpen(botclient.Project{}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := open(t, rProd, prod, nil, tt.items...)
			r.useClan()
			if tt.setup != nil {
				tt.setup(r)
			}
			got := templatesOf(r.pj.ClanRows())
			slices.Sort(got)
			slices.Sort(tt.want)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("ClanRows %v, want %v", got, tt.want)
			}
		})
	}
}

// TestQueueForTheClan is a clan member's complete project: the whole stock withdrawn, so that the
// member's visit deposits it; the withdrawal's end makes the clan visit due.
func TestQueueForTheClan(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000))
	r.useClan()
	r.keeperInSight()
	r.know(stored(900, scProd, 1), stored(901, matA, 1), stored(902, matB, 1), stored(903, gem, 2))
	if !r.pj.forClan() {
		t.Fatal("the stored chain of a clan member is not the clan's")
	}
	r.pj.Arrived()
	r.pj.Queue(at(time.Hour))
	if !r.wh.Running() || r.wh.From() != warehouse.SourceProject || !r.pj.clanStep {
		t.Fatalf("running %v from %v clanStep %v, want the withdrawal for the clan", r.wh.Running(), r.wh.From(), r.pj.clanStep)
	}
	if rows := r.memberVisit(at(time.Hour)); len(rows.Deposit) != 0 || len(rows.Withdraw) != 0 {
		t.Fatalf("the member's visit asked %+v before the withdrawal ended", rows)
	}
	r.tick(at(time.Hour + time.Second))
	if !r.pj.clanStep {
		t.Fatal("the clan step ended with the withdrawal still under way")
	}
	r.drive(at(time.Hour), stored(900, scProd, 1), stored(901, matA, 1), stored(902, matB, 1), stored(903, gem, 2))
	r.wh.CancelPrivate()
	r.tick(at(time.Hour + 10*time.Second))
	if r.pj.clanStep {
		t.Error("the clan step is still set after the withdrawal ended")
	}
	r.carry(chainBot()...)
	if rows := r.memberVisit(at(2 * time.Hour)); len(rows.Deposit) == 0 {
		t.Error("the member's visit is not due after the withdrawal ended")
	}
}
