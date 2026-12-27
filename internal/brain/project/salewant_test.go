package project

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// wantRig is a bot that carries items in a board town whose workshops of Create Item level 5 (shopA, shopB)
// hold no recipe, with the visit's post armed.
func wantRig(t *testing.T, items ...botclient.Item) *rig {
	t.Helper()
	r := newRig(t, nil, nil, append([]botclient.Item{adena(5000)}, items...)...)
	r.workshop(shopA, 100, 5)
	r.workshop(shopB, 1500, 5)
	r.armPost()
	return r
}

// posts runs PostScrollSale n times at now, dropping the post after each as a sold one (the trade's
// drop), and returns the scrolls it posted.
func (r *rig) posts(now time.Time, n int) []int32 {
	var out []int32
	for range n {
		if !r.pj.PostScrollSale(now) {
			break
		}
		out = append(out, r.tr.Hand().Sale)
		r.tr.DropHandover("sold")
	}
	return out
}

// TestPostScrollSaleWantedFirst is T1: a scroll a workshop that does not know its recipe wants goes
// before every other, the highest want's price first, then the order of today (a shot recipe's, then the
// lowest template).
func TestPostScrollSaleWantedFirst(t *testing.T) {
	items := []botclient.Item{scrollOf(10, scShirt), scrollOf(11, scProd), scrollOf(12, scMid), scrollOf(13, scShot)}
	tests := []struct {
		name  string
		setup func(r *rig)
		want  []int32
	}{
		{name: "no want: the shot recipe's, then the lowest", setup: func(r *rig) {}, want: []int32{scShot, scShirt, scProd}},
		{name: "a wanted scroll before the shot recipe's", setup: func(r *rig) {
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		}, want: []int32{scMid, scShot, scShirt}},
		{name: "the highest want's price first", setup: func(r *rig) {
			r.board().SetWants(shopA, []botclient.WantPiece{want(scShirt, 50000), want(scProd, 70000)})
			r.board().SetWants(shopB, []botclient.WantPiece{want(scMid, 60000)})
		}, want: []int32{scProd, scMid, scShirt}},
		{name: "a want of a workshop that holds the recipe is none", setup: func(r *rig) {
			r.workshop(0x7010, 3000, 5, rMid)
			r.board().SetWants(0x7010, []botclient.WantPiece{want(scMid, 99000)})
		}, want: []int32{scShot, scShirt, scProd}},
		{name: "a want of a workshop the town has not", setup: func(r *rig) {
			r.board().SetWants(0x7099, []botclient.WantPiece{want(scMid, 99000)})
		}, want: []int32{scShot, scShirt, scProd}},
		{name: "a want of the scroll's lowest-level workshop under the recipe's level", setup: func(r *rig) {
			r.rosterOf(0x7003, 0, 0, nil, nil)
			r.board().SetWants(0x7003, []botclient.WantPiece{want(scMid, 99000)})
		}, want: []int32{scShot, scShirt, scProd}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := wantRig(t, items...)
			r.shotsOn()
			tt.setup(r)
			if got := r.posts(at(time.Minute), 3); !slices.Equal(got, tt.want) {
				t.Fatalf("posted %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPostScrollSaleSeveral is T2: a visit posts one scroll after another, each once, the next once the
// one before is gone (sold, refused or expired), at most saleVisitPosts; a new visit starts over; a bot
// that left town posts none.
func TestPostScrollSaleSeveral(t *testing.T) {
	items := []botclient.Item{scrollOf(10, scShirt), scrollOf(11, scProd), scrollOf(12, scMid), scrollOf(13, scShot)}
	now := at(time.Minute)
	t.Run("one a scroll up to the cap", func(t *testing.T) {
		r := wantRig(t, items...)
		r.shotsOn()
		if got := r.posts(now, 9); !slices.Equal(got, []int32{scShot, scShirt, scProd}) {
			t.Fatalf("posted %v, want %d scrolls: the shot recipe's and the lowest", got, saleVisitPosts)
		}
		r.armPost()
		r.pj.Arrived()
		// The entries of the first visit's posts have ended: none is claimed here, as a sold one would be.
		if got := r.posts(now.Add(botclient.HandoverPostTTL+time.Second), 1); !slices.Equal(got, []int32{scShot}) {
			t.Fatalf("a new visit posted %v, want it to start over", got)
		}
	})
	t.Run("one scroll is offered once", func(t *testing.T) {
		r := wantRig(t, stack(10, scMid, 3))
		if got := r.posts(now, 3); !slices.Equal(got, []int32{scMid}) {
			t.Fatalf("posted %v, want the stack's scroll once", got)
		}
	})
	t.Run("the post not armed", func(t *testing.T) {
		r := newRig(t, nil, nil, append([]botclient.Item{adena(5000)}, items...)...)
		r.workshop(shopA, 100, 5)
		if got := r.posts(now, 1); got != nil {
			t.Fatalf("posted %v with no visit armed", got)
		}
	})
	t.Run("out of town", func(t *testing.T) {
		r := wantRig(t, items...)
		if got := r.posts(now, 1); len(got) != 1 {
			t.Fatalf("posted %v", got)
		}
		r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: -200000}, Fast: true}, t0)
		if r.pj.PostScrollSale(now) || r.pj.again {
			t.Fatal("a bot out of the board's towns posts or keeps its visit")
		}
		r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
		if r.pj.PostScrollSale(now) {
			t.Fatal("a bot back in town posts with no visit armed")
		}
	})
	t.Run("the sale off", func(t *testing.T) {
		r := wantRig(t, items...)
		r.posts(now, 1)
		r.p.Project.SellScrolls = false
		if r.pj.PostScrollSale(now) {
			t.Fatal("the sale posts with the option off")
		}
	})
}

// TestTickFreesTheFailedSale is the slot: a scroll sale whose trade request was refused or unanswered
// (the trade's Failed) is dropped, so the next scroll posts; a hand-over of another kind, or a sale not
// failed, stays.
func TestTickFreesTheFailedSale(t *testing.T) {
	now := at(time.Minute)
	tests := []struct {
		name  string
		mod   func(h *trade.Run)
		freed bool
	}{
		{name: "a refused scroll sale", mod: func(h *trade.Run) { h.Failed = true }, freed: true},
		{name: "a sale not failed", mod: func(h *trade.Run) {}},
		{name: "a customer sale of an item", mod: func(h *trade.Run) { h.Failed, h.Sells = true, true }},
		{name: "a project's hand-over", mod: func(h *trade.Run) { h.Failed, h.Sale = true, 0 }},
		{name: "a crafting hand-over", mod: func(h *trade.Run) { h.Failed, h.Rows = true, []trade.BuyRow{{}} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := wantRig(t, scrollOf(10, scShirt), scrollOf(11, scMid))
			if !r.pj.PostScrollSale(now) {
				t.Fatal("no post")
			}
			h := r.tr.Hand()
			tt.mod(h)
			r.pj.Tick(now)
			if got := h.ID == 0; got != tt.freed {
				t.Fatalf("slot freed %v, want %v", got, tt.freed)
			}
			if tt.freed && !r.pj.PostScrollSale(now) {
				t.Fatal("the next scroll does not post once the refused one is dropped")
			}
		})
	}
}

// TestWanted is what the valuables are told: a scroll a workshop that does not know it wants, that the
// bot sells, in any town of the board, is wanted; none with the sale off, the want of a workshop that
// knows the recipe or of the bot's own, or a scroll under the sold grade.
func TestWanted(t *testing.T) {
	now := at(time.Minute)
	tests := []struct {
		name  string
		mod   func(*botclient.Persona)
		setup func(r *rig)
		want  bool
	}{
		{name: "a want of a workshop of the town", setup: func(r *rig) { r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)}) }, want: true},
		{name: "a want of a workshop of another town", setup: func(r *rig) {
			r.workshop(0x7010, 20100, 5)
			r.board().SetWants(0x7010, []botclient.WantPiece{want(scMid, 55000)})
		}, want: true},
		{name: "no want", setup: func(r *rig) {}},
		{name: "a want of another scroll", setup: func(r *rig) { r.board().SetWants(shopA, []botclient.WantPiece{want(scProd, 55000)}) }},
		{name: "a want of a workshop that knows the recipe", setup: func(r *rig) {
			r.workshop(0x7010, 3000, 5, rMid)
			r.board().SetWants(0x7010, []botclient.WantPiece{want(scMid, 55000)})
		}},
		{name: "a want of a workshop under the recipe's level", setup: func(r *rig) {
			r.workshop(0x7010, 3000, 0)
			r.board().SetWants(0x7010, []botclient.WantPiece{want(scMid, 55000)})
		}},
		{name: "the sale off", mod: func(p *botclient.Persona) { p.Project.SellScrolls = false }, setup: func(r *rig) {
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		}},
		{name: "a grade under the sold one", mod: func(p *botclient.Persona) { p.Project.SellGrade = 2 }, setup: func(r *rig) {
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, tt.mod, adena(5000), scrollOf(10, scMid))
			r.workshop(shopA, 100, 5)
			tt.setup(r)
			if r.pj.Wanted(scMid) {
				t.Fatal("wanted before a decision read the board")
			}
			r.pj.Tick(now)
			if got := r.pj.Wanted(scMid); got != tt.want {
				t.Fatalf("Wanted = %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("the want's end", func(t *testing.T) {
		r := newRig(t, nil, nil, adena(5000), scrollOf(10, scMid))
		r.workshop(shopA, 100, 5)
		r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		r.pj.Tick(now)
		r.board().SetWants(shopA, nil)
		r.pj.Tick(now.Add(wantedEvery - time.Millisecond))
		if !r.pj.Wanted(scMid) {
			t.Error("the board is read more often than wantedEvery")
		}
		r.pj.Tick(now.Add(wantedEvery))
		if r.pj.Wanted(scMid) {
			t.Error("a scroll no one wants any more is wanted")
		}
	})
}

// TestWantedHeldOnly is what the bot reads off the board: the scrolls it holds, carried or stored (once
// the warehouse's contents are known), and nothing for a scroll it does not hold, a want or not, so a
// bot with no recipe scroll never walks the board's wants.
func TestWantedHeldOnly(t *testing.T) {
	now := at(time.Minute)
	tests := []struct {
		name   string
		items  []botclient.Item
		stored []botclient.WarehouseItem
		want   map[int32]bool
	}{
		{name: "carried", items: []botclient.Item{scrollOf(10, scMid)}, want: map[int32]bool{scMid: true, scProd: false}},
		{name: "stored", stored: []botclient.WarehouseItem{stored(50, scProd, 1)}, want: map[int32]bool{scMid: false, scProd: true}},
		{name: "neither", want: map[int32]bool{scMid: false, scProd: false}},
		{name: "a stack stored empty", stored: []botclient.WarehouseItem{stored(50, scProd, 0)}, want: map[int32]bool{scProd: false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, nil, append([]botclient.Item{adena(5000)}, tt.items...)...)
			r.workshop(shopA, 100, 5)
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000), want(scProd, 65000)})
			r.know(tt.stored...)
			r.pj.Tick(now)
			for id, w := range tt.want {
				if got := r.pj.Wanted(id); got != w {
					t.Errorf("Wanted(%d) = %v, want %v", id, got, w)
				}
			}
		})
	}
}

