package warehouse

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// stashRig is a bot back from a supply trip (stashDue) at 70 % of its limit with
// the items, 1000 adena and the keeper in sight, whose Shop.Keep names the skins and
// the ore: a stash is due.
func stashRig(t *testing.T, items ...botclient.Item) *rig {
	t.Helper()
	r := newRig(t, items...)
	r.persona.Shop.Keep = []int32{skins, ore}
	r.w.d.Shop = r.shop()
	r.keeperAt(objA, keeperA, 100)
	r.w.StashArrival()
	return r
}

// TestStashRows holds what the stash deposits: the kept stacks the bot does not use,
// heaviest first, then by object id; never adena, a worn item, a quest item, one of no
// known weight, nor what a feature above keeps (its hooks).
func TestStashRows(t *testing.T) {
	bag := []botclient.Item{
		item(100, adena, 5000), item(101, ore, 100), item(102, skins, 10), item(103, ore, 100),
		{ObjectID: 104, TemplateID: skins, Count: 1, Equipped: true},
		{ObjectID: 105, TemplateID: ore, Count: 1, SubCategory: 3},
		item(106, 9999, 5), // no known weight
	}
	tests := []struct {
		name  string
		hooks Hooks
		want  []Row
	}{
		{name: "the heaviest first, ties by object", want: []Row{
			{TemplateID: ore, Count: 100, Object: 101}, {TemplateID: ore, Count: 100, Object: 103}, {TemplateID: skins, Count: 10, Object: 102},
		}},
		{name: "a valuable", hooks: Hooks{Valuable: func(it Item) bool { return it.ObjectID == 102 }}, want: []Row{
			{TemplateID: ore, Count: 100, Object: 101}, {TemplateID: ore, Count: 100, Object: 103},
		}},
		{name: "a sale scroll's template", hooks: Hooks{SaleScroll: func(id int32) bool { return id == ore }}, want: []Row{{TemplateID: skins, Count: 10, Object: 102}}},
		{name: "a crafting item kept aside", hooks: Hooks{CraftAside: func(id int32) bool { return id == skins }}, want: []Row{
			{TemplateID: ore, Count: 100, Object: 101}, {TemplateID: ore, Count: 100, Object: 103},
		}},
		{name: "worn next", hooks: Hooks{Upgrade: func(it Item) bool { return it.ObjectID == 101 }}, want: []Row{
			{TemplateID: ore, Count: 100, Object: 103}, {TemplateID: skins, Count: 10, Object: 102},
		}},
		{name: "fallen back to", hooks: Hooks{FallsBack: func(it Item) bool { return it.ObjectID == 103 }}, want: []Row{
			{TemplateID: ore, Count: 100, Object: 101}, {TemplateID: skins, Count: 10, Object: 102},
		}},
		{name: "kept for a set", hooks: Hooks{KeepsForSet: func(it Item) bool { return it.TemplateID == ore }}, want: []Row{{TemplateID: skins, Count: 10, Object: 102}}},
		{
			name: "a spare set's piece is stashed",
			hooks: Hooks{
				KeepsForSet: func(it Item) bool { return it.TemplateID == ore }, SpareSetPiece: func(it Item) bool { return it.ObjectID == 103 },
			},
			want: []Row{{TemplateID: ore, Count: 100, Object: 103}, {TemplateID: skins, Count: 10, Object: 102}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := stashRig(t, bag...)
			r.w.d.Hooks = tc.hooks
			if got := r.w.StashRows(); !slices.Equal(got, tc.want) {
				t.Fatalf("rows %v, want %v", got, tc.want)
			}
			if r.w.HasStash() != (len(tc.want) > 0) {
				t.Error("HasStash disagrees with the rows")
			}
		})
	}
	t.Run("the persona's keep hook", func(t *testing.T) {
		r := stashRig(t, bag...)
		r.persona.Holds = func(_ *botclient.World, it botclient.Item) botclient.Hold {
			return botclient.Hold{Keep: it.TemplateID == ore}
		}
		if got := r.w.StashRows(); len(got) != 1 || got[0].TemplateID != skins {
			t.Fatalf("rows %v, want the skins alone", got)
		}
	})
	t.Run("what the shop uses or sells", func(t *testing.T) {
		r := stashRig(t, item(100, adena, 5000), item(101, ore, 100), item(102, skins, 10), item(103, 736, 3))
		r.persona.Shop.Keep = nil
		r.w.d.Shop = r.shop()
		// The Scroll of Escape is the bot's own supply (the shop's keep set).
		if got := r.w.StashRows(); len(got) != 2 || got[0].TemplateID != ore || got[1].TemplateID != skins {
			t.Fatalf("rows %v, want the ore and the skins, not the Scroll of Escape", got)
		}
		// With selling on, what the shop visit sells is left to it.
		r.persona.Shop.SellAt = 5
		if got := r.w.StashRows(); len(got) != 0 {
			t.Fatalf("rows %v, want none: the merchant buys the rest", got)
		}
		r.persona.Shop.Keep = []int32{skins}
		if got := r.w.StashRows(); len(got) != 1 || got[0].TemplateID != skins {
			t.Fatalf("rows %v, want the kept skins alone", got)
		}
	})
	t.Run("no shop", func(t *testing.T) {
		// The shop decides what the bot uses: without it the stash would bank the
		// bot's own supplies, so it stashes nothing.
		r := stashRig(t, bag...)
		r.w.d.Shop = nil
		if r.w.StashRows() != nil || r.w.HasStash() {
			t.Fatal("a bot with the shop off has a stash")
		}
	})
	t.Run("no travel map", func(t *testing.T) {
		r := stashRig(t, bag...)
		r.cfg.Travel = nil
		if r.w.StashRows() != nil || r.w.HasStash() {
			t.Fatal("a bot with no travel map has a stash")
		}
	})
}

