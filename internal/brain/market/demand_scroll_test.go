package market

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The scroll sale's fixture: recipe chainTop makes the shirt, a C-grade product (the tally's
// grade), and is taught by scrollTop, which has a reference price.
const (
	scrollTop    = int32(9500)
	scrollTopObj = int32(0x30000f01)
	gradeC       = 2
)

// scrollRig is a rig on a board of two towns whose recipe chainTop has a scroll of a C-grade
// product: the bot sells the graded scrolls to workshops (SellScrolls, SellGrade D).
func scrollRig(t *testing.T, items ...botclient.Item) (*rig, *botclient.StoreRegistry) {
	t.Helper()
	dp := datapackOf()
	top := dp.Recipes[chainTop]
	top.ScrollID = scrollTop
	dp.Recipes[chainTop] = top
	dp.Prices[scrollTop] = 2000
	dp.Grades = map[int32]int{shirt: gradeC}
	r := newRigDP(t, dp, func(p *botclient.Persona) {
		p.Supply.Extra = nil
		p.Project.SellScrolls, p.Project.SellGrade = true, 1
	}, items...)
	reg := botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, r.tm, 5, 150)
	r.cfg.Market = reg
	r.m.d.Now = func() time.Time { return t0 }
	r.m.d.Log = slog.New(slog.NewTextHandler(&r.log, nil))
	return r, reg
}

// TestSaleScroll holds the scrolls the bot keeps for a sale to a workshop: a recipe scroll with a
// reference price of a product at SellGrade or above, with the option on, that is not the open
// project's scroll. The market keeps it (Keeps, also while saleItems asks what the bot keeps for its
// own use), and the warehouse's SaleScroll is the same answer; it has a sale route, as does an item
// no recipe teaches, while a workshop has none for a scroll.
func TestSaleScroll(t *testing.T) {
	scroll := botclient.Item{ObjectID: scrollTopObj, TemplateID: scrollTop, Count: 1}
	tests := []struct {
		name string
		edit func(r *rig)
		want bool
	}{
		{name: "a graded scroll", want: true},
		{name: "the option off", edit: func(r *rig) { r.p.Project.SellScrolls = false }},
		{name: "a product under SellGrade", edit: func(r *rig) { r.p.Project.SellGrade = gradeC + 1 }},
		{name: "no reference price", edit: func(r *rig) { delete(r.tm.Prices(), scrollTop) }},
		{name: "the open project's scroll", edit: func(r *rig) {
			r.m.d.Hooks.ProjectOpen = func() (int32, int32) { return chainTop, shirt }
			r.m.d.Hooks.ProjectOn = func() bool { return true }
		}},
		{name: "a kept project's scroll with the option off", edit: func(r *rig) {
			r.m.d.Hooks.ProjectOpen = func() (int32, int32) { return chainTop, shirt }
			r.m.d.Hooks.ProjectOn = func() bool { return false }
		}, want: true},
		{name: "a kept project's scroll with no answer to the option", edit: func(r *rig) {
			r.m.d.Hooks.ProjectOpen = func() (int32, int32) { return chainTop, shirt }
		}, want: true},
		{name: "a workshop", edit: func(r *rig) { r.p.Workshop.TownMax = time.Hour }},
		{name: "no board (the scroll sale reads the travel map and the option)", edit: func(r *rig) { r.cfg.Market = nil }, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := scrollRig(t, adena(5000), scroll)
			if tt.edit != nil {
				tt.edit(r)
			}
			want := tt.want
			if got := r.m.SaleScroll(scrollTop); got != want {
				t.Fatalf("SaleScroll = %v, want %v", got, want)
			}
			if got := r.m.Keeps(scrollTop); got != want {
				t.Errorf("Keeps = %v, want %v", got, want)
			}
			r.m.ownKeeps = true
			if got := r.m.Keeps(scrollTop); got != want {
				t.Errorf("Keeps while saleItems asks = %v, want %v: a scroll sale's scroll stays kept", got, want)
			}
		})
	}
	r, _ := scrollRig(t, adena(5000), scroll)
	if r.m.SaleScroll(skinTpl) || r.m.SaleScroll(chainX) {
		t.Error("an item no recipe teaches is a sale scroll")
	}
	if !r.m.demandRoute(scrollTop) || !r.m.demandRoute(skinTpl) {
		t.Error("a sale scroll or an item has no sale route")
	}
	var off *Market
	if off.SaleScroll(scrollTop) {
		t.Error("a nil Market keeps a sale scroll")
	}
	if got := r.m.saleItems(); slices.Contains(got, scrollTop) {
		t.Errorf("saleItems %v holds the scroll the scroll sale keeps", got)
	}
}

