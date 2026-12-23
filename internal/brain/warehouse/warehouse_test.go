package warehouse

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// privLook is a private look at any keeper within 5000 of the origin.
var privLook = Request{Look: true, Reach: 5000}

// TestQueueOrder holds the private request queue's fixed order (#783,
// docs/crafter-market.md section 1.1): of two sources queued the earlier is taken
// first, the other next, then none; ahead sees only earlier sources.
func TestQueueOrder(t *testing.T) {
	order := []Source{SourceLook, SourceStash, SourceValuables, SourceProject, SourceWorkshop}
	look, withdraw := Request{Look: true}, Request{Withdraw: []Row{{TemplateID: skins}}}
	for i, hi := range order {
		for _, lo := range order[i+1:] {
			var q Queue
			q.put(lo, withdraw)
			q.put(hi, look)
			if !q.ahead(lo) || q.ahead(hi) {
				t.Errorf("%d, %d queued: ahead(%d) %v ahead(%d) %v, want only the later one behind", hi, lo, lo, q.ahead(lo), hi, q.ahead(hi))
			}
			for _, want := range []Source{hi, lo} {
				if _, s, ok := q.take(); !ok || s != want {
					t.Fatalf("%d, %d queued: took %d %v, want %d", hi, lo, s, ok, want)
				}
			}
			if _, _, ok := q.take(); ok || q.pending() {
				t.Fatalf("%d, %d queued: a third request taken", hi, lo)
			}
		}
	}
	var q Queue
	q.put(SourceStash, look)
	if r, _, _ := q.take(); !r.Private {
		t.Error("a queued request is not private")
	}
	q.put(SourceStash, look)
	q.put(SourceStash, Request{})
	q.put(sources, look)
	if q.pending() {
		t.Fatal("an empty put, or a source past the last, left a request queued")
	}
}

// TestStartPrivate holds that one queued request runs at a time, the earlier
// source's first, the other's once it ends; and that a source whose request does not
// run leaves nothing queued, the earlier source's request running instead (the
// start-now contract).
func TestStartPrivate(t *testing.T) {
	r := newRig(t)
	r.keeperAt(objA, keeperA, 100)
	look, withdraw := privLook, Request{Withdraw: []Row{{TemplateID: skins}}, Reach: 5000}
	r.w.Put(SourceValuables, withdraw)
	if !r.w.StartPrivate(SourceLook, look, t0) || r.w.From() != SourceLook || !r.w.req.Look || !r.w.req.Private || !r.w.Running() {
		t.Fatalf("the look: from %d req %+v, want the look running", r.w.From(), r.w.req)
	}
	if r.w.start(t0) || r.w.From() != SourceLook {
		t.Fatal("a second start while the look runs")
	}
	r.w.end()
	if !r.w.start(t0) || r.w.From() != SourceValuables || len(r.w.req.Withdraw) != 1 || r.w.Pending() {
		t.Fatalf("after the look: from %d req %+v, want the withdrawal and nothing queued", r.w.From(), r.w.req)
	}
	// The stash queued behind a running request does not start, and is not kept.
	if r.w.StartPrivate(SourceStash, look, t0) || r.w.Ahead(SourceProject) {
		t.Fatal("the stash started while another request runs, or stayed queued")
	}
	if r.w.StartPrivate(SourceStash, Request{}, t0) {
		t.Fatal("an empty request started")
	}
	// The valuables' deposit marks its rows as it starts, and only then.
	var marked []Row
	r.w.end()
	r.w.d.Hooks.MarkDeposited = func(rows []Row) { marked = append(marked, rows...) }
	r.w.Put(SourceStash, privLook)
	deposit := Request{Deposit: []Row{{TemplateID: skins}}, Reach: 5000}
	r.world.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: item(object, skins, 5)}}}, t0)
	r.world.Self.Load = 0
	r.w.queue = Queue{}
	r.w.StartPrivate(SourceValuables, deposit, t0)
	if len(marked) != 1 || marked[0].TemplateID != skins {
		t.Errorf("marked %v, want the deposit's row", marked)
	}
}