// TestQueueWithdrawsWanted is T4: a wanted scroll stored in the private warehouse comes out in the
// project's request, one unit, once a visit, no other errand; none for a scroll no workshop of the town
// wants, one a workshop that knows it wants, a carried one, or one already offered.
func TestQueueWithdrawsWanted(t *testing.T) {
	row := func(obj, tmpl, n int32) botwire.WarehouseRow {
		return botwire.WarehouseRow{Object: obj, Item: tmpl, Count: n}
	}
	withdraw := func(rows ...botwire.WarehouseRow) []byte {
		return requestOf(byte(opcode.GameClientSendWarehouseWithdraw), rows...)
	}
	tests := []struct {
		name   string
		items  []botclient.Item
		stored []botclient.WarehouseItem
		setup  func(r *rig)
		// offered are the scrolls the visit posted already.
		offered []int32
		want    []byte // nil: no request
	}{
		{name: "one unit of a wanted scroll", stored: []botclient.WarehouseItem{stored(50, scMid, 3)}, setup: func(r *rig) {
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		}, want: withdraw(row(50, scMid, 1))},
		{name: "the highest want's first", stored: []botclient.WarehouseItem{stored(50, scMid, 1), stored(51, scProd, 1), stored(52, scShirt, 1)}, setup: func(r *rig) {
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000), want(scProd, 65000), want(scShirt, 45000)})
		}, want: withdraw(row(51, scProd, 1), row(50, scMid, 1), row(52, scShirt, 1))},
		{name: "at most the visit's posts", stored: []botclient.WarehouseItem{stored(50, scMid, 1), stored(51, scProd, 1), stored(52, scShirt, 1), stored(53, scShot, 1)}, setup: func(r *rig) {
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000), want(scProd, 65000), want(scShirt, 45000), want(scShot, 35000)})
		}, want: withdraw(row(51, scProd, 1), row(50, scMid, 1), row(52, scShirt, 1))},
		{name: "a scroll no one wants", stored: []botclient.WarehouseItem{stored(50, scMid, 1)}, setup: func(r *rig) {}},
		{name: "every workshop knows it", stored: []botclient.WarehouseItem{stored(50, scMid, 1)}, setup: func(r *rig) {
			r.workshop(0x7010, 3000, 5, rMid)
			r.board().SetWants(0x7010, []botclient.WantPiece{want(scMid, 55000)})
		}},
		{name: "a want of another town", stored: []botclient.WarehouseItem{stored(50, scMid, 1)}, setup: func(r *rig) {
			r.workshop(0x7010, 20100, 5)
			r.board().SetWants(0x7010, []botclient.WantPiece{want(scMid, 55000)})
		}, want: withdraw(row(50, scMid, 1))},
		{name: "the own town's want before another town's dearer", stored: []botclient.WarehouseItem{stored(50, scMid, 1), stored(51, scProd, 1), stored(52, scShirt, 1)}, setup: func(r *rig) {
			r.workshop(0x7010, 20100, 5)
			r.board().SetWants(shopA, []botclient.WantPiece{want(scShirt, 45000)})
			r.board().SetWants(0x7010, []botclient.WantPiece{want(scMid, 55000), want(scProd, 65000)})
		}, want: withdraw(row(52, scShirt, 1), row(51, scProd, 1), row(50, scMid, 1))},
		{name: "a want of another town the workshop's recipe book covers", stored: []botclient.WarehouseItem{stored(50, scMid, 1)}, setup: func(r *rig) {
			r.workshop(0x7010, 20100, 5, rMid)
			r.board().SetWants(0x7010, []botclient.WantPiece{want(scMid, 55000)})
		}},
		{name: "a scroll carried too", items: []botclient.Item{scrollOf(20, scMid)}, stored: []botclient.WarehouseItem{stored(50, scMid, 1)}, setup: func(r *rig) {
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		}},
		{name: "a scroll no recipe's", stored: []botclient.WarehouseItem{stored(50, matA, 1)}, setup: func(r *rig) {
			r.board().SetWants(shopA, []botclient.WantPiece{want(matA, 55000)})
		}},
		{name: "the sale off", stored: []botclient.WarehouseItem{stored(50, scMid, 1)}, setup: func(r *rig) {
			r.p.Project.SellScrolls = false
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		}},
		{name: "an offered scroll", stored: []botclient.WarehouseItem{stored(50, scMid, 1)}, setup: func(r *rig) {
			r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		}, offered: []int32{scMid}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, nil, append([]botclient.Item{adena(5000)}, tt.items...)...)
			r.workshop(shopA, 100, 5)
			r.know(tt.stored...)
			tt.setup(r)
			r.pj.Arrived()
			r.pj.offered = tt.offered
			r.pj.Queue(at(time.Hour))
			started := r.wh.Running() && r.wh.From() == warehouse.SourceProject
			if started != (tt.want != nil) {
				t.Fatalf("started %v, want %v", started, tt.want != nil)
			}
			if !started {
				return
			}
			if !r.pj.fetching || !r.pj.fetched || r.pj.due {
				t.Errorf("fetching %v fetched %v due %v, want a withdrawal under way and the visit's open spent", r.pj.fetching, r.pj.fetched, r.pj.due)
			}
			a, ok := r.drive(at(time.Hour), tt.stored...)
			if !ok || string(a.Payload()) != string(tt.want) {
				t.Fatalf("request %x %v, want %x", a.Payload(), ok, tt.want)
			}
		})
	}
	t.Run("once a visit", func(t *testing.T) {
		r := newRig(t, nil, nil, adena(5000))
		r.workshop(shopA, 100, 5)
		r.know(stored(50, scMid, 1))
		r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		r.pj.Arrived()
		if rows := r.pj.saleRows(at(time.Hour)); len(rows) != 1 {
			t.Fatalf("rows %v, want one", rows)
		}
		r.pj.fetched = true
		if rows := r.pj.saleRows(at(time.Hour)); rows != nil {
			t.Fatalf("rows %v after the visit asked", rows)
		}
		r.pj.Arrived()
		if rows := r.pj.saleRows(at(time.Hour)); len(rows) != 1 {
			t.Fatalf("rows %v on a new visit, want one", rows)
		}
	})
	t.Run("an open project's visit stays due", func(t *testing.T) {
		r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
		r.workshop(shopA, 100, 5)
		r.know(stored(50, scMid, 1))
		r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		r.pj.Arrived()
		r.pj.Queue(at(time.Hour))
		if !r.wh.Running() || !r.pj.fetching || !r.pj.due {
			t.Fatalf("running %v fetching %v due %v, want the sale's withdrawal with the project's open still due", r.wh.Running(), r.pj.fetching, r.pj.due)
		}
	})
	t.Run("the withdrawn scroll is posted", func(t *testing.T) {
		r := newRig(t, nil, nil, adena(5000))
		r.workshop(shopA, 100, 5)
		r.pj.fetching = true
		r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(5000), scrollOf(20, scMid)}}, t0)
		r.pj.Tick(at(time.Minute))
		if r.pj.fetching != false || !r.pj.again {
			t.Fatalf("fetching %v again %v, want the next post due once the request is over", r.pj.fetching, r.pj.again)
		}
		if !r.pj.PostScrollSale(at(time.Minute)) || r.tr.Hand().Sale != scMid {
			t.Fatal("the withdrawn scroll is not posted with the visit's post spent")
		}
	})
}