// TestStop holds what the bot gives back when Run ends: its listings, demand, wants, claims and
// hand-overs go from the board and what it published is forgotten, so a later run publishes
// afresh; the others' entries stay. A bot with no board and a nil Market stop quietly.
func TestStop(t *testing.T) {
	r, reg := scrollRig(t, adena(5000), botclient.Item{ObjectID: holdObj, TemplateID: skinTpl, Count: 1})
	var piece botclient.DemandPiece
	piece.SetItem(skinTpl)
	piece.SetPays(600)
	piece.SetUnits(1)
	var want botclient.WantPiece
	want.SetItem(skinTpl)
	want.SetUnits(1)
	want.SetPrice(600)
	var grade botclient.GradePiece
	grade.SetItem(shirt)
	for _, who := range []int32{selfID, other} {
		reg.SetDemand(who, []botclient.DemandPiece{piece})
		reg.SetWants(who, []botclient.WantPiece{want})
		reg.SetNextGrade(who, []botclient.GradePiece{grade})
		reg.SetProjects(who, []botclient.WantPiece{want})
		reg.SetSources(who, []botclient.WantPiece{want})
		reg.PostItemSale(who, skinTpl, 0, []int32{seller}, 600, botclient.SaleRosterTTL, t0)
	}
	r.m.pub = publishedDemand{next: at(time.Hour), sent: []botclient.DemandPiece{piece}, grade: []botclient.GradePiece{grade}, projects: []botclient.WantPiece{want}, sources: []botclient.WantPiece{want}}
	r.m.hunt.pubNext, r.m.hunt.pubSent = at(time.Hour), []botclient.WantPiece{want}

	r.m.Stop()
	v, _ := reg.Snapshot(0, t0)
	for _, d := range v.Demand() {
		if d.Customer() == selfID {
			t.Errorf("the board holds the stopped bot's demand %v", d)
		}
	}
	if len(v.Demand()) != 1 || len(v.Wants()) != 1 || len(v.Handovers()) != 1 {
		t.Errorf("the board holds %d demand, %d wants, %d hand-overs after the stop, want the other bot's one of each", len(v.Demand()), len(v.Wants()), len(v.Handovers()))
	}
	if v.Wants()[0].Owner() != other || v.Handovers()[0].Customer() != other {
		t.Errorf("the board kept %v and %v, want the other bot's", v.Wants()[0], v.Handovers()[0])
	}
	if len(r.m.pub.sent)+len(r.m.pub.grade)+len(r.m.pub.projects)+len(r.m.pub.sources) != 0 || !r.m.pub.next.IsZero() || r.m.hunt.pubSent != nil || !r.m.hunt.pubNext.IsZero() {
		t.Errorf("the market remembers what it published: %+v %+v", r.m.pub, r.m.hunt)
	}
	r.m.Stop()
	r.cfg.Market = nil
	r.m.Stop()
	var off *Market
	off.Stop()
}

// TestDemandFinds holds the hunter's find and its end (wantChecks): an item with a sale route a
// workshop wants, carried more than at the last check, is a find, its want claimed as found
// with the scroll's tally when tracked; the claim ends once the item is gone, a lower spot's
// claim past DemandSettings.Hold ends and cools the want down, and the items the bot keeps from
// the junk sale (demandKeepTick) are noted while the ledger says a buyer pays more than a
// merchant.
func TestDemandFinds(t *testing.T) {
	const workshop = int32(0x10000e21)
	r, reg := scrollRig(t, adena(5000))
	var want botclient.WantPiece
	want.SetItem(scrollTop)
	want.SetUnits(1)
	want.SetPrice(1500)
	reg.SetWants(workshop, []botclient.WantPiece{want})
	r.publishAt(workshopListing(workshop, 0), 0)
	if !reg.ScrollTracked(scrollTop) {
		t.Fatal("the C-grade recipe's scroll is not tracked")
	}

	r.m.DemandTick(at(time.Second))
	if len(r.m.hunt.claims) != 0 {
		t.Fatalf("claims %v with nothing carried", r.m.hunt.claims)
	}
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: scrollTopObj, TemplateID: scrollTop, Count: 1}}}}, at(2*time.Second))
	r.m.DemandTick(at(2 * time.Second))
	if c, ok := r.m.hunt.claims[scrollTop]; ok {
		t.Fatalf("claim %+v before the next check", c)
	}
	r.m.DemandTick(at(10 * time.Second))
	if c, ok := r.m.hunt.claims[scrollTop]; !ok || !c.found {
		t.Fatalf("claims %v, want the scroll's found claim", r.m.hunt.claims)
	}
	if !r.m.DemandFound() {
		t.Error("a found scroll does not call the sale trip")
	}
	if !strings.Contains(r.log.String(), "hunt: scroll") || !strings.Contains(r.log.String(), "found=true") {
		t.Errorf("the find is not tallied in the log:\n%s", r.log.String())
	}
	if got, _ := reg.NoteScroll(scrollTop, botclient.ScrollFound); got.Found != 2 {
		t.Errorf("the tally counts %d finds after the bot's and this one, want 2", got.Found)
	}

	// The item is sold: the found claim ends.
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: scrollTopObj, TemplateID: scrollTop, Count: 1}}}}, at(11*time.Second))
	r.m.DemandTick(at(20 * time.Second))
	if len(r.m.hunt.claims) != 0 {
		t.Errorf("claims %v after the scroll is gone, want none", r.m.hunt.claims)
	}

	// A lower spot's claim past its hold ends and the want cools down.
	set := r.m.demandSettings()
	r.m.hunt.claims = map[int32]demandClaim{scrollTop: {since: at(20 * time.Second), lower: true}}
	r.m.DemandTick(at(30*time.Second + set.Hold))
	if len(r.m.hunt.claims) != 0 || !r.m.hunt.cool[scrollTop].After(at(30*time.Second+set.Hold)) {
		t.Errorf("claims %v cool %v, want the hold ended and the want cooling", r.m.hunt.claims, r.m.hunt.cool)
	}
	if got := r.m.DemandWants(at(30*time.Second + set.Hold)); got[scrollTop] != 0 {
		t.Errorf("wants %v, want the cooling scroll left out", got)
	}
}

