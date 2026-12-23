package warehouse

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestUnlinkedStartsTheNextKeeper holds the contract the gear, project and chain
// sources build on: a private request ends at a keeper that links no private
// warehouse, the source is told (Unlinked) and starts its request again at once
// (StartPrivate), and the same Rule call writes that request's first frame, toward
// the next, unmarked keeper.
func TestUnlinkedStartsTheNextKeeper(t *testing.T) {
	r := newRig(t)
	r.keeperAt(objA, keeperA, 100)
	r.keeperAt(objB, keeperB, 300)
	var started bool
	r.w.d.Unlinked = func(s Source, now time.Time) {
		r.told = append(r.told, s)
		started = r.w.StartPrivate(s, privLook, now)
	}
	r.w.Put(SourceProject, privLook)
	r.rule(t0)
	r.world.Apply(botclient.MyTargetSelected{ObjectID: objA}, t0)
	r.rule(t0.Add(time.Second))
	pg := page(objA, "Chat 0")
	r.world.Apply(pg, t0)
	r.w.Event(pg, t0)
	r.w.firstPage = true
	at := t0.Add(2 * time.Second)
	a, ok := r.rule(at)
	if !slices.Equal(r.told, []Source{SourceProject}) || !started || !r.w.NoPrivate(keeperA) {
		t.Fatalf("told %v started %v marked %v, want the project told, its request started, the keeper marked", r.told, started, r.w.NoPrivate(keeperA))
	}
	if !ok || a.Kind() != botclient.ActSelect || a.Object() != objB || !r.w.Running() || r.w.From() != SourceProject || r.w.v.NPCID() != keeperB {
		t.Fatalf("the call wrote %v %v running %v from %d to keeper %d, want the click on the next keeper %d for the project",
			a.Kind(), ok, r.w.Running(), r.w.From(), r.w.v.NPCID(), keeperB)
	}
}

// TestStoredRows holds the private warehouse's rows the hunt reads (spots' Stored):
// the template, count and object id of each stack known; none for none known.
func TestStoredRows(t *testing.T) {
	r := newRig(t)
	if got := r.w.Stored(); got != nil {
		t.Fatalf("Stored before a look = %v, want none", got)
	}
	r.w.private.Contents = []botclient.WarehouseItem{
		{ObjectID: 501, TemplateID: skins, Count: 7, Enchant: 2},
		{ObjectID: 502, TemplateID: ore, Count: 100},
	}
	want := []Row{{TemplateID: skins, Count: 7, Object: 501}, {TemplateID: ore, Count: 100, Object: 502}}
	if got := r.w.Stored(); !slices.Equal(got, want) {
		t.Fatalf("Stored = %v, want %v", got, want)
	}
}

// TestPrivateDepositKeepsTheEnchant holds what a private deposit adds to the known
// contents: a stack that merges into a held one adds its count, one that does not
// is a row of its own with the object id and the enchant of the deposit list's.
func TestPrivateDepositKeepsTheEnchant(t *testing.T) {
	r := newRig(t)
	r.w.private.Known = true
	r.w.private.Contents = []botclient.WarehouseItem{{ObjectID: 501, TemplateID: ore, Count: 100}}
	r.w.req = Request{Private: true, Deposit: []Row{{TemplateID: skins, Count: 1, Object: 102}}}
	r.w.list = []botclient.WarehouseItem{{ObjectID: 102, TemplateID: skins, Count: 1, Enchant: 4}}
	r.w.rows = pickRowsOf(r.w.req.Deposit)
	r.w.trackContents()
	want := []botclient.WarehouseItem{
		{ObjectID: 501, TemplateID: ore, Count: 100},
		{ObjectID: 102, TemplateID: skins, Count: 1, Enchant: 4},
	}
	if !slices.Equal(r.w.private.Contents, want) {
		t.Fatalf("contents %+v, want %+v", r.w.private.Contents, want)
	}
}