// TestCancelPrivate holds that a private request is cancelled before its request
// went out, and not after, and a clan request never.
func TestCancelPrivate(t *testing.T) {
	r := newRig(t)
	r.keeperAt(objA, keeperA, 100)
	if r.w.CancelPrivate() {
		t.Fatal("cancelled with none running")
	}
	r.w.StartPrivate(SourceLook, privLook, t0)
	if !r.w.CancelPrivate() || r.w.Running() || !r.w.RetryAt().IsZero() {
		t.Fatalf("the look at the walk: running %v retry %v, want it ended with no retry time", r.w.Running(), r.w.RetryAt())
	}
	r.w.StartPrivate(SourceLook, privLook, t0)
	r.w.step = stepSent
	if r.w.CancelPrivate() || !r.w.Running() {
		t.Fatal("a request already sent was cancelled")
	}
	r.w.end()
	r.persona.Warehouse.Want = func(*botclient.World, Status, time.Time) Request { return Request{Look: true} }
	if !r.w.start(t0) || r.w.CancelPrivate() {
		t.Fatal("a clan request was cancelled, or none started")
	}
}

// TestOpenDue holds the pacing of the opens: a minute after the last, doubled per
// timeout in a row up to the cap, at once for the deposit after its own withdrawal.
func TestOpenDue(t *testing.T) {
	r := newRig(t)
	w := r.w
	if !w.OpenDue(t0) {
		t.Fatal("no open yet, and none is due")
	}
	w.openedAt = t0
	tests := []struct {
		timeouts int
		gap      time.Duration
	}{{0, time.Minute}, {1, 2 * time.Minute}, {2, 4 * time.Minute}, {4, 16 * time.Minute}, {5, 30 * time.Minute}, {9, 30 * time.Minute}}
	for _, tc := range tests {
		w.timeouts = tc.timeouts
		if w.OpenDue(t0.Add(tc.gap-time.Second)) || !w.OpenDue(t0.Add(tc.gap)) {
			t.Errorf("%d timeouts: open due before %v or not at it", tc.timeouts, tc.gap)
		}
	}
	w.exempt = true
	if !w.OpenDue(t0) {
		t.Error("the deposit after its own withdrawal waited")
	}
}

// TestPickRows holds the rows a request picks from a stock: want's order, counts no
// more than held, a row naming an object that object only, at most 80.
func TestPickRows(t *testing.T) {
	stocks := []stock{{1, skins, 10}, {2, skins, 5}, {3, ore, 7}, {4, ore, 0}}
	tests := []struct {
		name string
		want []Row
		rows []botwire.WarehouseRow
	}{
		{"all of a template", []Row{{TemplateID: skins}}, []botwire.WarehouseRow{{Object: 1, Item: skins, Count: 10}, {Object: 2, Item: skins, Count: 5}}},
		{"a count over two stacks", []Row{{TemplateID: skins, Count: 12}}, []botwire.WarehouseRow{{Object: 1, Item: skins, Count: 10}, {Object: 2, Item: skins, Count: 2}}},
		{"an object", []Row{{TemplateID: skins, Object: 2}}, []botwire.WarehouseRow{{Object: 2, Item: skins, Count: 5}}},
		{"an empty stack is skipped", []Row{{TemplateID: ore}}, []botwire.WarehouseRow{{Object: 3, Item: ore, Count: 7}}},
		{"want's order", []Row{{TemplateID: ore}, {TemplateID: skins, Object: 1}}, []botwire.WarehouseRow{{Object: 3, Item: ore, Count: 7}, {Object: 1, Item: skins, Count: 10}}},
		{"a template not held", []Row{{TemplateID: 9999}}, nil},
	}
	for _, tc := range tests {
		if got := pickRows(tc.want, stocks); !slices.Equal(got, tc.rows) {
			t.Errorf("%s: rows %v, want %v", tc.name, got, tc.rows)
		}
	}
	var many []stock
	for i := range int32(100) {
		many = append(many, stock{object + i, 3000 + i, 1})
	}
	var want []Row
	for i := range int32(100) {
		want = append(want, Row{TemplateID: 3000 + i})
	}
	if got := pickRows(want, many); len(got) != maxRows {
		t.Errorf("%d rows, want the most a request holds, %d", len(got), maxRows)
	}
}

