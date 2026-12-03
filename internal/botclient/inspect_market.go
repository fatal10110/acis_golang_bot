package botclient

import (
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// inspectTargets is the most workshop targets an Inspection lists, the best
// value first.
const inspectTargets = 10

// inspectSources is the most sources of a missing scroll a WorkshopTarget
// lists.
const inspectSources = 6

// WorkshopInspection is a workshop bot's market state when it answered an
// inspect (docs/crafter-market.md section 9). Its slices are the
// receiver's own.
type WorkshopInspection struct {
	// Targets are the products the workshop aims at, best value first, at
	// most inspectTargets (craftplan.Targets).
	Targets []WorkshopTarget
	// Lacks is the shortfall of the learned targets: the base materials
	// neither the inventory nor the private warehouse holds, by template
	// (buyNeeds).
	Lacks []MaterialCount
	// Dwarven and Common are the recipes in each book page, DwarvenRoom
	// and CommonRoom the places of each.
	Dwarven, Common         int
	DwarvenRoom, CommonRoom int32
	// Farms reports the workshop is on the farm path (workshopFarms, #901):
	// no target's recipe in its book and no scroll it can register within
	// reach, so it levels like a farmer.
	Farms bool
	// Store is the kind of the private store the bot has opening or open:
	// "sell" (its loot), "products" (the workshop's products), "buy" or
	// "manufacture"; empty for none.
	Store string
	// Gain is the adena the opening or open store has brought in since
	// its list went out; Sales, Fees and Spent count the closed ones.
	Gain int64
	// The session's totals, counted when a store closes except Orders,
	// which counts as they come: Sales the adena its sell stores brought
	// in (loot and products), Orders the orders its workshops took (made
	// or failed) and Fees the adena those brought in, Bought the units its
	// buy stores took in and Spent the adena those cost.
	Sales, Fees, Spent, Bought int64
	Orders                     int
	// HuntWants are the items the workshop hunts (huntWants) with their
	// worth a unit in adena times its weight, sorted by item.
	HuntWants []HuntWant
	// HuntTargets and HuntSpoils are the published hunt targets
	// (Status.HuntTargets, huntTargets, #1019) and whether it spoils the
	// monsters it fights.
	HuntTargets []int32
	HuntSpoils  bool
}

// HuntWant is an item a bot hunts and its worth a unit (huntWants).
type HuntWant struct {
	Item  int32
	Worth float64
}

// WorkshopTarget is one product the workshop aims at.
type WorkshopTarget struct {
	Product, Recipe, Scroll int32
	// Learned reports the recipe is in the book.
	Learned bool
	// Value is the product's reference price times its demand weight, and
	// RecipeWorth the planner's capped value of its scroll (recipeWorth):
	// Value up to SpotPolicy.RecipeValueMax.
	Value, RecipeWorth int64
	// Sources are, for a target not learned, the monsters its scroll drops
	// or is spoiled from (indexScrollSources), at most inspectSources, the
	// likeliest first.
	Sources []ScrollSource
}

// MaterialCount is a count of a template.
type MaterialCount struct {
	TemplateID int32
	Count      int64
}

// ProjectInspection is a bot's open recipe project when it answered an
// inspect: what it makes, what its chain needs against the stock, and its
// age.
type ProjectInspection struct {
	Recipe, Product, Scroll int32
	// Age is the play time the project has been open and MaxAge the age it
	// is abandoned at (ProjectPolicy.MaxAge), zero for none.
	Age, MaxAge time.Duration
	// Materials are the scroll and the items the chain takes or lacks, by
	// template: Need the units the chain uses, Stock the units carried and
	// stored. Empty while the option is off.
	Materials []ProjectMaterial
	// Complete reports the stock covers the chain.
	Complete bool
}

// ProjectMaterial is one item of a project's chain.
type ProjectMaterial struct {
	TemplateID  int32
	Need, Stock int64
}

// workshopInspection is the workshop's state at now; false for a bot that
// plays none.
func (b *Brain) workshopInspection(now time.Time) (WorkshopInspection, bool) {
	if !b.workshops() {
		return WorkshopInspection{}, false
	}
	st := &b.store
	book := &b.world.Recipes
	w := WorkshopInspection{
		Dwarven: len(book.Dwarven), Common: len(book.Common),
		Sales: st.sold + st.productsSold, Fees: st.craft.fees, Orders: st.craft.orders,
		Spent: st.spent, Bought: st.bought, Farms: b.workshopFarms(now),
	}
	w.DwarvenRoom, w.CommonRoom = b.bookRoom()
	carried, stock := b.craftStock(), make(map[int32]int64)
	for _, r := range b.wh.private.Contents {
		stock[r.TemplateID] += int64(r.Count)
	}
	for _, t := range craftplan.Targets(b.workshopInput(carried, stock), b.workshopGear()) {
		if len(w.Targets) == inspectTargets {
			break
		}
		wt := WorkshopTarget{Product: t.Product, Recipe: t.Recipe, Scroll: t.Scroll, Learned: t.Learned, Value: t.Value, RecipeWorth: b.recipeWorth(t)}
		if !t.Learned {
			src := b.cfg.Travel.scrollSources[t.Scroll]
			wt.Sources = slices.Clone(src[:min(len(src), inspectSources)])
		}
		w.Targets = append(w.Targets, wt)
	}
	hunt := b.huntWants()
	for _, id := range slices.Sorted(maps.Keys(hunt)) {
		w.HuntWants = append(w.HuntWants, HuntWant{Item: id, Worth: hunt[id]})
	}
	targets, spoils := b.huntTargets(now)
	w.HuntTargets, w.HuntSpoils = slices.Clone(targets), spoils
	need := b.buyNeeds()
	for _, id := range slices.Sorted(maps.Keys(need)) {
		w.Lacks = append(w.Lacks, MaterialCount{TemplateID: id, Count: need[id]})
	}
	if st.active() {
		switch {
		case st.kind == storeManufacture:
			w.Store = "manufacture"
		case st.kind == storeBuy:
			w.Store = "buy"
		case st.products:
			w.Store = "products"
		default:
			w.Store = "sell"
		}
		if st.step == storeOpen || st.step == storeListed {
			w.Gain = b.storeGain()
		}
	}
	return w, true
}

// storeGain is the adena the store brought in since its list went out: what
// is carried over adenaAtOpen. A buy store brings in none.
func (b *Brain) storeGain() int64 {
	st := &b.store
	if st.kind == storeBuy {
		return 0
	}
	it, ok := b.world.Inventory.ByTemplate(adenaID)
	if !ok {
		return 0
	}
	return max(int64(it.Count)-st.adenaAtOpen, 0)
}

// projectInspection is the open project at now; false for a bot with none.
func (b *Brain) projectInspection() (ProjectInspection, bool) {
	pb := b.cfg.projects
	if pb == nil || pb.open.Recipe == 0 {
		return ProjectInspection{}, false
	}
	p := ProjectInspection{
		Recipe: pb.open.Recipe, Product: pb.open.Product, Age: pb.open.Played, MaxAge: b.persona.Project.MaxAge,
	}
	if !b.projectsOn() {
		return p, true
	}
	p.Scroll = b.projectScroll()
	inv, stock := rowCounts(b.projectCarried()), rowCounts(b.projectStored())
	p.Complete = b.projectCovers(inv, stock)
	need, ok := craftplan.Shortfall(b.projectInput(inv, stock), craftplan.DefaultConfig(), pb.open.Recipe, 1)
	if !ok {
		return p, true
	}
	uses := map[int32]int64{}
	if p.Scroll != 0 {
		uses[p.Scroll] = 1
	}
	for _, g := range slices.Concat(need.Takes, need.Lacks) {
		uses[g.ItemID] += int64(g.Count)
	}
	for _, id := range slices.Sorted(maps.Keys(uses)) {
		p.Materials = append(p.Materials, ProjectMaterial{TemplateID: id, Need: uses[id], Stock: inv[id] + stock[id]})
	}
	return p, true
}

// clone is a copy of w that shares no slice with it, nil for nil.
func (w *WorkshopInspection) clone() *WorkshopInspection {
	if w == nil {
		return nil
	}
	c := *w
	c.Targets, c.Lacks = slices.Clone(w.Targets), slices.Clone(w.Lacks)
	c.HuntWants, c.HuntTargets = slices.Clone(w.HuntWants), slices.Clone(w.HuntTargets)
	for i := range c.Targets {
		c.Targets[i].Sources = slices.Clone(c.Targets[i].Sources)
	}
	return &c
}

// clone is a copy of p that shares no slice with it, nil for nil.
func (p *ProjectInspection) clone() *ProjectInspection {
	if p == nil {
		return nil
	}
	c := *p
	c.Materials = slices.Clone(p.Materials)
	return &c
}
