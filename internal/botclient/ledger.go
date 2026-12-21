package botclient

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// ledgerDepth bounds how deep the ledger follows a craft chain (a cycle
// stops it before).
const ledgerDepth = 16

// LedgerSource is where a ledger item comes from (docs/demand-hunts.md
// DH3), the first that holds in this order.
type LedgerSource uint8

const (
	// SourceNone: nothing the travel map knows makes it.
	SourceNone LedgerSource = iota
	// SourceBought: a spawned NPC sells it. Never hunted.
	SourceBought
	// SourceCrystallized: the workshops crystallize it from bought gear
	// (Crystal D, #981; Crystal C from a list 1001 dual, #982). Never
	// hunted.
	SourceCrystallized
	// SourceCrafted: a recipe makes it; the ledger follows its recipe
	// scroll and its chain's materials.
	SourceCrafted
	// SourceDropped: a monster drops it.
	SourceDropped
	// SourceSpoiled: a monster gives it only to a Spoil.
	SourceSpoiled
)

var sourceNames = [...]string{"none", "bought", "crystallized", "crafted", "dropped", "spoiled"}

func (s LedgerSource) String() string {
	if int(s) < len(sourceNames) {
		return sourceNames[s]
	}
	return "unknown"
}

// Ledger is the global demand ledger of a StoreRegistry (DH3,
// docs/demand-hunts.md): what the market board's buyers want, each item
// followed to its source, less the supply. RunLedger builds a new one every
// demandGap; a Ledger is never changed once built but for its memo of
// hunt order answers (OrdersOpen), filled under its own mutex, so its
// readers (the brains, the organizers, the panel) share it and never mutate
// it, its slices and the answers it hands out included. A nil *Ledger is the empty ledger.
type Ledger struct {
	// Built is when it was built.
	Built time.Time
	// Items are its items by outstanding worth (Outstanding times Worth),
	// highest first, then by id.
	Items []LedgerItem
	at    map[int32]int
	// m is the travel map it was built from, read-only: its hunt orders
	// read its drops and levels (Orders).
	m *TravelMap
	// memo is its answers to OrdersOpen.
	memo ordersMemo
}

// LedgerItem is the demand of one item.
type LedgerItem struct {
	Item   int32
	Source LedgerSource
	// Customers are how many bots want it: those posting it, and for an
	// item a craft or a scroll needs, the customers of what it makes.
	Customers int
	// Units are the units wanted, Supply the units of it the board offers
	// against them (listings and found want claims, and for the posted
	// demand the workshops' craft stock too), Outstanding what is left.
	Units, Supply, Outstanding int64
	// Worth is its demand worth a unit: the highest price posted for it,
	// else its reference price; a recipe scroll's is the outstanding units
	// of its product times the product's worth. It ranks and shows the
	// demand: what a bot hunts it at is the price a buyer posted (D59),
	// Hunt.
	Worth int64
	// Hunt is its hunt worth a unit (D59, DH4): the highest price a buyer
	// posted for it, a customer's demand piece's pays (DH6), a workshop's want
	// price, a project's or a ledger source's price (DH8) or a next-grade
	// piece's pays; 0 for an item no buyer posts (one a craft chain or a
	// scroll adds) and for a bought or crystallized one, which is never
	// hunted. No persona's RecipeValueMax bounds it.
	Hunt int64
	// Recipe is the recipe that makes a crafted item, 0 for another.
	Recipe int32
	// Monsters are the NPC templates that drop or spoil it, by id.
	Monsters []int32
}

// Item is the ledger's item id, false for none (a nil ledger has none).
func (l *Ledger) Item(id int32) (LedgerItem, bool) {
	if l == nil {
		return LedgerItem{}, false
	}
	i, ok := l.at[id]
	if !ok {
		return LedgerItem{}, false
	}
	return l.Items[i], true
}

// Ledger is the registry's latest ledger, nil before the first build or
// with no registry: every reader takes nil as empty.
func (r *StoreRegistry) Ledger() *Ledger {
	if r == nil {
		return nil
	}
	return r.ledger.Load()
}

// RunLedger is the registry's ledger goroutine: it builds the ledger at
// once, then every demandGap on clock, until ctx ends. The cmd/bots wiring
// starts one per registry and joins it at its cleanup. A build reads one
// board snapshot under the registry's mutex and works outside it.
func (r *StoreRegistry) RunLedger(ctx context.Context, clock Clock) {
	r.rebuildLedger(clock.Now())
	t := clock.NewTimer(demandGap)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C():
		}
		r.rebuildLedger(clock.Now())
		t.Reset(demandGap)
	}
}

