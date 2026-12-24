package project

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// TestPlanHunts is what the spot choice hunts: the base materials of the chain no spawned merchant
// sells; the units still to come net out what came since.
func TestPlanHunts(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000))
	r.tick(at(time.Second))
	if got, want := r.pj.Hunt(), map[int32]bool{matB: true, gem: true}; !maps.Equal(got, want) {
		t.Fatalf("hunt %v, want %v: matA is the grocer's", got, want)
	}
	if got, want := r.pj.Units(), map[int32]int32{matB: 1, gem: 2}; !maps.Equal(got, want) {
		t.Fatalf("units %v, want %v", got, want)
	}
	r.carry(adena(5000), stack(10, matB, 1), stack(12, gem, 1))
	if got, want := r.pj.Units(), map[int32]int32{gem: 1}; !maps.Equal(got, want) {
		t.Fatalf("units %v after a matB and a gem came, want %v", got, want)
	}
	r.carry(adena(5000), stack(10, matB, 1), stack(12, gem, 2))
	if got := r.pj.Units(); len(got) != 0 {
		t.Fatalf("units %v with every unit come, want none", got)
	}
	r.p.Project.Enabled = false
	r.pj.hunt = nil
	if r.pj.Units() != nil || r.pj.Hunt() != nil {
		t.Error("a project with no plan hunts")
	}
}

// TestPlanReplans plans again when the project changed, the warehouse became known, or every replan,
// and not before.
func TestPlanReplans(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r.tick(at(time.Second))
	first := r.pj.nextPlan
	if r.pj.planFor != rProd || !first.Equal(at(time.Second+replan)) {
		t.Fatalf("plan for %d next at %v, want the project's, a replan from now", r.pj.planFor, first)
	}
	r.tick(at(2 * time.Second))
	if !r.pj.nextPlan.Equal(first) {
		t.Fatal("the plan was made again inside the replan window")
	}
	r.keeperInSight()
	r.know()
	r.tick(at(3 * time.Second))
	if !r.pj.stockKnown || r.pj.nextPlan.Equal(first) {
		t.Fatalf("stockKnown %v next plan %v, want a plan made once the warehouse became known", r.pj.stockKnown, r.pj.nextPlan)
	}
	again := r.pj.nextPlan
	r.tick(at(4 * time.Second))
	if !r.pj.nextPlan.Equal(again) {
		t.Fatal("the plan was made again with nothing new")
	}
	r.tick(at(time.Minute))
	if !r.pj.nextPlan.Equal(at(time.Minute + replan)) {
		t.Fatalf("next plan %v, want one every replan", r.pj.nextPlan)
	}
	r.pj.Abandon()
	if r.pj.planFor != 0 || r.pj.hunt != nil {
		t.Fatal("an ended project keeps its plan")
	}
	r.tick(at(2 * time.Minute))
	if r.pj.planFor != 0 {
		t.Fatal("a plan was made with no project")
	}
}

// TestLacks are the base materials still to buy: none until a workshop covers every step and the
// warehouse is known (it may hold them); the lacks a spawned merchant sells for the shop, the others for
// the market; what came since the plan nets out.
func TestLacks(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r.workshop(0x7001, 100, 99, rMid)
	r.tick(at(time.Second))
	if !r.pj.capable {
		t.Fatal("a workshop that registers the scroll and lists the other steps is no capable one")
	}
	if got := r.pj.Lacks(true); got != nil {
		t.Fatalf("lacks %v with the private warehouse unknown, want none: it may hold them", got)
	}
	r.keeperInSight()
	r.know()
	r.tick(at(2 * time.Second))
	rows := func(sold bool) []needs.Row { return r.pj.Lacks(sold) }
	if got, want := rows(true), []needs.Row{{Item: matA, Count: 1}}; !slices.Equal(got, want) {
		t.Fatalf("sold lacks %v, want %v", got, want)
	}
	if got := rows(false); len(got) != 2 {
		t.Fatalf("unsold lacks %v, want the matB and the gems", got)
	}
	r.carry(adena(5000), scrollOf(15, scProd), stack(10, matA, 1), stack(12, gem, 1))
	if got := rows(true); got != nil {
		t.Fatalf("sold lacks %v with the matA come since the plan, want none", got)
	}
	if got := rows(false); len(got) != 2 || got[1].Count != 1 {
		t.Fatalf("unsold lacks %v with a gem come, want the matB and one gem", got)
	}
	if w := r.pj.Wants(); w != nil {
		t.Fatalf("wants %v, want the sold lacks alone, none left", w)
	}
	r.carry(adena(5000), scrollOf(15, scProd))
	if w := r.pj.Wants(); len(w) != 1 || w[0].Item != matA || w[0].Tier != needs.TierProject {
		t.Fatalf("wants %v, want the matA in the project tier", w)
	}
	r.p.Project.Enabled = false
	if r.pj.Lacks(true) != nil || r.pj.Wants() != nil {
		t.Error("an option that is off wants lacks")
	}
}

