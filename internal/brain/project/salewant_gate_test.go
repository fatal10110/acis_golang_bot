package project

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// boardVersion is the version of the rig's board at now.
func (r *rig) boardVersion(now time.Time) uint64 {
	v, _ := r.board().Snapshot(0, now)
	return v.Version()
}

// lookAgain looks into the private warehouse again, an hour past the last look, and finds items.
func (r *rig) lookAgain(items ...botclient.WarehouseItem) {
	r.t.Helper()
	later := at(time.Hour)
	if !r.wh.StartPrivate(warehouse.SourceLook, warehouse.Request{Look: true, Reach: 5000}, later) {
		r.t.Fatal("the second look did not start")
	}
	r.drive(later, items...)
}

// TestWantedSeesEveryInput changes, one at a time, each thing a reading of the wanted scrolls reads and
// asks the next reading to answer anew (#1613): a reading is kept while the board's version, the held
// scrolls the bot may sell, its object id and a recipe page's room stand, so a change they miss would
// leave the old answer. For an input that is not the board's the version must not move, or it would
// hide a miss.
func TestWantedSeesEveryInput(t *testing.T) {
	now := at(time.Minute)
	mid10, shirt11 := scrollOf(10, scMid), scrollOf(11, scShirt)
	wantMid := func(r *rig) { r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)}) }
	bag := func(items ...botclient.Item) func(*rig) {
		return func(r *rig) {
			r.w.Apply(botclient.ItemList{Items: append([]botclient.Item{adena(5000)}, items...)}, now)
		}
	}
	// publish replaces the workshops' listings by one of shopA.
	listing := func(createItem int32, recipes ...int32) botclient.MarketListing {
		var l botclient.MarketListing
		l.SetKind(botclient.StoreKindManufacture)
		l.SetOwner(shopA)
		l.SetName("crafter")
		l.SetCreateItem(createItem)
		l.SetMaxMP(500)
		var rows []botclient.MarketCraftRow
		for _, id := range recipes {
			var row botclient.MarketCraftRow
			row.SetRecipe(id)
			row.SetFee(10)
			rows = append(rows, row)
		}
		l.SetCraft(rows)
		return l
	}
	relist := func(createItem int32, recipes ...int32) func(*rig) {
		return func(r *rig) {
			// The rig's one listing is the first place claimed.
			if !r.board().Publish(1, listing(createItem, recipes...), now) {
				r.t.Fatal("the board refused the listing")
			}
		}
	}
	// roster names a second workshop, the only one that wants the scroll, with no store open.
	const away = int32(0x7003)
	roster := func(createItem int32, book, skip []int32) func(*rig) {
		return func(r *rig) { r.rosterOf(away, 0, createItem, book, skip) }
	}
	awayWants := func(r *rig) { r.board().SetWants(away, []botclient.WantPiece{want(scMid, 55000)}) }
	tests := []struct {
		name          string
		items         []botclient.Item
		setup, change func(r *rig)
		board         bool // the change is the board's
		before, after bool // Wanted(scMid)
	}{
		{name: "the scroll looted", items: []botclient.Item{shirt11}, setup: wantMid, change: bag(mid10, shirt11), after: true},
		{name: "the scroll gone", items: []botclient.Item{mid10, shirt11}, setup: wantMid, change: bag(shirt11), before: true},
		{name: "the last scroll gone and back on a still board", items: []botclient.Item{mid10}, setup: wantMid, change: func(r *rig) {
			bag()(r)
			r.pj.saleTick(now.Add(wantedEvery))
			if r.pj.Wanted(scMid) {
				r.t.Fatal("wanted with no scroll held")
			}
			bag(mid10)(r)
		}, before: true, after: true},
		{name: "the scroll stored", items: []botclient.Item{shirt11}, setup: wantMid, change: func(r *rig) { r.know(stored(50, scMid, 1)) }, after: true},
		{
			name: "the stored scroll gone", items: []botclient.Item{shirt11}, setup: func(r *rig) { wantMid(r); r.know(stored(50, scMid, 1)) },
			change: func(r *rig) { r.lookAgain() }, before: true,
		},
		{name: "a project opened on the scroll", items: []botclient.Item{mid10}, setup: wantMid, change: func(r *rig) {
			r.pj.d.Book = botclient.NewProjectBook(&botclient.Project{Recipe: rMid, Product: mid, Started: t0})
		}, before: true},
		{name: "the grade sold raised", items: []botclient.Item{mid10}, setup: wantMid, change: func(r *rig) { r.p.Project.SellGrade = 2 }, before: true},
		{name: "the scroll kept aside for a party's hand-over", items: []botclient.Item{mid10}, setup: wantMid, change: func(r *rig) { r.useParty(scMid) }, before: true},
		{name: "an intermediate's scroll wanted by the demand tick", items: []botclient.Item{mid10}, setup: func(r *rig) {
			wantMid(r)
			delete(r.tm.Grades(), mid)
			delete(r.tm.Equipment(), mid)
		}, change: func(r *rig) { r.mk.DemandTick(now) }, after: true},
		{name: "the bot the workshop itself", items: []botclient.Item{mid10}, setup: wantMid, change: func(r *rig) { r.w.Self.ObjectID = shopA }, before: true},
		{name: "a want made", items: []botclient.Item{mid10}, change: wantMid, board: true, after: true},
		{name: "a want gone", items: []botclient.Item{mid10}, setup: wantMid, change: func(r *rig) { r.board().SetWants(shopA, nil) }, board: true, before: true},
		{name: "the wanting workshop learns the recipe", items: []botclient.Item{mid10}, setup: wantMid, change: relist(5, rMid), board: true, before: true},
		{name: "the wanting workshop's level falls", items: []botclient.Item{mid10}, setup: wantMid, change: relist(0), board: true, before: true},
		{name: "a workshop with no store joins the roster", items: []botclient.Item{mid10}, setup: awayWants, change: roster(5, nil, nil), board: true, after: true},
		{
			name: "the roster's book gains the recipe", items: []botclient.Item{mid10}, setup: func(r *rig) { awayWants(r); roster(5, nil, nil)(r) },
			change: roster(5, []int32{rMid}, nil), board: true, before: true,
		},
		{
			name: "the roster skips the scroll", items: []botclient.Item{mid10}, setup: func(r *rig) { awayWants(r); roster(5, nil, nil)(r) },
			change: roster(5, nil, []int32{scMid}), board: true, before: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, nil, append([]botclient.Item{adena(5000)}, tt.items...)...)
			r.workshop(shopA, 100, 5)
			if tt.setup != nil {
				tt.setup(r)
			}
			r.pj.saleTick(now)
			if got := r.pj.Wanted(scMid); got != tt.before {
				t.Fatalf("Wanted = %v before the change, want %v", got, tt.before)
			}
			version := r.boardVersion(now)
			tt.change(r)
			if moved := r.boardVersion(now) != version; moved != tt.board {
				t.Fatalf("the board moved %v, want %v", moved, tt.board)
			}
			next := now.Add(2 * wantedEvery)
			r.pj.saleTick(next)
			if got := r.pj.Wanted(scMid); got != tt.after {
				t.Fatalf("Wanted = %v after the change, want %v", got, tt.after)
			}
		})
	}
}

// TestWantedKeptWhileNothingChanged is that a reading made of what the last one was made of is not
// worked out again (#1613): the set stands as it was made, at any later decision.
func TestWantedKeptWhileNothingChanged(t *testing.T) {
	// Four scrolls, held in no order of their own: the reading is the same all the same.
	r := newRig(t, nil, nil, adena(5000), scrollOf(10, scMid), scrollOf(11, scShirt), scrollOf(12, scProd), scrollOf(13, scShot))
	r.workshop(shopA, 100, 5)
	r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 55000)})
	r.pj.saleTick(at(time.Minute))
	// A mark a working out would drop.
	r.pj.wanted[0] = true
	for i := range 20 {
		r.pj.saleTick(at(time.Minute + time.Duration(i+1)*wantedEvery))
	}
	if !r.pj.Wanted(0) || !r.pj.Wanted(scMid) {
		t.Fatalf("set %v, want the one made before", r.pj.wanted)
	}
}