// TestDepositRows holds the checks a deposit passes before its request: no open
// trade, a slot for each new kind while the contents are known, the fee on top of any
// adena deposited.
func TestDepositRows(t *testing.T) {
	stocks := []stock{{10, skins, 10}, {11, ore, 1}}
	tests := []struct {
		name  string
		edit  func(r *rig)
		rows  int
		want  Outcome
		msg   int32
		adena int32
	}{
		{name: "the rows and the fee", adena: 100, rows: 2},
		{name: "the fee of two rows short", adena: 59, want: botclient.WarehouseShort},
		{name: "adena deposited as well", adena: 100, rows: 2, edit: func(r *rig) { r.w.req.Deposit = append(r.w.req.Deposit, Row{TemplateID: adena}) }},
		{name: "an open trade", adena: 100, want: botclient.WarehouseRefused, msg: msgAlreadyTrading, edit: func(r *rig) { r.world.Trade.PartnerID = 5 }},
		{name: "nothing carried of the row", adena: 100, want: botclient.WarehouseNothing, edit: func(r *rig) { r.w.req.Deposit = []Row{{TemplateID: 9999}} }},
		{
			name: "the clan warehouse full", adena: 100, want: botclient.WarehouseFull,
			edit: func(r *rig) {
				r.w.status.Known = true
				for i := range int32(clanSlots) {
					r.w.status.Contents = append(r.w.status.Contents, botclient.WarehouseItem{TemplateID: 5000 + i, Count: 1})
				}
			},
		},
		{
			name: "full, a stack joined", adena: 100, rows: 1,
			edit: func(r *rig) {
				r.w.status.Known = true
				for i := range int32(clanSlots - 1) {
					r.w.status.Contents = append(r.w.status.Contents, botclient.WarehouseItem{TemplateID: 5000 + i, Count: 1})
				}
				r.w.status.Contents = append(r.w.status.Contents, botclient.WarehouseItem{TemplateID: skins, Count: 4})
				r.w.req.Deposit = []Row{{TemplateID: skins}, {TemplateID: ore}}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, item(100, adena, tc.adena))
			r.w.req = Request{Deposit: []Row{{TemplateID: skins}, {TemplateID: ore}}}
			if tc.edit != nil {
				tc.edit(r)
			}
			rows, o, msg := r.w.depositRows(stocks)
			if o != tc.want || msg != tc.msg || len(rows) != tc.rows {
				t.Errorf("rows %d outcome %d msg %d, want %d %d %d", len(rows), o, msg, tc.rows, tc.want, tc.msg)
			}
		})
	}
}

