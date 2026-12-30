package warehouse

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// asks is the rig's market: a workshop asks for skins, and take of the skins stored comes out.
func (r *rig) asks(take int32) {
	r.w.d.Hooks.Wanted = func(id int32, _ time.Time) bool { return id == skins }
	r.w.d.Hooks.TakeBack = func(stored []Row, _ time.Time) []Row {
		for _, s := range stored {
			if s.TemplateID == skins && take > 0 {
				return []Row{{TemplateID: skins, Count: min(take, s.Count), Object: s.Object}}
			}
		}
		return nil
	}
}

// TestDepositable holds what a deposit leaves carried (#1596): a wanted material, but in the
// half-speed band, with a full bag or when it is a valuable.
func TestDepositable(t *testing.T) {
	rows := []Row{{TemplateID: skins, Count: 4, Object: 102}, {TemplateID: ore, Count: 2, Object: 101}}
	tests := []struct {
		name string
		edit func(*rig)
		want []Row
	}{
		{name: "a wanted material stays", want: rows[1:]},
		{name: "no market", edit: func(r *rig) { r.w.d.Hooks.Wanted = nil }, want: rows},
		{name: "slowed", edit: func(r *rig) { r.world.Self.Load = 70000 }, want: rows},
		{name: "a full bag", edit: func(r *rig) { r.world.Self.InvLimit = 7 }, want: rows},
		{
			name: "a valuable goes in", want: rows,
			edit: func(r *rig) { r.w.d.Hooks.Valuable = func(it Item) bool { return it.ObjectID == 102 } },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, item(101, ore, 2), item(102, skins, 4))
			r.world.Self.Load = 10000
			r.asks(0)
			if tc.edit != nil {
				tc.edit(r)
			}
			if got := r.w.depositable(rows, t0); !slices.Equal(got, tc.want) {
				t.Fatalf("depositable = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestStoredTakenBack holds where a visit made anyway takes stored materials out: a deposit at
// a known warehouse opens the withdraw list first once it passed its checks, a private look
// withdraws in its own open, and only a withdrawal that went through is told.
func TestStoredTakenBack(t *testing.T) {
	stored := []botclient.WarehouseItem{{ObjectID: 900, TemplateID: skins, Count: 40}, {ObjectID: 901, TemplateID: ore, Count: 0}}
	deposit := Request{Deposit: []Row{{TemplateID: ore, Count: 2, Object: 101}}, Reach: 5000}
	now := t0.Add(time.Hour)
	start := func(t *testing.T, req Request, edit func(*rig)) *rig {
		t.Helper()
		r := newRig(t, item(100, adena, 1000), item(101, ore, 2))
		r.keeperAt(objA, keeperA, 100)
		r.asks(6)
		r.w.private = Status{Known: true, Contents: stored}
		if edit != nil {
			edit(r)
		}
		r.w.StartPrivate(SourceProject, req, now)
		return r
	}
	t.Run("ahead of a deposit", func(t *testing.T) {
		tests := []struct {
			name    string
			edit    func(*rig)
			running bool
			look    bool
		}{
			{name: "a known warehouse", running: true, look: true},
			{name: "an unseen one", edit: func(r *rig) { r.w.private = Status{} }, running: true},
			{name: "nothing to take", edit: func(r *rig) { r.asks(0) }, running: true},
			{name: "the deposit fails its checks", edit: func(r *rig) { r.world.Inventory.Items = nil }},
			{
				name: "a valuable stays stored", running: true,
				edit: func(r *rig) { r.w.d.Hooks.Valuable = func(it Item) bool { return it.ObjectID == 900 } },
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				r := start(t, deposit, tc.edit)
				if r.w.Running() != tc.running || r.w.req.Look != tc.look {
					t.Fatalf("running %v look %v, want %v %v", r.w.Running(), r.w.req.Look, tc.running, tc.look)
				}
			})
		}
	})
	t.Run("in the look's open", func(t *testing.T) {
		var told []Row
		r := start(t, Request{Look: true, Reach: 5000}, func(r *rig) {
			r.w.d.Hooks.TookBack = func(rows []Row, _ time.Time) { told = append(told, rows...) }
		})
		r.w.list = stored
		a, ok := r.w.request(now)
		if !ok || a.Kind() != botclient.ActWarehouseWithdraw || r.w.depositing() || r.w.req.Look {
			t.Fatalf("request = %+v %v, want a withdrawal", a, ok)
		}
		r.w.endTransaction(botclient.WarehouseDone, 0, now)
		if want := []Row{{TemplateID: skins, Count: 6, Object: 900}}; !slices.Equal(told, want) {
			t.Fatalf("told %+v, want %+v", told, want)
		}
	})
	t.Run("not the clan's", func(t *testing.T) {
		r := start(t, Request{}, nil)
		r.w.req, r.w.running, r.w.list = Request{Look: true}, true, stored
		if _, ok := r.w.request(now); ok || r.w.Running() {
			t.Fatal("a clan look withdrew for the market")
		}
	})
	t.Run("once, ahead of the deposit", func(t *testing.T) {
		told := 0
		r := start(t, deposit, func(r *rig) {
			r.w.d.Hooks.TookBack = func([]Row, time.Time) { told++ }
		})
		r.w.list = stored
		r.w.request(now)
		r.w.endTransaction(botclient.WarehouseDone, 0, now)
		r.w.endTransaction(botclient.WarehouseDone, 0, now) // the deposit's
		if told != 1 || r.w.Running() {
			t.Fatalf("told %d times, running %v, want once and the request over", told, r.w.Running())
		}
	})
	t.Run("only one that went through", func(t *testing.T) {
		for _, o := range []Outcome{botclient.WarehouseRefused, botclient.WarehouseTimeout} {
			told := 0
			r := start(t, Request{Look: true, Reach: 5000}, func(r *rig) {
				r.w.d.Hooks.TookBack = func([]Row, time.Time) { told++ }
			})
			r.w.list = stored
			r.w.request(now)
			if o == botclient.WarehouseTimeout {
				r.w.fail(o, 0, now)
			} else {
				r.w.endTransaction(o, 0, now)
			}
			// A later withdrawal that is no take-back tells nothing either.
			r.w.req, r.w.running = Request{Private: true, Withdraw: deposit.Deposit}, true
			r.w.endTransaction(botclient.WarehouseDone, 0, now)
			if told != 0 {
				t.Fatalf("outcome %d told %d times", o, told)
			}
		}
	})
	t.Run("nothing wanted ends the look", func(t *testing.T) {
		r := start(t, Request{Look: true, Reach: 5000}, func(r *rig) { r.asks(0) })
		r.w.list = stored
		if _, ok := r.w.request(now); ok || r.w.Running() || r.w.private.Withdraw.Outcome != botclient.WarehouseListed {
			t.Fatalf("running %v outcome %d, want the look listed", r.w.Running(), r.w.private.Withdraw.Outcome)
		}
	})
}
