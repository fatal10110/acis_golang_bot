package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// stored is the chain's materials in the private warehouse: two X, a Y and a Z.
func stored(extra ...botclient.WarehouseItem) []botclient.WarehouseItem {
	return append([]botclient.WarehouseItem{
		{ObjectID: 901, TemplateID: chainX, Count: 2},
		{ObjectID: 902, TemplateID: chainY, Count: 1},
		{ObjectID: 903, TemplateID: chainZ, Count: 1},
	}, extra...)
}

// newStoredRig is a rig with nothing carried but adena, the chain's materials in the
// private warehouse, a keeper in sight and the chain of the shirt planned over them.
func newStoredRig(t *testing.T) *rig {
	t.Helper()
	return newStoredRigDP(t, datapackOf())
}

// newStoredRigDP is newStoredRig over datapack dp.
func newStoredRigDP(t *testing.T, dp *datapack.Datapack) *rig {
	t.Helper()
	r := newRigDP(t, dp, func(p *botclient.Persona) { p.Supply.Extra = nil }, adena(1000000))
	r.useWarehouse()
	r.useGear()
	r.know(stored()...)
	r.m.chain.seen = map[int32]seenWorkshop{crafter: {fees: allChainFee, maxMP: 500, read: t0}}
	r.m.ChainTick(t0)
	if recipe, _ := r.m.ChainRecipe(); recipe != chainTop {
		t.Fatalf("chain recipe = %d, want the top recipe", recipe)
	}
	return r
}

// withdrawn is the withdrawal frame of rows.
func withdrawn(rows ...botwire.WarehouseRow) []byte {
	return botwire.EncodeWarehouseRequest(opcode.GameClientSendWarehouseWithdraw, rows)
}

// TestQueueChain starts the customer chain's withdrawal once a town arrival made it due:
// the stored materials of every step, in object order, as a request of the chain's source.
func TestQueueChain(t *testing.T) {
	r := newStoredRig(t)
	now := at(time.Hour)
	r.m.QueueChain(now)
	if r.wh.Running() {
		t.Fatal("a withdrawal started before a town arrival made it due")
	}
	r.m.Arrived()
	if !r.m.chainPending(now) {
		t.Fatal("a due withdrawal with stored materials is not pending")
	}
	r.m.QueueChain(now)
	if !r.wh.Running() || r.wh.From() != warehouse.SourceChain || r.m.chain.due {
		t.Fatalf("running %v from %d due %v, want the chain's request running and the due spent", r.wh.Running(), r.wh.From(), r.m.chain.due)
	}
	if !r.m.chainPending(now) {
		t.Fatal("a running chain request is not pending")
	}
	a, ok := r.drive(now, stored()...)
	want := withdrawn(botwire.WarehouseRow{Object: 901, Item: chainX, Count: 2}, botwire.WarehouseRow{Object: 902, Item: chainY, Count: 1}, botwire.WarehouseRow{Object: 903, Item: chainZ, Count: 1})
	if !ok || string(a.Payload()) != string(want) {
		t.Fatalf("withdrawal %x %v, want %x", a.Payload(), ok, want)
	}
}

// TestQueueChainHolds starts nothing while the chain is not the market's to withdraw: a
// project's, a shop visit, a request already running, or with nothing stored to take.
func TestQueueChainHolds(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
	}{
		{name: "the project's chain", setup: func(r *rig) {
			r.m.d.Hooks.ProjectOpen = func() (int32, int32) { return chainTop, shirt }
			r.m.d.Hooks.ProjectOn = func() bool { return true }
		}},
		{name: "a request running", setup: func(r *rig) {
			r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, at(time.Hour))
		}},
		{name: "the open is not due", setup: func(r *rig) {
			r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, at(time.Hour))
			r.drive(at(time.Hour), stored()...)
		}},
		{name: "nothing stored", setup: func(r *rig) {
			r.m.chain.keep = map[int32]bool{}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newStoredRig(t)
			r.m.Arrived()
			tc.setup(r)
			from, running := r.wh.From(), r.wh.Running()
			r.m.QueueChain(at(time.Hour + 10*time.Second))
			if r.wh.Running() != running || r.wh.From() != from || r.wh.Running() && r.wh.From() == warehouse.SourceChain {
				t.Fatalf("the chain's request started: running %v from %d", r.wh.Running(), r.wh.From())
			}
		})
	}
}