// TestPrivateDeposit plays one private deposit through: the keeper's click and talk,
// its page, the private link, the list, the request, the update that moves the rows.
// The sends are told to the errand as the kernel's send does.
func TestPrivateDeposit(t *testing.T) {
	r := newRig(t, item(100, adena, 1000), item(102, skins, 10))
	r.keeperAt(objA, keeperA, 100)
	var metered int
	r.w.d.Hooks.MarkDeposited = func([]Row) { metered++ }
	if !r.w.StartPrivate(SourceValuables, Request{Deposit: []Row{{TemplateID: skins}}, Reach: 1000}, t0) || metered != 1 {
		t.Fatal("the deposit did not start, or its rows were not marked")
	}
	if a, ok := r.rule(t0); !ok || a.Kind() != botclient.ActSelect || a.Object() != objA {
		t.Fatalf("first frame %v %v, want the click on the keeper", a.Kind(), ok)
	}
	r.world.Apply(botclient.MyTargetSelected{ObjectID: objA}, t0)
	a, ok := r.rule(t0)
	if !ok || a.Kind() != botclient.ActTalk {
		t.Fatalf("after the target %v %v, want the talk", a.Kind(), ok)
	}
	pg := page(objA, "DepositP", "WithdrawP 1", "DepositC")
	r.world.Apply(pg, t0)
	r.w.Event(pg, t0)
	at := t0.Add(2 * time.Second)
	a, ok = r.rule(at)
	if !ok || a.Kind() != botclient.ActBypass || string(a.Payload()) == "" || a.Object() != objA {
		t.Fatalf("on the page %v %v, want the private deposit link", a.Kind(), ok)
	}
	if r.w.step != stepOpening || !r.w.openedAt.Equal(at) {
		t.Fatalf("after the link: step %d openedAt %v, want opening at the send", r.w.step, r.w.openedAt)
	}
	// A clan list is not the private open's answer.
	list := botclient.WarehouseDepositList{Type: privateType, Items: []botclient.WarehouseItem{{ObjectID: 102, TemplateID: skins, Count: 10}}}
	clan := list
	clan.Type = clanType
	r.w.Event(clan, at)
	if r.w.step != stepOpening {
		t.Fatal("a clan list answered a private open")
	}
	r.w.Event(list, at)
	a, ok = r.rule(at)
	want := botwire.EncodeWarehouseRequest(0x31, []botwire.WarehouseRow{{Object: 102, Item: skins, Count: 10}})
	if !ok || a.Kind() != botclient.ActWarehouseDeposit || string(a.Payload()) != string(want) || a.Object() != objA {
		t.Fatalf("on the list %v %v %x, want the deposit request %x", a.Kind(), ok, a.Payload(), want)
	}
	// The wait for the answer: held, then the update ends it done.
	if _, ok := r.w.Step(at.Add(time.Second)); !ok || !r.w.Running() {
		t.Fatal("the request did not wait for its answer")
	}
	r.w.Event(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: item(102, skins, 10)}}}, at.Add(time.Second))
	if r.w.Running() || r.w.private.Deposit.Outcome != botclient.WarehouseDone || len(r.w.private.Deposit.Rows) != 1 {
		t.Fatalf("after the update: running %v deposit %+v, want done with its row", r.w.Running(), r.w.private.Deposit)
	}
	if r.w.stashed.Outcome != botclient.WarehouseNone {
		t.Error("a valuables deposit is the stash's result")
	}
}

// TestTimeout holds a request the server never answers: the wait ends in a timeout
// that ends the request, holds the next open off a minute and doubles its gap.
func TestTimeout(t *testing.T) {
	r := newRig(t, item(100, adena, 1000), item(102, skins, 10))
	r.keeperAt(objA, keeperA, 100)
	r.w.StartPrivate(SourceLook, privLook, t0)
	r.w.step = stepOpening
	r.w.v.Await(t0.Add(replyTimeout))
	if a, ok := r.w.Step(t0.Add(replyTimeout - time.Second)); !ok || a.Kind() != 0 {
		t.Fatal("the open's wait ended early")
	}
	at := t0.Add(replyTimeout)
	if a, ok := r.w.Step(at); ok || a.Kind() != 0 || r.w.Running() {
		t.Fatalf("the unanswered open: %v %v running %v, want it ended", a.Kind(), ok, r.w.Running())
	}
	if r.w.timeouts != 1 || !r.w.RetryAt().Equal(at.Add(openGap)) || r.w.private.Withdraw.Outcome != botclient.WarehouseTimeout {
		t.Errorf("timeouts %d retry %v withdraw %+v, want one, a minute on, the timeout", r.w.timeouts, r.w.RetryAt(), r.w.private.Withdraw)
	}
}

