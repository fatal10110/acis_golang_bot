package project

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The posts no workshop claimed (#1610, salememory.go).

// noProject keeps a Tick from opening a project on a carried scroll, which would keep it from the sale.
func noProject(p *botclient.Persona) { p.Project.Enabled = false }

// postedTo is the workshops the customer's live post names, nil for none.
func (r *rig) postedTo(now time.Time) []int32 {
	v, _ := r.board().Snapshot(0, now)
	for _, h := range v.Handovers() {
		if h.ID() == r.tr.Hand().ID {
			return h.Crafters()
		}
	}
	return nil
}

// unclaimed posts the visit's scroll at now, lets it run past every window unclaimed and frees the
// slot as the handover rule does, returning when the project saw it gone.
func (r *rig) unclaimed(now time.Time) time.Time {
	r.t.Helper()
	if !r.pj.PostScrollSale(now) {
		r.t.Fatal("no post")
	}
	end := now.Add(botclient.SaleRosterTTL + time.Second)
	r.pj.Tick(end)
	r.tr.DropHandover("expired")
	return end
}

// revisit is a later town visit at now.
func (r *rig) revisit(now time.Time) (posted bool, named []int32) {
	r.pj.Arrived()
	r.armPost()
	if !r.pj.PostScrollSale(now) {
		return false, nil
	}
	return true, r.postedTo(now)
}

// TestUnclaimedScrollNotReposted: a scroll whose post expired unclaimed is not posted again to the same
// workshops on a later visit, until the board changes for one of them or saleRemember passed.
func TestUnclaimedScrollNotReposted(t *testing.T) {
	const late = int32(0x7003)
	listedShop := func(r *rig) { r.workshop(shopA, 100, 5) }
	awayShop := func(r *rig) { r.rosterOf(shopA, 0, 5, nil, nil) }
	wanting := func(price int64) func(*rig) {
		return func(r *rig) { r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, price)}) }
	}
	tests := []struct {
		name  string
		setup []func(r *rig)
		// change is the board's change between the two visits; later the second visit's time past the
		// first post's end.
		change func(r *rig)
		later  time.Duration
		want   []int32 // the workshops the second visit's post names, nil for no post
	}{
		{name: "nothing changed", setup: []func(*rig){listedShop}},
		{name: "nothing changed, a workshop out hunting", setup: []func(*rig){awayShop}},
		{name: "nothing changed, still wanted at the same price", setup: []func(*rig){listedShop, wanting(100)}},
		{name: "nothing changed, a lower want", setup: []func(*rig){listedShop, wanting(100)}, change: wanting(90)},
		{name: "a new want", setup: []func(*rig){listedShop}, change: wanting(100), want: []int32{shopA}},
		{name: "a higher price", setup: []func(*rig){listedShop, wanting(100)}, change: wanting(101), want: []int32{shopA}},
		{name: "a workshop newly listed in town", setup: []func(*rig){awayShop}, change: listedShop, want: []int32{shopA}},
		{name: "another workshop is named alone", setup: []func(*rig){listedShop}, change: func(r *rig) { r.rosterOf(late, 0, 5, nil, nil) }, want: []int32{late}},
		{name: "the time not yet passed", setup: []func(*rig){listedShop}, later: saleRemember - time.Second},
		{name: "the time passed", setup: []func(*rig){listedShop}, later: saleRemember, want: []int32{shopA}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
			for _, f := range tt.setup {
				f(r)
			}
			r.armPost()
			end := r.unclaimed(at(time.Minute))
			if tt.change != nil {
				tt.change(r)
			}
			now := end.Add(max(tt.later, time.Second))
			posted, named := r.revisit(now)
			if posted != (tt.want != nil) || !slices.Equal(named, tt.want) {
				t.Fatalf("second visit posted %v to %v, want %v", posted, named, tt.want)
			}
		})
	}
}

// TestUnclaimedMemoryIsPerScrollAndTown: the memory is of the scroll in the town the post named: another
// scroll goes to the same workshop, and a workshop that moved town is asked there.
func TestUnclaimedMemoryIsPerScrollAndTown(t *testing.T) {
	r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scShirt), scrollOf(11, scMid))
	r.rosterOf(shopA, 0, 5, nil, nil)
	r.armPost()
	end := r.unclaimed(at(time.Minute))
	r.pj.Arrived()
	if o := r.pj.offers(0, end); len(o) != 1 || o[0].scroll != scMid {
		t.Fatalf("offers %+v, want the other scroll alone", o)
	}
	r.rosterOf(shopA, 1, 5, nil, nil)
	if o := r.pj.offers(1, end); len(o) != 2 {
		t.Fatalf("offers %+v in the workshop's new town, want both scrolls", o)
	}
}

