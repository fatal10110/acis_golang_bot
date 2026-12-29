package project

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// A scroll posted again after its post (#1610, salememory.go): the entry the board still holds, and the
// window the visit's wait cut.

// TestPostScrollSaleDroppedEntry: a post dropped for no buyer leaves the board (#1658), so the next
// visit posts the recipe at once, with its own price and the town the bot stands in, and the workshop
// it names can claim it.
func TestPostScrollSaleDroppedEntry(t *testing.T) {
	for name, town := range map[string]int{"the same town": 0, "another town": 1} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
			r.rosterOf(shopA, 0, 5, nil, nil)
			r.armPost()
			start := at(time.Minute)
			if !r.pj.PostScrollSale(start) {
				t.Fatal("no first post")
			}
			first := r.tr.Hand().ID
			r.rosterOf(shopA, 0, 5, nil, []int32{scMid})
			r.pj.Tick(start.Add(time.Second))
			if r.tr.Hand().ID != 0 {
				t.Fatal("the post no one can buy still holds the slot")
			}
			r.rosterOf(shopB, town, 5, nil, nil)
			r.board().SetWants(shopB, []botclient.WantPiece{want(scMid, 90000)})
			if town == 1 {
				r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 20000}, Fast: true}, start)
			}
			now := start.Add(2 * time.Second)
			posted, named := r.revisit(now)
			if !posted || !slices.Equal(named, []int32{shopB}) {
				t.Fatalf("after the drop posted %v to %v, want %v", posted, named, shopB)
			}
			h := r.tr.Hand()
			if h.ID == first || h.Price != 90000 {
				t.Errorf("post %d (first %d) at %d, want a new one at 90000", h.ID, first, h.Price)
			}
			if !r.board().ClaimHandover(h.ID, shopB, town, now) {
				t.Error("the named workshop cannot claim the post")
			}
		})
	}
}

// TestPostScrollSaleOthersEntry: another customer's entry of the same recipe holds no post of the bot's.
func TestPostScrollSaleOthersEntry(t *testing.T) {
	r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
	r.rosterOf(shopA, 0, 5, nil, nil)
	r.armPost()
	now := at(time.Minute)
	r.board().PostHandoverFor(selfID+1, rMid, 0, []int32{shopA}, 100, botclient.HandoverPostTTL, now)
	if !r.pj.PostScrollSale(now) {
		t.Fatal("another customer's entry held the bot's post")
	}
}

// TestPostScrollSaleSoldEntryHeld: a done entry stays on the board to its claim's end, and the registry
// would give a second post of the recipe its id, so none is made until then.
func TestPostScrollSaleSoldEntryHeld(t *testing.T) {
	r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
	r.rosterOf(shopA, 0, 5, nil, nil)
	r.armPost()
	start := at(time.Minute)
	if !r.pj.PostScrollSale(start) {
		t.Fatal("no post")
	}
	id, b := r.tr.Hand().ID, r.board()
	if !b.ClaimHandover(id, shopA, 0, start) || !b.ReadyHandover(id, shopA, Point{}, start) || !b.DoneHandover(id, shopA, start) {
		t.Fatal("no done entry")
	}
	r.pj.Tick(start.Add(time.Second))
	r.tr.DropHandover("sold")
	// A claim lasts 10 minutes (the registry's handoverClaimTTL).
	end := start.Add(10 * time.Minute)
	if posted, named := r.revisit(end.Add(-time.Second)); posted {
		t.Fatalf("posted to %v while the board holds the done entry", named)
	}
	if posted, named := r.revisit(end); !posted || !slices.Equal(named, []int32{shopA}) {
		t.Fatalf("after the claim's end posted %v to %v, want %v", posted, named, shopA)
	}
}