// TestMessages holds the system messages that end an open or a request: the empty
// warehouse is no failure and its contents are known; a refusal ends it refused; one
// that answers nothing asked is none of its.
func TestMessages(t *testing.T) {
	start := func(req Request, step step) *rig {
		r := newRig(t, item(100, adena, 1000), item(102, skins, 10))
		r.keeperAt(objA, keeperA, 100)
		req.Reach = 5000
		r.w.Put(SourceStash, req)
		if !r.w.start(t0) {
			t.Fatal("no request started")
		}
		r.w.step = step
		return r
	}
	t.Run("empty", func(t *testing.T) {
		r := start(Request{Withdraw: []Row{{TemplateID: skins}}}, stepOpening)
		r.w.timeouts = 2
		r.w.Event(botclient.SystemMessage{ID: msgNoItemDepositedInW}, t0)
		if r.w.Running() || r.w.timeouts != 0 || !r.w.private.Known || r.w.private.Withdraw.Outcome != botclient.WarehouseEmpty {
			t.Errorf("running %v timeouts %d private %+v, want the empty answer", r.w.Running(), r.w.timeouts, r.w.private)
		}
	})
	t.Run("empty answers a deposit's open of nothing", func(t *testing.T) {
		r := start(Request{Deposit: []Row{{TemplateID: skins}}}, stepOpening)
		r.w.Event(botclient.SystemMessage{ID: msgNoItemDepositedInW}, t0)
		if !r.w.Running() {
			t.Error("the empty answer ended a deposit")
		}
	})
	for _, id := range refusals {
		t.Run("refused", func(t *testing.T) {
			r := start(Request{Deposit: []Row{{TemplateID: skins}}}, stepSent)
			r.w.Event(botclient.SystemMessage{ID: id}, t0)
			if r.w.Running() || r.w.private.Deposit.Outcome != botclient.WarehouseRefused || r.w.private.Deposit.Msg != id {
				t.Errorf("message %d: running %v deposit %+v, want refused", id, r.w.Running(), r.w.private.Deposit)
			}
		})
	}
	t.Run("no open or request awaited", func(t *testing.T) {
		r := start(Request{Deposit: []Row{{TemplateID: skins}}}, stepTalk)
		r.w.Event(botclient.SystemMessage{ID: msgSlotsFull}, t0)
		if !r.w.Running() {
			t.Error("a refusal with nothing asked ended the request")
		}
	})
	t.Run("a refused chat link", func(t *testing.T) {
		r := start(Request{Deposit: []Row{{TemplateID: skins}}}, stepTalk)
		r.w.chats = []string{"npc_1_Chat 1"}
		r.w.Event(botclient.SystemMessage{ID: msgAlreadyTrading}, t0)
		if r.w.Running() || r.w.private.Deposit.Outcome != botclient.WarehouseRefused || !r.w.RetryAt().Equal(t0.Add(openGap)) {
			t.Errorf("running %v deposit %+v retry %v, want refused and a minute's wait", r.w.Running(), r.w.private.Deposit, r.w.RetryAt())
		}
	})
}

// TestKeeperPick holds the keeper a request goes to: the nearest usable one in sight,
// else the nearest spawn within reach (a private request: within its reach of its
// anchor), a keeper shunned or marked left alone, and none ends the request as
// unreachable.
func TestKeeperPick(t *testing.T) {
	tests := []struct {
		name    string
		req     Request
		sight   map[int32]int32 // object -> x, of keeperA's template
		edit    func(r *rig)
		wantNPC int32
	}{
		{name: "the nearest in sight", req: Request{Look: true}, sight: map[int32]int32{objA: 100}, wantNPC: keeperA},
		{name: "a spawn, with none in sight", req: Request{Look: true}, wantNPC: keeperA},
		{name: "past the reach", req: Request{Look: true}, edit: func(r *rig) { r.persona.Warehouse.Reach = 100 }},
		{
			name: "a shunned keeper", req: Request{Look: true}, wantNPC: keeperB,
			edit: func(r *rig) { r.w.shunned.Set(keeperA, t0.Add(time.Minute)) },
		},
		{name: "marked with no clan link", req: Request{Look: true}, wantNPC: keeperB, edit: func(r *rig) { r.w.noClan = map[int32]bool{keeperA: true} }},
		{
			name: "marked with no private link", req: Request{Look: true, Private: true, Anchor: Point{}, Reach: 5000}, wantNPC: keeperB,
			edit: func(r *rig) { r.w.noPrivate = map[int32]bool{keeperA: true} },
		},
		{name: "a private request's anchor reach", req: Request{Look: true, Private: true, Anchor: Point{X: 10000}, Reach: 1000}},
		{name: "a private request ignores the persona's reach", req: Request{Look: true, Private: true, Reach: 5000}, wantNPC: keeperA, edit: func(r *rig) { r.persona.Warehouse.Reach = 1 }},
		{name: "a villager is no keeper", req: Request{Look: true}, sight: nil, wantNPC: keeperA},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.persona.Warehouse.Want = func(*botclient.World, Status, time.Time) Request { return tc.req }
			for obj, x := range tc.sight {
				r.keeperAt(obj, keeperA, x)
			}
			if tc.name == "a villager is no keeper" {
				r.keeperAt(objB, villag, 50)
			}
			if tc.edit != nil {
				tc.edit(r)
			}
			started := r.w.start(t0)
			if started != (tc.wantNPC != 0) {
				t.Fatalf("started %v, want %v", started, tc.wantNPC != 0)
			}
			if !started {
				if r.w.private.Withdraw.Outcome != botclient.WarehouseUnreachable && r.w.status.Withdraw.Outcome != botclient.WarehouseUnreachable {
					t.Error("no keeper did not end the request as unreachable")
				}
				if !r.w.RetryAt().Equal(t0.Add(openGap)) {
					t.Errorf("retry at %v, want a minute on", r.w.RetryAt())
				}
				return
			}
			if got := r.w.v.NPCID(); got != tc.wantNPC {
				t.Errorf("keeper %d, want %d", got, tc.wantNPC)
			}
		})
	}
}