// TestPublishWants holds a workshop's wants on the board: published once per demandGap and
// sent only when changed, from its HuntScrolls and HuntShortfall.
func TestPublishWants(t *testing.T) {
	r, reg := scrollRig(t, adena(1005))
	r.p.Workshop.TownMax = time.Hour
	r.m.d.Hooks.HuntShortfall = func() map[int32]bool { return map[int32]bool{skinTpl: true} }
	r.m.DemandTick(at(time.Second))
	v, _ := reg.Snapshot(0, at(time.Second))
	if len(v.Wants()) != 1 || v.Wants()[0].Item() != skinTpl || v.Wants()[0].Owner() != selfID || v.Wants()[0].Price() != 5 {
		t.Fatalf("wants %v, want the skin at its reference price", v.Wants())
	}
	r.m.d.Hooks.HuntShortfall = func() map[int32]bool { return map[int32]bool{thread: true} }
	r.m.DemandTick(at(10 * time.Second))
	if v, _ := reg.Snapshot(0, at(10*time.Second)); len(v.Wants()) != 1 || v.Wants()[0].Item() != skinTpl {
		t.Fatalf("wants %v within demandGap, want the first's", v.Wants())
	}
	r.m.DemandTick(at(demandGap + 10*time.Second))
	if v, _ := reg.Snapshot(0, at(demandGap+10*time.Second)); len(v.Wants()) != 1 || v.Wants()[0].Item() != thread {
		t.Fatalf("wants %v after demandGap, want the thread", v.Wants())
	}
}

// TestWorkshopCovers holds the trade's cover test past its guard: a board workshop whose
// listing carries the chain's recipes and whose crafter has the Create Item for them covers a
// chain whose steps are carried; a listing without a recipe of the chain or a lacking base
// material does not.
func TestWorkshopCovers(t *testing.T) {
	const ws = int32(0x10000e31)
	tests := []struct {
		name string
		l    botclient.MarketListing
		inv  map[int32]int64
		want bool
	}{
		{name: "every step listed and carried", l: workshopListing(ws, chainTop, chainLow, chainMid, chainTop), inv: map[int32]int64{chainX: 2, chainY: 1, chainZ: 1, adenaID: 100000}, want: true},
		{name: "the chain's materials lacking", l: workshopListing(ws, chainTop, chainLow, chainMid, chainTop), inv: map[int32]int64{adenaID: 100000}},
		{name: "a step unlisted", l: workshopListing(ws, chainTop, chainMid, chainTop), inv: map[int32]int64{chainX: 2, chainY: 1, chainZ: 1, adenaID: 100000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, adena(100000))
			if got := r.m.WorkshopCovers(tt.l, chainTop, tt.inv, nil); got != tt.want {
				t.Fatalf("WorkshopCovers = %v, want %v", got, tt.want)
			}
		})
	}
	off := New(Deps{})
	if off.WorkshopCovers(botclient.MarketListing{}, chainTop, nil, nil) {
		t.Error("a Market with no world covers")
	}
}