// TestUnclaimedCutWindow: a workshop with no listing named on a window the visit's wait cut under
// SaleRosterTTL is not remembered; one listed in town had its own window and is.
func TestUnclaimedCutWindow(t *testing.T) {
	tests := []struct {
		name string
		shop func(r *rig) // the workshop that wants the second scroll
		// claimed is how long after the first post it is claimed; want is who a visit past the second
		// post's end names for that scroll.
		claimed time.Duration
		want    []int32
	}{
		{name: "away, the window cut", shop: func(r *rig) { r.rosterOf(shopB, 0, 5, nil, nil) }, claimed: 14 * time.Minute, want: []int32{shopB}},
		{name: "listed, its own window", shop: func(r *rig) { r.workshop(shopB, 100, 5) }, claimed: 14 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scShirt), scrollOf(11, scMid))
			// shopA carries the second scroll, so no post of it names it.
			r.rosterOf(shopA, 0, 5, nil, []int32{scMid})
			tt.shop(r)
			r.board().SetWants(shopA, []botclient.WantPiece{want(scShirt, 90000)})
			r.board().SetWants(shopB, []botclient.WantPiece{want(scMid, 50000)})
			r.armPost()
			start := at(time.Minute)
			if !r.pj.PostScrollSale(start) || r.tr.Hand().Sale != scShirt {
				t.Fatalf("first post %d, want the dearer want's %d", r.tr.Hand().Sale, scShirt)
			}
			sold := start.Add(tt.claimed)
			r.board().ClaimHandover(r.tr.Hand().ID, shopA, 0, sold)
			r.pj.Tick(sold)
			r.tr.DropHandover("sold")
			r.carry(adena(5000), scrollOf(11, scMid))
			now := sold.Add(time.Minute)
			if !r.pj.PostScrollSale(now) || r.tr.Hand().Sale != scMid {
				t.Fatal("no second post")
			}
			end := now.Add(botclient.SaleRosterTTL)
			r.pj.Tick(end)
			r.tr.DropHandover("expired")
			posted, named := r.revisit(end.Add(time.Minute))
			if posted != (tt.want != nil) || !slices.Equal(named, tt.want) {
				t.Errorf("a later visit posted %v to %v, want %v", posted, named, tt.want)
			}
		})
	}
}

// TestPostScrollSaleFailedWorkshopNextVisit: a workshop whose request failed is passed over for the
// visit's later posts alone: the next visit names it again.
func TestPostScrollSaleFailedWorkshopNextVisit(t *testing.T) {
	r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
	r.rosterOf(shopA, 0, 5, nil, nil)
	r.armPost()
	start := at(time.Minute)
	if !r.pj.PostScrollSale(start) {
		t.Fatal("no post")
	}
	h := r.tr.Hand()
	if !r.board().ClaimHandover(h.ID, shopA, 0, start) {
		t.Fatal("no claim")
	}
	r.pj.Tick(start) // the post is answered
	h.Failed, h.Crafter = true, shopA
	r.pj.Tick(start.Add(time.Second))
	if !slices.Equal(r.pj.passed, []int32{shopA}) || h.ID != 0 {
		t.Fatalf("passed %v, slot %d, want the workshop passed over and the slot free", r.pj.passed, h.ID)
	}
	if posted, named := r.revisit(start.Add(2 * time.Second)); !posted || !slices.Equal(named, []int32{shopA}) {
		t.Fatalf("the next visit posted %v to %v, want %v", posted, named, shopA)
	}
}

// TestPostScrollSaleReleasedNotRemembered: a post the seller takes off the board unclaimed, dead or out
// of the town (#1658), had no whole window: the next visit names its workshop again.
func TestPostScrollSaleReleasedNotRemembered(t *testing.T) {
	tests := map[string]func(r *rig, now time.Time){
		"died": func(r *rig, now time.Time) {
			r.w.Self.Dead = true
			r.tr.HandoverTick(now)
			r.w.Self.Dead = false
		},
		"left town": func(r *rig, now time.Time) {
			r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 100000}, Fast: true}, now)
			r.tr.HandoverTick(now)
			r.tr.HandoverTick(now.Add(time.Minute))
			r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, now)
		},
	}
	for name, end := range tests {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, nil, noProject, adena(5000), scrollOf(10, scMid))
			r.rosterOf(shopA, 0, 5, nil, nil)
			r.armPost()
			start := at(time.Minute)
			if !r.pj.PostScrollSale(start) {
				t.Fatal("no post")
			}
			id := r.tr.Hand().ID
			end(r, start.Add(time.Second))
			if r.tr.Hand().ID != 0 || slices.ContainsFunc(r.pj.d.Market.Board(start).Handovers(), func(h Handover) bool { return h.ID() == id }) {
				t.Fatalf("slot %d: the post is still held or on the board", r.tr.Hand().ID)
			}
			next := start.Add(5 * time.Minute)
			r.pj.Tick(next)
			if posted, named := r.revisit(next); !posted || !slices.Equal(named, []int32{shopA}) {
				t.Fatalf("the next visit posted %v to %v, want %v", posted, named, shopA)
			}
		})
	}
}