// rebuildLedger builds the ledger from the board at now and publishes it.
func (r *StoreRegistry) rebuildLedger(now time.Time) {
	in := r.ledgerInput(now)
	r.ledger.Store(buildLedger(&in, r.index, now))
}

// ledgerIndex is what the ledger reads of the travel map, indexed once by
// NewStoreRegistry and read-only after: never changed, shared by every
// goroutine.
type ledgerIndex struct {
	m *TravelMap
	// recipeOf is the recipe making each product: the lowest level one,
	// then the lowest id (Brain.recipeFor's).
	recipeOf map[int32]int32
	// drops and spoils are the NPC templates whose DROP and SPOIL
	// categories name each item, by id.
	drops, spoils map[int32][]int32
	// sets is the cheapest armor set of each grade and body armor kind,
	// weapons the cheapest weapon of each grade and weapon kind, by the sum
	// of their pieces' reference prices (gradeGoal).
	sets    map[gradeKind]armorSet
	weapons map[gradeKind]int32
}

// gradeKind is a crystal grade and an armor or weapon kind.
type gradeKind struct {
	grade int32
	kind  string
}

// newLedgerIndex indexes m; a nil m indexes nothing.
func newLedgerIndex(m *TravelMap) *ledgerIndex {
	if m == nil {
		m = &TravelMap{}
	}
	ix := &ledgerIndex{
		m: m, recipeOf: make(map[int32]int32), drops: make(map[int32][]int32), spoils: make(map[int32][]int32),
		sets: make(map[gradeKind]armorSet), weapons: make(map[gradeKind]int32),
	}
	for _, r := range m.recipes {
		low, ok := m.recipes[ix.recipeOf[r.Product.ItemID]]
		if !ok || r.Level < low.Level || r.Level == low.Level && r.ID < low.ID {
			ix.recipeOf[r.Product.ItemID] = r.ID
		}
	}
	for npc, ds := range m.drops {
		for _, d := range ds {
			to := ix.drops
			if d.spoil {
				to = ix.spoils
			}
			to[d.item] = append(to[d.item], npc)
		}
	}
	for _, by := range []map[int32][]int32{ix.drops, ix.spoils} {
		for id, npcs := range by {
			slices.Sort(npcs)
			by[id] = slices.Compact(npcs)
		}
	}
	setPrice := make(map[gradeKind]int64)
	for chest, s := range m.sets {
		g, ok := m.gear[chest]
		if !ok || m.prices[chest] <= 0 {
			continue
		}
		var price int64
		for slot, id := range s.pieces {
			if gearSlot(slot) != slotShield {
				price += int64(m.prices[id])
			}
		}
		k := gradeKind{g.grade, g.kind}
		if old, ok := setPrice[k]; !ok || price < old || price == old && chest < ix.sets[k].pieces[slotBody] {
			ix.sets[k], setPrice[k] = s, price
		}
	}
	for id, g := range m.gear {
		price := m.prices[id]
		if slotOf(g.part) != slotWeapon || price <= 0 {
			continue
		}
		k := gradeKind{g.grade, g.kind}
		if old, ok := ix.weapons[k]; !ok || price < m.prices[old] || price == m.prices[old] && id < old {
			ix.weapons[k] = id
		}
	}
	return ix
}

// source is where item id comes from (LedgerSource).
func (ix *ledgerIndex) source(id int32) LedgerSource {
	switch {
	case ix.m.spawnedSold[id]:
		return SourceBought
	case id == crystalD, id == crystalC:
		return SourceCrystallized
	case ix.recipeOf[id] != 0:
		return SourceCrafted
	case len(ix.drops[id]) > 0:
		return SourceDropped
	case len(ix.spoils[id]) > 0:
		return SourceSpoiled
	}
	return SourceNone
}

// hunted reports whether item id's source is a drop, a spoil or a craft:
// what a next-grade piece is published for.
func (ix *ledgerIndex) hunted(id int32) bool {
	switch ix.source(id) {
	case SourceCrafted, SourceDropped, SourceSpoiled:
		return true
	}
	return false
}

// monsters are the NPC templates dropping or spoiling id, by id.
func (ix *ledgerIndex) monsters(id int32) []int32 {
	d, s := ix.drops[id], ix.spoils[id]
	if len(s) == 0 {
		return d
	}
	if len(d) == 0 {
		return s
	}
	out := slices.Concat(d, s)
	slices.Sort(out)
	return slices.Compact(out)
}