// TestLacksNeedACapableWorkshop buys nothing while no known workshop covers every step: the chain is
// planned at any level, and the plan hunts but does not buy.
func TestLacksNeedACapableWorkshop(t *testing.T) {
	r := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r.keeperInSight()
	r.know()
	r.tick(at(time.Second))
	if r.pj.capable || r.pj.Lacks(true) != nil || r.pj.Lacks(false) != nil {
		t.Fatalf("capable %v lacks %v %v with no workshop on the board, want none", r.pj.capable, r.pj.Lacks(true), r.pj.Lacks(false))
	}
	// A workshop that lists no step covers none.
	r.workshop(0x7001, 100, 99, rShirt)
	r.pj.nextPlan = time.Time{}
	r.tick(at(2 * time.Second))
	if r.pj.capable {
		t.Fatal("a workshop that lists no step of the chain is capable")
	}
	// A workshop of a seen player, the market's window read: it lists the whole chain.
	r2 := open(t, rProd, prod, nil, adena(5000), scrollOf(15, scProd))
	r2.keeperInSight()
	r2.know()
	r2.w.Apply(botclient.CharInfo{ObjectID: 0x7002, Name: "crafter", Pos: Point{X: 50}, StoreType: botclient.StoreTypeManufacture}, t0)
	r2.mk.Order(botclient.RecipeShopSellList{CrafterID: 0x7002, MaxMP: 500, Offered: []botclient.WorkshopOffer{{RecipeID: rProd, Cost: 10}, {RecipeID: rMid, Cost: 10}}}, at(time.Second))
	r2.tick(at(2 * time.Second))
	if !r2.pj.capable {
		t.Fatal("a seen workshop that lists every step is no capable one")
	}
}

// TestShare is the most a visit spends on the project tier: ProjectPolicy.Share percent of the adena
// past the floor, none below it.
func TestShare(t *testing.T) {
	r := newRig(t, nil, nil)
	for left, want := range map[int64]int64{1000: 500, 1: 0, 0: 0, -50: 0} {
		if got := r.pj.Share(left); got != want {
			t.Errorf("Share(%d) = %d, want %d", left, got, want)
		}
	}
	r.p.Project.Share = 10
	if got := r.pj.Share(1000); got != 100 {
		t.Errorf("Share(1000) = %d at 10 percent, want 100", got)
	}
}

// TestUnsaved is a gear goal less its pieces of the slot the open project's product fills: a shirt
// project saves for no other chest piece; a product that is no gear, or no project, changes nothing.
func TestUnsaved(t *testing.T) {
	goal := []int32{chest2, sword, 999}
	r := open(t, rShirt, shirt, nil)
	if got, want := r.pj.Unsaved(goal), []int32{sword, 999}; !slices.Equal(got, want) {
		t.Fatalf("Unsaved = %v, want %v", got, want)
	}
	if &r.pj.Unsaved(goal)[0] == &goal[0] {
		t.Error("the filtered goal is the caller's slice")
	}
	for name, other := range map[string]*rig{
		"a product that is no gear": open(t, rProd, prod, nil),
		"no project":                newRig(t, nil, nil),
		"the option off":            open(t, rShirt, shirt, func(p *botclient.Persona) { p.Project.Enabled = false }),
	} {
		if got := other.pj.Unsaved(goal); !slices.Equal(got, goal) {
			t.Errorf("%s: Unsaved = %v, want the goal as it is", name, got)
		}
	}
}