// TestRemoteWantReachesItsTown is the stored scroll wanted in another town only: it comes out of the
// warehouse at the visit, and once carried the next supply trip's sale town is the wanting one (SaleTown),
// where the post names that town's workshop.
func TestRemoteWantReachesItsTown(t *testing.T) {
	r := tripRig(t, 1000, nil, adena(50000))
	r.workshop(shopA, farX+100, 5)
	r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
	r.know(stored(50, scMid, 1))
	now := at(time.Minute)
	r.pj.Arrived()
	if got := r.pj.SaleTown(now); got != (Point{}) {
		t.Fatalf("SaleTown = %v with the scroll still stored, want the zero point", got)
	}
	if rows := r.pj.saleRows(now); len(rows) != 1 || rows[0].TemplateID != scMid {
		t.Fatalf("rows %v, want the stored scroll taken out for the far town's want", rows)
	}
	r.carry(adena(50000), scrollOf(10, scMid))
	if got := r.pj.SaleTown(now); got != (Point{X: farX}) {
		t.Fatalf("SaleTown = %v with the scroll carried, want the far town", got)
	}
}

// TestUnlinkedAsksTheSaleAgain is the freightman: the keeper whose pages link no private warehouse ends
// the sale's withdrawal, and the visit asks the next keeper for it again; one that ended the project's
// own request, or a sale already over, does not.
func TestUnlinkedAsksTheSaleAgain(t *testing.T) {
	setup := func(t *testing.T) *rig {
		r := newRig(t, nil, nil, adena(5000))
		r.workshop(shopA, 100, 5)
		r.know(stored(50, scMid, 1))
		r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		r.pj.Arrived()
		return r
	}
	t.Run("the sale's request ended", func(t *testing.T) {
		r := setup(t)
		r.pj.Queue(at(time.Hour))
		if !r.pj.fetching || !r.pj.fetched {
			t.Fatalf("fetching %v fetched %v, want the withdrawal started", r.pj.fetching, r.pj.fetched)
		}
		a, ok := r.drive(at(time.Hour), stored(50, scMid, 1))
		if !ok {
			t.Fatal("no withdrawal")
		}
		// The request ends (here as a withdrawal settled; a freightman's ends it with no rows).
		now := at(time.Hour + time.Minute)
		r.wh.Sent(a, now)
		ev := botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: scrollOf(60, scMid)}}}
		r.w.Apply(ev, now)
		r.wh.Event(ev, now)
		for range 5 {
			if !r.wh.Running() {
				break
			}
			r.wh.Step(now)
		}
		if r.wh.Running() {
			t.Fatal("the request does not end")
		}
		// A freightman moved nothing: the scroll is still stored, and not carried.
		r.carry(adena(5000))
		if !r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, at(2*time.Hour)) {
			t.Fatal("the look did not start")
		}
		r.drive(at(2*time.Hour), stored(50, scMid, 1))
		r.pj.Unlinked(at(3 * time.Hour))
		if !r.wh.Running() || r.wh.From() != warehouse.SourceProject || !r.pj.fetching {
			t.Fatalf("running %v from %v fetching %v, want the withdrawal asked of the next keeper", r.wh.Running(), r.wh.From(), r.pj.fetching)
		}
	})
	t.Run("the project's own request after the sale's", func(t *testing.T) {
		r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
		r.workshop(shopA, 100, 5)
		r.know(stored(50, scMid, 1))
		r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
		r.pj.Arrived()
		r.pj.Queue(at(time.Hour))
		if !r.pj.fetching {
			t.Fatal("the sale's withdrawal did not start")
		}
		a, ok := r.drive(at(time.Hour), stored(50, scMid, 1))
		if !ok {
			t.Fatal("no withdrawal")
		}
		now := at(time.Hour + time.Minute)
		r.wh.Sent(a, now)
		ev := botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: scrollOf(60, scMid)}}}
		r.w.Apply(ev, now)
		r.wh.Event(ev, now)
		for range 5 {
			r.wh.Step(now)
		}
		r.carry(adena(5000), scrollOf(15, scProd))
		r.pj.Queue(at(2 * time.Hour)) // the project's own request goes now
		if !r.wh.Running() {
			t.Fatal("the project's own request did not start")
		}
		r.pj.Unlinked(at(3 * time.Hour))
		if !r.pj.fetched {
			t.Fatal("the sale is asked again after the project's own request ended")
		}
	})
	t.Run("the project's own request ended", func(t *testing.T) {
		r := setup(t)
		r.pj.fetched = true
		r.pj.Unlinked(at(2 * time.Hour))
		if r.wh.Running() || r.pj.fetching {
			t.Fatalf("running %v fetching %v, want no second withdrawal", r.wh.Running(), r.pj.fetching)
		}
	})
}

