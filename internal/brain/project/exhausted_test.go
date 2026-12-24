package project

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The planner's work bound (craftplan.DefaultConfig().MaxWork, 200000 nodes) on the project's three
// readings of a chain (#1525): a plan that ran out of work is not a plan, whatever it listed, so
// margin has no answer, need is false and the planner hunts and buys nothing for it.

const (
	// deepLack is a base material no recipe makes, listed first by the top recipe: an exhausted plan
	// still has it among its lacks, which is what a reading that ignored the bound would act on.
	deepLack int32 = 40001
	scDeep   int32 = 40002
	// rDeep is the project recipe of the deep graph.
	rDeep int32 = 40999
)

// deepItem is item i (of 4) of a level of the deep graph; level 0 is the base.
func deepItem(level, i int32) int32 { return 41000 + level*100 + i }

// deepDP is the cast of datapackOf with a graph of levels levels over four base items: every item of a
// level is made by two 100 % recipes from three items of the level below (the shape of
// craftplan's TestBuildWorkBound), and rDeep makes the last item of the top level from deepLack and
// three items of the level below it. Five levels plan in some 22000 nodes, seven run out of the
// 200000 (measured with Shortfall; the six sit at 199290).
func deepDP(levels int32) *datapack.Datapack {
	dp := datapackOf()
	add := func(id int32, price int32) {
		dp.Items[id] = datapack.Item{ID: id, Price: price, Weight: 1}
		dp.Prices[id] = price
	}
	add(deepLack, 7)
	add(scDeep, 90000)
	for i := range int32(4) {
		add(deepItem(0, i), 1)
	}
	id := int32(40100)
	for level := int32(1); level <= levels; level++ {
		for i := range int32(4) {
			add(deepItem(level, i), 10<<(3*level))
			for v := range int32(2) {
				r := datapack.Recipe{ID: id, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Product: datapack.Ingredient{ItemID: deepItem(level, i), Count: 1}}
				for k := range int32(3) {
					r.Materials = append(r.Materials, datapack.Ingredient{ItemID: deepItem(level-1, (i+v+k)%4), Count: 2})
				}
				dp.Recipes[id] = r
				id++
			}
		}
	}
	top := dp.Recipes[id-1]
	top.ID, top.ScrollID = rDeep, scDeep
	top.Materials = append([]datapack.Ingredient{{ItemID: deepLack, Count: 1}}, top.Materials...)
	dp.Recipes[rDeep] = top
	return dp
}

// deepRig is a rig whose open project is the deep graph's, carrying its scroll.
func deepRig(t *testing.T, levels int32) *rig {
	t.Helper()
	return newRigDP(t, deepDP(levels), &botclient.Project{Recipe: rDeep, Product: deepItem(levels, 3), Started: t0}, nil, adena(5000), scrollOf(15, scDeep))
}

// TestExhaustedChain is each reading of a chain whose plan runs out of work against one that plans:
// five levels plan, seven do not.
func TestExhaustedChain(t *testing.T) {
	t.Run("margin", func(t *testing.T) {
		if _, ok := deepRig(t, 5).pj.margin(rDeep); !ok {
			t.Fatal("margin of a chain that plans has no answer")
		}
		if g, ok := deepRig(t, 7).pj.margin(rDeep); ok || g != 0 {
			t.Fatalf("margin of a chain that ran out of work = %d, %v, want none", g, ok)
		}
		// So the open project of such a chain is no longer interesting, and the one that plans stays.
		for levels, want := range map[int32]int32{5: rDeep, 7: 0} {
			r := deepRig(t, levels)
			r.tick(at(1))
			if got := r.opened(); got != want {
				t.Errorf("%d levels: the open recipe after a tick is %d, want %d", levels, got, want)
			}
		}
	})
	t.Run("need", func(t *testing.T) {
		// The scroll and everything the chain takes are carried: nothing lacks, so only the bound tells the two apart.
		all := map[int32]int64{deepLack: 1 << 20, scDeep: 1}
		for i := range int32(4) {
			all[deepItem(0, i)] = 1 << 20
		}
		if _, ok := deepRig(t, 5).pj.need(all, nil); !ok {
			t.Fatal("a chain that plans from the stock it needs is not covered")
		}
		r := deepRig(t, 7)
		if _, ok := r.pj.need(all, nil); ok {
			t.Fatal("a chain that ran out of work is covered")
		}
		if r.pj.covers(all, nil) {
			t.Fatal("a chain that ran out of work covers")
		}
	})
	t.Run("plan", func(t *testing.T) {
		r := deepRig(t, 5)
		r.pj.plan(at(1))
		if !r.pj.hunt[deepLack] {
			t.Fatalf("a chain that plans hunts %v, want deepLack among them", r.pj.hunt)
		}
		r = deepRig(t, 7)
		r.pj.plan(at(1))
		if r.pj.planFor != rDeep || len(r.pj.lacks) != 0 || r.pj.hunt != nil {
			t.Fatalf("a chain that ran out of work: planned for %d, lacks %v, hunt %v, want the plan made and nothing lacking", r.pj.planFor, r.pj.lacks, r.pj.hunt)
		}
	})
}