// TestUnclaimedMemoryNotWritten: only a post gone unclaimed with its scroll still carried is
// remembered.
func TestUnclaimedMemoryNotWritten(t *testing.T) {
	now := at(time.Minute)
	for _, tt := range []struct {
		name   string
		answer func(r *rig, id int)
	}{
		{name: "claimed, the claim then lapsed", answer: func(r *rig, id int) {
			if !r.board().ClaimHandover(id, shopA, 0, now) {
				t.Fatal("no claim")
			}
			r.pj.Tick(now)
		}},
		{name: "the scroll gone", answer: func(r *rig, _ int) { r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(5000)}}, now) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
			r.rosterOf(shopA, 0, 5, nil, nil)
			r.armPost()
			if !r.pj.PostScrollSale(now) {
				t.Fatal("no post")
			}
			tt.answer(r, r.tr.Hand().ID)
			r.pj.Tick(now.Add(time.Hour / 2))
			if len(r.pj.unsold) != 0 || r.pj.pending.id != 0 {
				t.Fatalf("unsold %v pending %d, want neither", r.pj.unsold, r.pj.pending.id)
			}
		})
	}
}

// TestPostScrollSaleNoBuyerLeft: a still unclaimed post none of whose workshops can buy the scroll any
// more is dropped at once, the next scroll posted; one that one still may buy, or that was claimed, is
// kept.
func TestPostScrollSaleNoBuyerLeft(t *testing.T) {
	now := at(time.Minute)
	for _, tt := range []struct {
		name    string
		change  func(r *rig, id int)
		dropped bool
	}{
		{name: "nothing changed", change: func(*rig, int) {}},
		{name: "each carries it or knows it", dropped: true, change: func(r *rig, _ int) {
			r.rosterOf(shopA, 0, 5, nil, []int32{scShirt})
			r.rosterOf(shopB, 0, 5, []int32{rShirt}, nil)
		}},
		{name: "one still may buy it", change: func(r *rig, _ int) { r.rosterOf(shopA, 0, 5, nil, []int32{scShirt}) }},
		{name: "one is off the roster", change: func(r *rig, _ int) {
			r.rosterOf(shopA, 0, 5, nil, []int32{scShirt})
			r.board().SetRoster(shopB, nil)
		}},
		{name: "claimed", change: func(r *rig, id int) {
			if !r.board().ClaimHandover(id, shopA, 0, now) {
				t.Fatal("no claim")
			}
			r.rosterOf(shopA, 0, 5, nil, []int32{scShirt})
			r.rosterOf(shopB, 0, 5, nil, []int32{scShirt})
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scShirt), scrollOf(11, scMid))
			r.rosterOf(shopA, 0, 5, nil, nil)
			r.rosterOf(shopB, 0, 5, nil, nil)
			r.armPost()
			if !r.pj.PostScrollSale(now) {
				t.Fatal("no post")
			}
			id := r.tr.Hand().ID
			tt.change(r, id)
			r.pj.Tick(now)
			if got := r.tr.Hand().ID == 0; got != tt.dropped {
				t.Fatalf("slot %d, dropped %v want %v", r.tr.Hand().ID, got, tt.dropped)
			}
			if !tt.dropped {
				return
			}
			if !r.logged("recipe hand-over over", `"why":"no buyer"`) || len(r.pj.unsold) != 0 {
				t.Fatalf("unsold %v, want the drop logged and nothing remembered", r.pj.unsold)
			}
			if !r.pj.PostScrollSale(now) || r.tr.Hand().Sale != scMid {
				t.Fatalf("sale %d, want the next scroll posted at once", r.tr.Hand().Sale)
			}
		})
	}
}