// TestLinkMarksKeeper holds a keeper whose pages link no warehouse of the kind: a
// clan request marks it and waits a minute, a private one marks it and tells the
// source it came from, with no retry time.
func TestLinkMarksKeeper(t *testing.T) {
	for _, private := range []bool{false, true} {
		r := newRig(t)
		r.keeperAt(objA, keeperA, 100)
		req := Request{Look: true}
		if private {
			r.w.Put(SourceProject, privLook)
		} else {
			r.persona.Warehouse.Want = func(*botclient.World, Status, time.Time) Request { return req }
		}
		r.rule(t0)
		r.world.Apply(botclient.MyTargetSelected{ObjectID: objA}, t0)
		r.rule(t0.Add(time.Second))
		pg := page(objA, "Chat 0")
		r.world.Apply(pg, t0)
		r.w.Event(pg, t0)
		r.w.firstPage = true
		at := t0.Add(2 * time.Second)
		if a, ok := r.rule(at); ok || a.Kind() != 0 || r.w.Running() {
			t.Fatalf("private %v: no link: %v %v running %v, want the request ended", private, a.Kind(), ok, r.w.Running())
		}
		if private {
			if !r.w.NoPrivate(keeperA) || !r.w.RetryAt().IsZero() || !slices.Equal(r.told, []Source{SourceProject}) {
				t.Errorf("private: marked %v retry %v told %v, want the mark, no retry, the project told", r.w.NoPrivate(keeperA), r.w.RetryAt(), r.told)
			}
		} else if !r.w.noClan[keeperA] || !r.w.RetryAt().Equal(at.Add(openGap)) || len(r.told) != 0 {
			t.Errorf("clan: marked %v retry %v told %v, want the mark, a minute's wait, none told", r.w.noClan[keeperA], r.w.RetryAt(), r.told)
		}
	}
}

// TestWithdrawThenDeposit holds that the deposit of a request runs at once after its
// own withdrawal, on the same keeper, with no minute's gap.
func TestWithdrawThenDeposit(t *testing.T) {
	r := newRig(t, item(100, adena, 1000), item(102, skins, 10))
	r.keeperAt(objA, keeperA, 100)
	r.persona.Warehouse.Want = func(*botclient.World, Status, time.Time) Request {
		return Request{Withdraw: []Row{{TemplateID: ore}}, Deposit: []Row{{TemplateID: skins}}}
	}
	if !r.w.start(t0) {
		t.Fatal("no request started")
	}
	r.w.step, r.w.openedAt = stepListed, t0
	r.w.list = []botclient.WarehouseItem{{ObjectID: 300, TemplateID: ore, Count: 5}}
	a, ok := r.w.request(t0)
	if !ok || a.Kind() != botclient.ActWarehouseWithdraw {
		t.Fatalf("withdrawal request %v %v", a.Kind(), ok)
	}
	r.w.step = stepSent
	r.w.Event(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: item(301, ore, 5)}}}, t0)
	if !r.w.Running() || !r.w.exempt || r.w.status.Withdraw.Outcome != botclient.WarehouseDone || !r.w.OpenDue(t0) || !r.w.depositing() {
		t.Fatalf("after the withdrawal: running %v exempt %v withdraw %+v, want the deposit next, due at once", r.w.Running(), r.w.exempt, r.w.status.Withdraw)
	}
	if len(r.w.status.Contents) != 0 && r.w.status.Known {
		t.Error("contents known from no list")
	}
}

