package botclient

import (
	"reflect"
	"testing"
	"time"
)

// TestWorkshopInspection: a workshop bot's inspect holds its targets best
// value first, the shortfall, its book and room, the kind of its store and
// the session's totals; a bot that plays no workshop holds none.
func TestWorkshopInspection(t *testing.T) {
	b := newBuyBrain(t)
	b.world.Self.StorageLimits.DwarfRecipe = 7
	st := &b.store
	st.sold, st.productsSold, st.bought, st.spent = 200, 3000, 4, 1100
	st.craft.orders, st.craft.fees = 3, 450

	in := b.inspection(at(time.Minute), false)
	w := in.Workshop
	if w == nil {
		t.Fatal("no workshop in the inspection of a workshop bot")
	}
	wantTargets := []WorkshopTarget{
		{Product: wsSword, Recipe: wsSwordRcp, Scroll: wsSwordScroll, Learned: true, Value: 50000, RecipeWorth: 50000},
		{Product: wsHelm, Recipe: wsHelmRcp, Scroll: wsHelmScroll, Learned: true, Value: 3000, RecipeWorth: 3000},
	}
	if !reflect.DeepEqual(w.Targets, wantTargets) {
		t.Errorf("targets %+v, want %+v", w.Targets, wantTargets)
	}
	// The sword lacks 1 ore, the helm 2 gems (the fixture carries 1 of each).
	if want := []MaterialCount{{TemplateID: wsOre, Count: 1}, {TemplateID: wsGem, Count: 2}}; !reflect.DeepEqual(w.Lacks, want) {
		t.Errorf("lacks %+v, want %+v", w.Lacks, want)
	}
	if w.Dwarven != 2 || w.Common != 0 || w.DwarvenRoom != 7 || w.CommonRoom != recipeBookRoom {
		t.Errorf("book %d+%d rooms %d, %d, want 2+0 and 7, %d", w.Dwarven, w.Common, w.DwarvenRoom, w.CommonRoom, recipeBookRoom)
	}
	if w.Store != "" || w.Gain != 0 {
		t.Errorf("store %q gain %d with none open", w.Store, w.Gain)
	}
	if w.Sales != 3200 || w.Fees != 450 || w.Orders != 3 || w.Bought != 4 || w.Spent != 1100 {
		t.Errorf("session sales %d fees %d orders %d bought %d spent %d, want 3200, 450, 3, 4, 1100", w.Sales, w.Fees, w.Orders, w.Bought, w.Spent)
	}

	for _, tc := range []struct {
		name     string
		kind     storeKind
		products bool
		want     string
		gain     int64
	}{
		{"loot", storeSell, false, "sell", 500},
		{"products", storeSell, true, "products", 500},
		{"buy", storeBuy, false, "buy", 0},
		{"workshop", storeManufacture, false, "manufacture", 500},
	} {
		st.kind, st.products, st.step, st.adenaAtOpen = tc.kind, tc.products, storeOpen, 500
		b.world.Apply(ItemList{Items: []Item{adenaStack(1000), buyOre, buyGem}}, t0)
		got := b.inspection(at(time.Minute), false).Workshop
		if got.Store != tc.want || got.Gain != tc.gain {
			t.Errorf("%s: store %q gain %d, want %q and %d", tc.name, got.Store, got.Gain, tc.want, tc.gain)
		}
	}

	b.persona.Workshop.TownMax = 0
	if got := b.inspection(at(time.Minute), false).Workshop; got != nil {
		t.Errorf("workshop %+v for a bot that plays none", got)
	}
}

// TestProjectInspection: any bot's open project shows its product, age and
// chain against the stock; a bot with none shows none.
func TestProjectInspection(t *testing.T) {
	newBrain := func() *Brain {
		b := withProjects(newBuyBrain(t))
		b.cfg.projects = restoreProject(nil)
		return b
	}
	b := newBrain()
	if got := b.inspection(at(time.Minute), false).Project; got != nil {
		t.Fatalf("project %+v with none open", got)
	}

	openProject(b, projRecipe, t0)
	b.cfg.projects.open.Played = 90 * time.Minute
	b.world.Apply(ItemList{Items: []Item{
		{ObjectID: 7001, TemplateID: projScroll, Count: 1},
		{ObjectID: 7002, TemplateID: projPart, Count: 5},
	}}, t0)
	got := b.inspection(at(time.Minute), false).Project
	if got == nil {
		t.Fatal("no project in the inspection")
	}
	// From nothing the chain uses 7 parts; 5 are held, the scroll too.
	want := ProjectInspection{
		Recipe: projRecipe, Product: projProduct, Scroll: projScroll, Age: 90 * time.Minute, MaxAge: 7 * 24 * time.Hour,
		Materials: []ProjectMaterial{{TemplateID: projScroll, Need: 1, Stock: 1}, {TemplateID: projPart, Need: 7, Stock: 5}},
	}
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("project %+v, want %+v", *got, want)
	}

	b.world.Apply(ItemList{Items: []Item{
		{ObjectID: 7001, TemplateID: projScroll, Count: 1},
		{ObjectID: 7002, TemplateID: projPart, Count: 7},
	}}, t0)
	if got := b.inspection(at(time.Minute), false).Project; got == nil || !got.Complete || got.Materials[1].Stock != 7 {
		t.Errorf("project %+v, want it complete at 7 parts", got)
	}

	// The option off keeps the project's identity and age, no chain.
	b.persona.Project.Enabled = false
	got = b.inspection(at(time.Minute), false).Project
	if got == nil || got.Recipe != projRecipe || got.Age != 90*time.Minute || got.Materials != nil || got.Complete {
		t.Errorf("project %+v with the option off, want its recipe and age only", got)
	}
}

// TestInspectSharesNoMarketSlices: inspects answered together get slices of
// their own.
func TestInspectSharesNoMarketSlices(t *testing.T) {
	b := newBuyBrain(t)
	b.persona.Project = DefaultProjectPolicy()
	b.cfg.projects = restoreProject(&Project{Recipe: wsSwordRcp, Product: wsSword})
	first, second := make(chan Inspection, 1), make(chan Inspection, 1)
	b.inspect.replies = []chan<- Inspection{first, second}
	b.answerInspect(at(time.Minute), false)
	a, c := <-first, <-second
	if a.Workshop == c.Workshop || a.Project == c.Project || len(a.Workshop.Targets) == 0 {
		t.Fatalf("workshops %p %p projects %p %p, want copies of a workshop with targets", a.Workshop, c.Workshop, a.Project, c.Project)
	}
	if len(a.Project.Materials) == 0 {
		t.Fatalf("project %+v, want its chain", a.Project)
	}
	a.Workshop.Targets[0].Value, a.Project.Materials[0].Need = -1, -1
	if c.Workshop.Targets[0].Value == -1 || c.Project.Materials[0].Need == -1 {
		t.Error("the targets or materials are shared between two answers")
	}
}