// GradeGoal is the next-grade selector of a customer (DH3): at grade, the
// pieces of the cheapest armor set whose chest is of kind armor (its
// shield only for a class that wears one) and the cheapest weapon of kind
// weapon, by reference price; at most one set and one weapon. Only the
// pieces with a reference price whose source is a drop, a spoil or a
// craft, by id.
func (ix *ledgerIndex) GradeGoal(grade int32, armor string, shield bool, weapon string) []int32 {
	var ids []int32
	if s, ok := ix.sets[gradeKind{grade, armor}]; ok {
		for slot, id := range s.pieces {
			if id != 0 && (shield || gearSlot(slot) != slotShield) {
				ids = append(ids, id)
			}
		}
	}
	if id, ok := ix.weapons[gradeKind{grade, weapon}]; ok && weapon != "" {
		ids = append(ids, id)
	}
	ids = slices.DeleteFunc(ids, func(id int32) bool { return ix.m.prices[id] <= 0 || !ix.hunted(id) })
	slices.Sort(ids)
	return slices.Compact(ids)
}

// ledgerInput is the board as the ledger reads it: the brains' view and the
// pieces only the ledger reads, by owner then item, and the workshops'
// combined craft stock.
type ledgerInput struct {
	MarketView
	grade             []marketGrade
	projects, sources []marketWant
	stock             map[int32]int64
}

// ledgerBuild is one build of the ledger.
type ledgerBuild struct {
	ix    *ledgerIndex
	items map[int32]*ledgerEntry
	// market is the units the listings and the found want claims offer,
	// stock the workshops' craft stock, each left after the units taken.
	market, stock map[int32]int64
	// learned are the recipes an online workshop has learned, book them
	// sorted, level the highest Create Item level; taught are the recipe
	// scrolls already wanted for a product.
	learned map[int32]bool
	book    []int32
	level   int32
	taught  map[int32]bool
}

type ledgerEntry struct {
	LedgerItem
	customers map[int32]bool
}

// rootDemand is the posted demand of one item.
type rootDemand struct {
	units, worth, hunt int64
	customers          map[int32]bool
}

// buildLedger builds the ledger of in at now (docs/demand-hunts.md DH3).
//
// The posted demand of an item is the customers' demand pieces, the
// workshops' wants, the projects' drop-only ingredients, the customers'
// next-grade pieces and their source pieces (arrows, enchant scrolls,
// exchange crystals: sourcePieces, DH8), each with its units. The workshops' stock, then the
// listings and found want claims, supply it. What is left is followed to
// its source: a crafted item adds its recipe scroll while no online
// workshop learned the recipe, at one unit worth the outstanding product
// units times the product's worth, and its chain's materials the
// workshops' stock lacks (craftplan.Shortfall, planned with their books
// and stock), each supplied by the listings left and followed again. A
// bought or crystallized item, a dropped or spoiled one, and an item
// already on the chain (a cycle) stop it.
func buildLedger(in *ledgerInput, ix *ledgerIndex, now time.Time) *Ledger {
	b := &ledgerBuild{
		ix: ix, items: make(map[int32]*ledgerEntry), market: make(map[int32]int64), stock: maps.Clone(in.stock),
		learned: make(map[int32]bool), taught: make(map[int32]bool),
	}
	if b.stock == nil {
		b.stock = make(map[int32]int64)
	}
	for _, l := range in.listings {
		for _, s := range l.sell {
			b.market[s.item] += int64(s.count)
		}
	}
	for _, c := range in.claims {
		if c.found {
			b.market[c.item]++
		}
	}
	for _, e := range in.roster {
		for _, id := range e.book {
			b.learned[id] = true
		}
		b.level = max(b.level, e.createItem)
	}
	b.book = slices.Sorted(maps.Keys(b.learned))

	roots := make(map[int32]*rootDemand)
	post := func(who, item int32, units, worth, pays int64) {
		if item == 0 || units <= 0 {
			return
		}
		d := roots[item]
		if d == nil {
			d = &rootDemand{customers: make(map[int32]bool)}
			roots[item] = d
		}
		d.units += units
		d.worth = max(d.worth, worth)
		d.hunt = max(d.hunt, pays)
		d.customers[who] = true
	}
	for _, d := range in.demand {
		post(d.customer, d.item, int64(d.units), d.most, d.pays)
	}
	for _, w := range in.wants {
		post(w.owner, w.item, int64(w.units), w.price, w.price)
	}
	for _, w := range slices.Concat(in.projects, in.sources) {
		post(w.owner, w.item, int64(w.units), w.price, w.price)
	}
	for _, g := range in.grade {
		post(g.customer, g.item, 1, g.most, g.pays)
	}
	ids := slices.Sorted(maps.Keys(roots))
	nets := make([]int64, len(ids))
	for i, id := range ids {
		d := roots[id]
		e := b.entry(id, d.customers, d.worth)
		if e.Source != SourceBought && e.Source != SourceCrystallized {
			e.Hunt = d.hunt
		}
		e.Units += d.units
		have := min(d.units, b.stock[id])
		b.stock[id] -= have
		listed := min(d.units-have, b.market[id])
		b.market[id] -= listed
		e.Supply += have + listed
		nets[i] = d.units - have - listed
		e.Outstanding += nets[i]
	}
	for i, id := range ids {
		if nets[i] > 0 {
			b.expand(id, nets[i], roots[id].customers, []int32{id})
		}
	}
	return b.ledger(now)
}