// TestQueueStash holds when an arrival stashes: only slowed, with kept items to
// stash, no stash held and not back at a spot; with no keeper or no adena for the
// fee it records why.
func TestQueueStash(t *testing.T) {
	now := t0.Add(time.Hour)
	deposit := []Row{{TemplateID: skins, Count: 10, Object: 102}}
	tests := []struct {
		name      string
		adena     int32
		edit      func(r *rig)
		running   bool
		due       bool
		wantStash Outcome
	}{
		{name: "slowed with kept skins", adena: 1000, running: true},
		{name: "under the band", adena: 1000, edit: func(r *rig) { r.world.Self.Load = 66000 }},
		{
			name: "junk left to the shop", adena: 1000, wantStash: botclient.WarehouseNone,
			edit: func(r *rig) { r.persona.Shop.Keep, r.persona.Shop.SellAt = nil, 5; r.w.d.Shop = r.shop() },
		},
		{name: "the shop is off", adena: 1000, edit: func(r *rig) { r.w.d.Shop = nil }, due: false},
		{name: "not due", adena: 1000, edit: func(r *rig) { r.w.stashDue = false }},
		{
			name: "held", adena: 1000, wantStash: botclient.WarehouseFull,
			edit: func(r *rig) { r.w.stashed = Result{Outcome: botclient.WarehouseFull, At: now.Add(-time.Minute)} },
		},
		{
			name: "the hold ran out", adena: 1000, running: true,
			edit: func(r *rig) { r.w.stashed = Result{Outcome: botclient.WarehouseFull, At: now.Add(-stashRetry)} }, wantStash: botclient.WarehouseFull,
		},
		{name: "a request runs", adena: 1000, due: true, edit: func(r *rig) { r.w.running = true }},
		{name: "a source ahead is queued", adena: 1000, due: true, edit: func(r *rig) { r.w.Put(SourceLook, privLook) }},
		{name: "an open not due", adena: 1000, due: true, edit: func(r *rig) { r.w.openedAt = now }},
		{name: "a retry held", adena: 1000, due: true, edit: func(r *rig) { r.w.retryAt = now.Add(time.Second) }},
		{name: "fee short", adena: 29, wantStash: botclient.WarehouseShort},
		{
			name: "the valuables' fees are kept back", adena: 1000, wantStash: botclient.WarehouseShort,
			edit: func(r *rig) { r.w.d.Hooks.ValuableFees = func() int64 { return 980 } },
		},
		{name: "no keeper on the map", adena: 1000, edit: func(r *rig) { r.cfg.Travel = keeperMap(nil) }, wantStash: botclient.WarehouseUnreachable},
		{
			name: "no keeper within reach", adena: 1000, wantStash: botclient.WarehouseUnreachable,
			edit: func(r *rig) {
				r.cfg.Travel = keeperMap(map[int32]Point{keeperA: {X: 9000}})
				r.world.Apply(botclient.DeleteObject{ObjectID: objA}, t0)
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, item(100, adena, tc.adena), item(102, skins, 10))
			r.persona.Shop.Keep = []int32{skins}
			r.w.d.Shop = r.shop()
			r.persona.Warehouse.Reach = 1000
			r.keeperAt(objA, keeperA, 100)
			r.w.StashArrival()
			if tc.edit != nil {
				tc.edit(r)
			}
			r.w.queueStash(now)
			if r.w.Running() != tc.running && tc.name != "a request runs" || r.w.stashDue != tc.due {
				t.Fatalf("running %v stashDue %v, want %v %v", r.w.Running(), r.w.stashDue, tc.running, tc.due)
			}
			if tc.running && tc.name != "a request runs" {
				if r.w.req.Private != true || !r.w.stashing || !slices.Equal(r.w.req.Deposit, deposit) || r.w.From() != SourceStash {
					t.Fatalf("request %+v from %d stashing %v, want the private stash of %v", r.w.req, r.w.From(), r.w.stashing, deposit)
				}
			}
			if got := r.w.Stash().Outcome; got != tc.wantStash {
				t.Fatalf("stashed = %d, want %d", got, tc.wantStash)
			}
		})
	}
}