// TestQueueChainKeptProject is that a kept project whose option is off does not own the chain: the
// market withdraws it as the customer's, as the present brain does (projectChain reads the option).
func TestQueueChainKeptProject(t *testing.T) {
	for _, on := range []bool{false, true} {
		r := newStoredRig(t)
		r.m.Arrived()
		r.m.d.Hooks.ProjectOpen = func() (int32, int32) { return chainTop, shirt }
		r.m.d.Hooks.ProjectOn = func() bool { return on }
		if pending := r.m.chainPending(at(time.Hour)); pending == on {
			t.Errorf("option on %v: the chain is pending = %v, want %v", on, pending, !on)
		}
		r.m.QueueChain(at(time.Hour))
		if started := r.wh.Running() && r.wh.From() == warehouse.SourceChain; started == on {
			t.Errorf("option on %v: the chain's request started = %v, want %v", on, started, !on)
		}
	}
}

// TestUnlinked asks again at once after a keeper that links no private warehouse.
func TestUnlinked(t *testing.T) {
	r := newStoredRig(t)
	r.m.Unlinked(at(time.Hour))
	if !r.wh.Running() || r.wh.From() != warehouse.SourceChain {
		t.Fatalf("running %v from %d, want the chain's request at the next keeper", r.wh.Running(), r.wh.From())
	}
}

// TestChainWithdrawBounds takes only the steps the fees and the stock cover: the fee of
// the first step alone leaves the others for a later visit.
func TestChainWithdrawBounds(t *testing.T) {
	r := newStoredRig(t)
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000 + 100)}}, t0)
	rows := r.m.chainWithdraw(at(time.Hour))
	if len(rows) != 1 || rows[0].TemplateID != chainX || rows[0].Count != 2 {
		t.Fatalf("rows %v, want the first step's two X only", rows)
	}
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000)}}, t0)
	if rows := r.m.chainWithdraw(at(time.Hour)); len(rows) != 0 {
		t.Fatalf("rows %v with no adena past the reserve, want none", rows)
	}
}

// TestStoredOf lists the private warehouse's rows of the kept templates by object, none
// while it is unknown.
func TestStoredOf(t *testing.T) {
	r := newRig(t, nil)
	r.useWarehouse()
	keep := map[int32]bool{chainX: true, chainZ: true}
	if got := r.m.StoredOf(keep); got != nil {
		t.Fatalf("StoredOf = %v with the warehouse unknown, want none", got)
	}
	r.know(append(stored(), botclient.WarehouseItem{ObjectID: 900, TemplateID: skinTpl, Count: 5})...)
	want := []botclient.WarehouseRow{{TemplateID: chainX, Count: 2, Object: 901}, {TemplateID: chainZ, Count: 1, Object: 903}}
	if got := r.m.StoredOf(keep); !slices.Equal(got, want) {
		t.Fatalf("StoredOf = %v, want %v", got, want)
	}
}

// TestStepShares splits a need's takes between its steps bottom-up, the carried stock and
// the products of the earlier steps used first; a step the takes do not cover is short.
func TestStepShares(t *testing.T) {
	r := newRig(t, nil)
	need := craftplan.Need{
		Steps: []craftplan.Step{{Recipe: chainLow, Times: 1}, {Recipe: chainMid, Times: 1}, {Recipe: chainTop, Times: 1}},
		Takes: []datapack.Ingredient{{ItemID: chainX, Count: 2}, {ItemID: chainY, Count: 1}, {ItemID: chainZ, Count: 1}},
	}
	got := r.m.StepShares(need, nil)
	if len(got) != 3 || got[0].Take[chainX] != 2 || got[1].Take[chainY] != 1 || got[2].Take[chainZ] != 1 || got[0].Short || got[1].Short || got[2].Short {
		t.Fatalf("shares %+v, want each step's own materials and none short", got)
	}
	got = r.m.StepShares(need, map[int32]int64{chainY: 1})
	if got[1].Take[chainY] != 0 || got[1].Short {
		t.Fatalf("shares %+v, want the carried Y used first", got)
	}
	need.Takes = need.Takes[:2]
	if got = r.m.StepShares(need, nil); !got[2].Short {
		t.Fatalf("shares %+v, want the top step short of its Z", got)
	}
}