// entry is item id's entry, made on its first touch; customers join it and
// worth (its reference price when 0) raises its worth.
func (b *ledgerBuild) entry(id int32, customers map[int32]bool, worth int64) *ledgerEntry {
	e := b.items[id]
	if e == nil {
		e = &ledgerEntry{LedgerItem: LedgerItem{Item: id, Source: b.ix.source(id), Monsters: b.ix.monsters(id)}, customers: make(map[int32]bool)}
		if e.Source == SourceCrafted {
			e.Recipe = b.ix.recipeOf[id]
		}
		b.items[id] = e
	}
	maps.Copy(e.customers, customers)
	if worth <= 0 {
		worth = int64(b.ix.m.prices[id])
	}
	e.Worth = max(e.Worth, worth)
	return e
}

// add adds units of item id that a product on path needs, worth each,
// supplied by the listings left, and follows what is left; an item on path
// (a cycle) adds nothing.
func (b *ledgerBuild) add(id int32, units, worth int64, customers map[int32]bool, path []int32) {
	if slices.Contains(path, id) {
		return
	}
	e := b.entry(id, customers, worth)
	e.Units += units
	listed := min(units, b.market[id])
	b.market[id] -= listed
	e.Supply += listed
	net := units - listed
	e.Outstanding += net
	if net > 0 {
		b.expand(id, net, customers, append(slices.Clone(path), id))
	}
}

// expand follows net outstanding units of crafted item id at the end of
// path to its recipe scroll and its chain's lacking materials.
func (b *ledgerBuild) expand(id int32, net int64, customers map[int32]bool, path []int32) {
	e := b.items[id]
	if e.Source != SourceCrafted || len(path) > ledgerDepth {
		return
	}
	m := b.ix.m
	r := m.recipes[e.Recipe]
	if !b.learned[r.ID] && r.ScrollID != 0 {
		var units int64
		if !b.taught[r.ScrollID] {
			units, b.taught[r.ScrollID] = 1, true
		}
		b.add(r.ScrollID, units, net*e.Worth, customers, path)
	}
	per := int64(max(r.Product.Count, 1))
	in := craftplan.Input{Inventory: maps.Clone(b.stock), Recipes: m.recipes, Prices: m.prices, Book: b.book, DwarvenLevel: b.level}
	need, ok := craftplan.Shortfall(in, craftplan.DefaultConfig(), r.ID, (net+per-1)/per)
	if !ok {
		return
	}
	for _, g := range need.Takes {
		b.stock[g.ItemID] = max(b.stock[g.ItemID]-int64(g.Count), 0)
	}
	for _, g := range need.Lacks {
		if g.ItemID != adenaID {
			b.add(g.ItemID, int64(g.Count), 0, customers, path)
		}
	}
}

// ledger is the build's result at now.
func (b *ledgerBuild) ledger(now time.Time) *Ledger {
	l := &Ledger{Built: now, Items: make([]LedgerItem, 0, len(b.items)), at: make(map[int32]int, len(b.items)), m: b.ix.m}
	for _, e := range b.items {
		e.Customers = len(e.customers)
		l.Items = append(l.Items, e.LedgerItem)
	}
	slices.SortFunc(l.Items, func(x, y LedgerItem) int {
		return cmp.Or(cmp.Compare(y.Outstanding*y.Worth, x.Outstanding*x.Worth), cmp.Compare(x.Item, y.Item))
	})
	for i, it := range l.Items {
		l.at[it.Item] = i
	}
	return l
}