// TestPostScrollSaleVisitBound: the visit waits on its posts one roster window from the first, not a window
// a post: a later post waits what is left, and none is made with less than HandoverPostTTL left.
func TestPostScrollSaleVisitBound(t *testing.T) {
	start := at(time.Minute)
	for _, tt := range []struct {
		name string
		away bool
		// next is when the second post is asked, past the first.
		next   time.Duration
		posted bool
		// window is the second post's, 0 for none.
		window time.Duration
	}{
		{name: "a window left", next: botclient.HandoverPostTTL, posted: true, window: botclient.HandoverPostTTL},
		{name: "a roster post waits what is left", away: true, next: botclient.SaleRosterTTL - 8*time.Minute, posted: true, window: 8 * time.Minute},
		{name: "exactly an in-town window left", away: true, next: botclient.SaleRosterTTL - botclient.HandoverPostTTL, posted: true, window: botclient.HandoverPostTTL},
		{name: "too little left", next: botclient.SaleRosterTTL - botclient.HandoverPostTTL + time.Second},
		{name: "the first post took it all", away: true, next: botclient.SaleRosterTTL},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scShirt), scrollOf(11, scMid))
			if tt.away {
				r.rosterOf(shopA, 0, 5, nil, nil)
			} else {
				r.workshop(shopA, 100, 5)
			}
			r.armPost()
			if !r.pj.PostScrollSale(start) {
				t.Fatal("no first post")
			}
			r.tr.DropHandover("sold")
			now := start.Add(tt.next)
			if got := r.pj.PostScrollSale(now); got != tt.posted {
				t.Fatalf("second post %v, want %v", got, tt.posted)
			}
			if !tt.posted {
				if r.pj.again {
					t.Fatal("the visit may still post")
				}
				// A next visit starts the bound over.
				r.pj.Arrived()
				r.armPost()
				if !r.pj.PostScrollSale(now) {
					t.Fatal("no post of a new visit")
				}
				return
			}
			if r.postedTo(now.Add(tt.window-time.Second)) == nil || r.postedTo(now.Add(tt.window)) != nil {
				t.Fatalf("the second post does not wait %v", tt.window)
			}
		})
	}
}

// TestPostScrollSaleNamesNoKnower: a listing carries no book, so a workshop whose roster entry holds the
// recipe is named by no post though it has a store open, whatever town the entry says.
func TestPostScrollSaleNamesNoKnower(t *testing.T) {
	for _, town := range []int{0, 1} {
		r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
		r.workshop(shopA, 100, 5)
		r.workshop(shopB, 1500, 5)
		r.rosterOf(shopA, town, 5, []int32{rMid}, nil)
		if owners, _ := r.pj.saleOwners(scMid, 0, t0); !slices.Equal(owners, []int32{shopB}) {
			t.Fatalf("roster town %d: owners %v, want the workshop that does not know it", town, owners)
		}
	}
}

// TestUnclaimedScrollElsewhere: a withheld scroll is still the wanted one the valuables leave alone, is
// not withdrawn from the warehouse for a post, and a town whose workshops were not asked may take it
// (SaleTown).
func TestUnclaimedScrollElsewhere(t *testing.T) {
	r := tripRig(t, 1000, noProject, adena(5000), scrollOf(10, scMid))
	r.workshop(shopA, 100, 5)
	r.workshop(shopB, farX+100, 5)
	r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 50000)})
	r.board().SetWants(shopB, []botclient.WantPiece{want(scMid, 50000)})
	now := at(time.Minute)
	if got := r.pj.SaleTown(now); got != (Point{}) {
		t.Fatalf("SaleTown = %v, want the own town's", got)
	}
	r.armPost()
	end := r.unclaimed(now)
	r.pj.Tick(end.Add(wantedEvery))
	if !r.pj.Wanted(scMid) {
		t.Fatal("a withheld scroll is a valuable")
	}
	if got := r.pj.SaleTown(end); got != (Point{X: farX}) {
		t.Fatalf("SaleTown = %v, want the far town's: the own town's workshop was asked", got)
	}
}

// TestUnclaimedScrollStaysStored: a stored scroll whose every workshop left a post of it unclaimed is not
// withdrawn for another, until the board changes for it.
func TestUnclaimedScrollStaysStored(t *testing.T) {
	r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
	r.workshop(shopA, 100, 5)
	r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 50000)})
	r.armPost()
	end := r.unclaimed(at(time.Minute))
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(5000)}}, end)
	r.know(stored(50, scMid, 1))
	r.pj.Arrived()
	if rows := r.pj.saleRows(end); rows != nil {
		t.Fatalf("rows %v, want the withheld scroll stored", rows)
	}
	r.board().SetWants(shopA, []botclient.WantPiece{want(scMid, 50001)})
	if rows := r.pj.saleRows(end); len(rows) != 1 {
		t.Fatalf("rows %v, want the scroll withdrawn once the want rose", rows)
	}
}

// TestPostScrollSaleNoBuyerLeftOtherSlot: a dead post the customer's slot no longer holds drops nothing
// the slot holds now.
func TestPostScrollSaleNoBuyerLeftOtherSlot(t *testing.T) {
	now := at(time.Minute)
	r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
	r.rosterOf(shopA, 0, 5, nil, nil)
	r.armPost()
	if !r.pj.PostScrollSale(now) {
		t.Fatal("no post")
	}
	r.tr.Hand().ID++
	r.rosterOf(shopA, 0, 5, nil, []int32{scMid})
	r.pj.Tick(now)
	if r.tr.Hand().ID == 0 {
		t.Fatal("another hand-over was dropped for the dead post")
	}
}