// TestErrandAdapter holds the request as an errand: named warehouse, a town errand,
// its visit while it runs, and Drop, which ends it as unreachable with no packet and
// holds the next request a minute.
func TestErrandAdapter(t *testing.T) {
	r := newRig(t)
	now := t0.Add(time.Hour)
	e := r.w.Errand(func() time.Time { return now })
	if e.Name() != "warehouse" || !e.Town() || e.Active() || e.Visits()[0].Active() {
		t.Fatalf("no request: %q town %v active %v", e.Name(), e.Town(), e.Active())
	}
	e.Drop()
	r.keeperAt(objA, keeperA, 100)
	r.w.StartPrivate(SourceLook, privLook, now)
	if !e.Active() || e.Visits()[0].NPCID() != keeperA {
		t.Fatalf("a request: active %v", e.Active())
	}
	if f := errand.Fact([]errand.Errand{e}); !f.Active || f.Name != "warehouse" || !f.Town || len(f.Visits) != 1 {
		t.Errorf("fact %+v, want the request counted as a town errand with its visit", f)
	}
	e.Drop()
	if e.Active() || r.w.Running() || !r.w.RetryAt().Equal(now.Add(openGap)) || r.w.private.Withdraw.Outcome != botclient.WarehouseUnreachable {
		t.Errorf("after Drop: running %v retry %v withdraw %+v, want it ended as unreachable, a minute on", r.w.Running(), r.w.RetryAt(), r.w.private.Withdraw)
	}
	if got := r.w.Errand(nil); got == nil {
		t.Error("no errand without a clock")
	}
}

// TestRuleHolds holds that the rule yields in combat and with nothing to do, and
// starts the queued sources in the present brain's order after the stash.
func TestRuleHolds(t *testing.T) {
	r := newRig(t)
	r.keeperAt(objA, keeperA, 100)
	if a, ok := r.rule(t0); ok || a.Kind() != 0 {
		t.Fatalf("nothing asked: %v %v, want no rule", a.Kind(), ok)
	}
	var order []string
	h := r.w.Hooks()
	h.QueueProject = func(time.Time) { order = append(order, "project") }
	h.QueueChain = func(time.Time) { order = append(order, "chain") }
	h.QueueSetFetch = func(now time.Time) {
		order = append(order, "set")
		r.w.StartPrivate(SourceSet, privLook, now)
	}
	r.rule(t0)
	if !slices.Equal(order, []string{"project", "chain", "set"}) || !r.w.Running() || r.w.From() != SourceSet {
		t.Fatalf("calls %v running %v from %d, want project, chain, set, and the set's request running", order, r.w.Running(), r.w.From())
	}
	r.w.end()
	r.world.Self.InCombat = true
	order = nil
	if _, ok := r.rule(t0); ok || len(order) != 0 || r.w.Running() {
		t.Fatalf("in combat: calls %v running %v, want nothing", order, r.w.Running())
	}
}

// TestHooksOfClan holds the crafter's cycle ahead of the persona's Want while it owns
// the warehouse, and the persona's after it, only for a bot in a clan.
func TestHooksOfClan(t *testing.T) {
	r := newRig(t)
	r.keeperAt(objA, keeperA, 100)
	persona := Request{Look: true}
	r.persona.Warehouse.Want = func(*botclient.World, Status, time.Time) Request { return persona }
	crafter := Request{Withdraw: []Row{{TemplateID: ore}}}
	owns := true
	h := r.w.Hooks()
	h.Crafting = func() bool { return true }
	h.CrafterWant = func(time.Time) (Request, bool) { return crafter, owns }
	if !r.w.start(t0) || len(r.w.req.Withdraw) != 1 {
		t.Fatalf("the crafter's cycle did not own the warehouse: %+v", r.w.req)
	}
	r.w.end()
	owns = false
	if !r.w.start(t0) || !r.w.req.Look {
		t.Fatalf("an idle cycle did not leave the warehouse to Want: %+v", r.w.req)
	}
	r.w.end()
	r.world.Clan.ID = 0
	if r.w.start(t0) {
		t.Error("a bot with no clan started a clan request")
	}
}