// TestStashLook holds that a spare set goes in with a look first while the private
// warehouse is unknown, so its contents hold the set (#1040), and not once known.
func TestStashLook(t *testing.T) {
	for _, known := range []bool{false, true} {
		r := stashRig(t, item(100, adena, 1000), item(102, skins, 10))
		r.w.d.Hooks.SpareSetPiece = func(it Item) bool { return it.TemplateID == skins }
		r.w.private.Known = known
		r.w.queueStash(t0)
		if r.w.req.Look != !known {
			t.Errorf("known %v: look %v, want %v", known, r.w.req.Look, !known)
		}
	}
}

// TestStashOutcome holds the stash's result: a deposit that went through shows its
// rows, one that moved nothing holds the next stash off an hour (StashOpen) and shows
// the outcome, a refusal included; and a trip's own StashOpen records the lack of a
// keeper.
func TestStashOutcome(t *testing.T) {
	r := stashRig(t, item(100, adena, 1000), item(102, skins, 10))
	if !r.w.StashOpen(t0) {
		t.Fatal("a stash is not open for a bot with a keeper on the map and none held")
	}
	r.w.queueStash(t0)
	if !r.w.Running() || !r.w.stashing {
		t.Fatal("the stash did not start")
	}
	r.w.step, r.w.rows = stepSent, nil
	r.w.list = nil
	r.w.rows = pickRowsOf(r.w.req.Deposit)
	r.w.Event(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: item(102, skins, 10)}}}, t0.Add(time.Second))
	st := r.w.Stash()
	if st.Outcome != botclient.WarehouseDone || len(st.Rows) != 1 || st.Rows[0] != (Row{TemplateID: skins, Count: 10, Object: 102}) {
		t.Fatalf("stash %+v, want done with the skins", st)
	}
	if r.w.stashing || r.w.Running() {
		t.Error("the stash is still under way")
	}
	// A refusal holds the next one off for the hour, to the second.
	r.w.stashed = Result{Outcome: botclient.WarehouseRefused, Msg: msgNotEnoughAdena, At: t0}
	if r.w.StashOpen(t0.Add(stashRetry-time.Second)) || !r.w.StashOpen(t0.Add(stashRetry)) {
		t.Error("the hold is not an hour")
	}
	// No keeper on the map: recorded as unreachable, which holds it.
	r.cfg.Travel = keeperMap(nil)
	r.w.stashed = Result{}
	if r.w.StashOpen(t0) || r.w.Stash().Outcome != botclient.WarehouseUnreachable || !r.w.Stash().At.Equal(t0) {
		t.Errorf("no keeper: stash %+v, want unreachable at once", r.w.Stash())
	}
}

// pickRowsOf are the rows of a request's deposit as the request packet carries them.
func pickRowsOf(want []Row) []botwire.WarehouseRow {
	var rows []botwire.WarehouseRow
	for _, r := range want {
		rows = append(rows, botwire.WarehouseRow{Object: r.Object, Item: r.TemplateID, Count: r.Count})
	}
	return rows
}