// TestPostScrollSaleBusyOwners is the claim a workshop holds: after the visit's first post a workshop
// that holds a claimed or ready hand-over is named by no post (one that is done is free, it forgets its
// claim), and a scroll no free workshop takes is not spent as offered, so a next visit offers it; the
// first post names every workshop as before.
func TestPostScrollSaleBusyOwners(t *testing.T) {
	now := at(time.Minute)
	const stranger = int32(0x9001)
	type step int
	const (
		claimed step = iota
		ready
		done
	)
	// advance moves the entry id of crafter owner to st on the board.
	advance := func(r *rig, id int, owner int32, st step) {
		t.Helper()
		town, _ := r.tr.BoardTown(now)
		b := r.board()
		ok := b.ClaimHandover(id, owner, town, now)
		if st >= ready {
			ok = ok && b.ReadyHandover(id, owner, Point{X: 100}, now)
		}
		if st >= done {
			ok = ok && b.DoneHandover(id, owner, now)
		}
		if !ok {
			t.Fatalf("the board refused %d's step %d", owner, st)
		}
	}
	tests := []struct {
		name string
		// first is the step the first post's workshop (shopA) reaches before the next post, none for -1;
		// strangers' claims are on the board before the first post.
		first    step
		stranger bool
		want     [][]int32 // the owners each post names; a missing one is no post
	}{
		{name: "a claimed entry", first: claimed, want: [][]int32{{shopA, shopB}, {shopB}}},
		{name: "a ready entry", first: ready, want: [][]int32{{shopA, shopB}, {shopB}}},
		{name: "a done entry is free", first: done, want: [][]int32{{shopA, shopB}, {shopA, shopB}}},
		{name: "the first post ignores another customer's claim", first: done, stranger: true, want: [][]int32{{shopA, shopB}, {shopA}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := wantRig(t, scrollOf(10, scShirt), scrollOf(11, scMid), scrollOf(12, scProd))
			if tt.stranger {
				id := r.board().PostHandover(stranger, rMid, 0, []int32{shopB}, 0, t0)
				advance(r, id, shopB, claimed)
			}
			var got [][]int32
			for i := range tt.want {
				if !r.pj.PostScrollSale(now) {
					break
				}
				v, _ := r.board().Snapshot(0, now)
				var mine []int32
				for _, h := range v.Handovers() {
					if h.Customer() == selfID && h.ID() == r.tr.Hand().ID {
						mine = h.Crafters()
					}
				}
				got = append(got, mine)
				if i == 0 {
					advance(r, r.tr.Hand().ID, shopA, tt.first)
				}
				r.tr.Hand().Failed = true // the slot frees, the claim stays
				r.pj.Tick(now)
			}
			if !slices.EqualFunc(got, tt.want, slices.Equal) {
				t.Fatalf("the posts name %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("a scroll no free workshop takes is not spent", func(t *testing.T) {
		r := wantRig(t, scrollOf(10, scShirt), scrollOf(11, scMid))
		if !r.pj.PostScrollSale(now) {
			t.Fatal("no first post")
		}
		advance(r, r.tr.Hand().ID, shopA, claimed)
		id := r.board().PostHandover(0x9002, rProd, 0, []int32{shopB}, 0, t0)
		advance(r, id, shopB, ready)
		r.tr.Hand().Failed = true
		r.pj.Tick(now)
		if r.pj.PostScrollSale(now) {
			t.Fatal("a scroll is posted to workshops that hold their claims")
		}
		if len(r.pj.offered) != 1 || r.pj.again {
			t.Fatalf("offered %v again %v, want the second scroll unspent and the visit's posts over", r.pj.offered, r.pj.again)
		}
	})
}
