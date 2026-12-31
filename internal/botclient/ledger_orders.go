package botclient

import (
	"cmp"
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// HuntOrder is the ledger's order on one monster template (DH4,
// docs/demand-hunts.md): what a kill of it is worth in the ledger's hunt
// items at a highest attacker level, and the spots holding it.
type HuntOrder struct {
	// NPC is the template's id, Level its level.
	NPC   int32
	Level int
	// Drop is a kill's worth by its DROP categories, Spoiled a spoiled
	// kill's, its SPOIL categories added: per hunt item, its count a kill
	// (ItemDrop.each) times dropShare at the attacker level, capped by the
	// item's outstanding units, times its hunt worth (LedgerItem.Hunt).
	Drop, Spoiled float64
	// Spots are the spots holding it, by index into the spots Orders read.
	Spots []OrderSpot
}

// OrderSpot is a spot holding an order's template.
type OrderSpot struct {
	// Spot is its index into the spots Orders read.
	Spot int
	// Share is the template's share of the spot's spawns.
	Share float64
	// Event is the spot's datapack.Spot.Event: a Seven Signs event's
	// (datapack.SevenSignsEvent) marks a dungeon spot only a member farms.
	// The ledger decides no access: open does.
	Event string
}

// Worth is the order's worth a kill: Spoiled for a party or bot that
// spoils its kills, else Drop.
func (o *HuntOrder) Worth(spoils bool) float64 {
	if spoils {
		return o.Spoiled
	}
	return o.Drop
}

// Orders are the ledger's hunt orders (DH4) over spots at highest attacker
// level level: one per monster template that drops or spoils an item of
// hunt worth with units outstanding, each holding the spots open admits
// (all for a nil open). A brain admits by spotOpen; an organizer by the
// candidate's Seven Signs events. An order worth nothing at the level (by
// Worth(spoils)) or held by no admitted spot is left out. Highest worth
// first, then by template id. Nil for a nil ledger. Orders reads the
// ledger and the spots, never changes either.
func (l *Ledger) Orders(spots []datapack.Spot, level int, spoils bool, open func(*datapack.Spot) bool) []HuntOrder {
	if open == nil {
		return l.orders(spots, level, spoils, nil)
	}
	return l.orders(spots, level, spoils, func(i int) bool { return open(&spots[i]) })
}

// ordersMemoMax is the most answers a ledger keeps (OrdersOpen): a ledger
// lives one demandGap, and its readers ask for one answer per level, spoil
// and set of open spots, a few hundred at most; past it an answer is
// computed and not kept.
const ordersMemoMax = 1024

// ordersKey is what an answer of OrdersOpen depends on besides the ledger:
// the spots (the registry's slice, never changed), the attacker level, the
// spoil and the open spots as a string of 0 and 1 per spot.
type ordersKey struct {
	spots  *datapack.Spot
	n      int
	level  int
	spoils bool
	open   string
}

// ordersMemo is a ledger's answers to OrdersOpen. The mutex guards m; the
// answers are never changed once stored, and are shared by every reader.
type ordersMemo struct {
	mu sync.Mutex
	m  map[ordersKey][]HuntOrder
	// computes counts the answers computed: those that missed the memo.
	computes atomic.Int64
}

// OrdersOpen is Orders over spots with the spots open admits, one flag per
// spot (len(spots)), answered once per ledger for each level, spoil and set
// of open spots: a brain asks every demandGap, and a ledger lives one, so
// the bots of a registry share one computation instead of making their own.
// The answer is shared: a reader never changes it or its slices. Nil for a
// nil ledger.
func (l *Ledger) OrdersOpen(spots []datapack.Spot, level int, spoils bool, open []bool) []HuntOrder {
	if l == nil || l.m == nil || len(spots) == 0 || len(open) != len(spots) {
		return nil
	}
	flags := make([]byte, len(open))
	for i, ok := range open {
		if ok {
			flags[i] = '1'
		} else {
			flags[i] = '0'
		}
	}
	k := ordersKey{spots: &spots[0], n: len(spots), level: level, spoils: spoils, open: string(flags)}
	c := &l.memo
	c.mu.Lock()
	got, ok := c.m[k]
	c.mu.Unlock()
	if ok {
		return got
	}
	got = l.orders(spots, level, spoils, func(i int) bool { return open[i] })
	c.computes.Add(1)
	c.mu.Lock()
	defer c.mu.Unlock()
	if prev, ok := c.m[k]; ok {
		return prev
	}
	if len(c.m) < ordersMemoMax {
		if c.m == nil {
			c.m = make(map[ordersKey][]HuntOrder)
		}
		c.m[k] = got
	}
	return got
}

// hunting reports whether the ledger has a hunt item with units
// outstanding: without one, Orders is empty whatever the spots.
func (l *Ledger) hunting() bool {
	if l == nil || l.m == nil {
		return false
	}
	return slices.ContainsFunc(l.Items, func(it LedgerItem) bool { return it.Hunt > 0 && it.Outstanding > 0 })
}

// orders is Orders with open by spot index.
func (l *Ledger) orders(spots []datapack.Spot, level int, spoils bool, open func(int) bool) []HuntOrder {
	if l == nil || l.m == nil {
		return nil
	}
	hunt := make(map[int32]LedgerItem)
	var npcs []int32
	for _, it := range l.Items {
		if it.Hunt <= 0 || it.Outstanding <= 0 {
			continue
		}
		hunt[it.Item] = it
		npcs = append(npcs, it.Monsters...)
	}
	slices.Sort(npcs)
	npcs = slices.Compact(npcs)
	holds := spotsByNPC(spots)
	var out []HuntOrder
	for _, npc := range npcs {
		o := HuntOrder{NPC: npc, Level: l.m.LevelOf(npc)}
		o.Spots = orderSpots(spots, holds[npc], open)
		if len(o.Spots) == 0 {
			continue
		}
		if o.Level == 0 {
			o.Level = spotMobLevel(&spots[o.Spots[0].Spot], npc)
		}
		o.Drop, o.Spoiled = l.killWorth(hunt, npc, dropShare(level, o.Level))
		if o.Worth(spoils) > 0 {
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, func(x, y HuntOrder) int {
		return cmp.Or(cmp.Compare(y.Worth(spoils), x.Worth(spoils)), cmp.Compare(x.NPC, y.NPC))
	})
	return out
}

// killWorth is the worth of a kill of npc in the hunt items at drop share
// share: without spoil, and spoiled. An item's units a kill, its drop and
// spoil counts together on a spoiled kill, are capped by its outstanding
// units, so an order's worth falls as its units fill.
func (l *Ledger) killWorth(hunt map[int32]LedgerItem, npc int32, share float64) (drop, spoiled float64) {
	units := make(map[int32][2]float64)
	for _, d := range l.m.drops[npc] {
		if _, ok := hunt[d.item]; !ok {
			continue
		}
		u := units[d.item]
		if d.spoil {
			u[1] += d.each * share
		} else {
			u[0] += d.each * share
		}
		units[d.item] = u
	}
	for _, id := range slices.Sorted(maps.Keys(units)) {
		it, u := hunt[id], units[id]
		capped := func(n float64) float64 { return min(n, float64(it.Outstanding)) * float64(it.Hunt) }
		drop += capped(u[0])
		spoiled += capped(u[0] + u[1])
	}
	return drop, spoiled
}

// npcSpot is a spot holding a template: its index and the template's share
// of its spawns.
type npcSpot struct {
	spot  int
	share float64
}

// npcSpots is the index built last, of the n spots at spots: for each
// template the spots holding it, in spot order. The spots are the same for
// every bot (the registry's slice, whose Monsters are never changed), so a
// process builds it once and none writes it after (#1733). mu guards the
// fields; the map and its slices are read only.
var npcSpots struct {
	mu    sync.Mutex
	spots *datapack.Spot
	n     int
	by    map[int32][]npcSpot
}

// spotsByNPC is the index of spots by the templates they hold: built again
// only for another slice. It is safe for concurrent use.
func spotsByNPC(spots []datapack.Spot) map[int32][]npcSpot {
	if len(spots) == 0 {
		return nil
	}
	x := &npcSpots
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.spots != &spots[0] || x.n != len(spots) {
		x.spots, x.n, x.by = &spots[0], len(spots), indexSpots(spots)
	}
	return x.by
}

// indexSpots builds spotsByNPC's index: a template is in a spot once,
// whatever its spawn entries there, with their count's share of the spot's
// spawns, and not at all for a count of 0.
func indexSpots(spots []datapack.Spot) map[int32][]npcSpot {
	by := make(map[int32][]npcSpot)
	counts := make(map[int32]float64)
	for i := range spots {
		var n float64
		clear(counts)
		for _, mob := range spots[i].Monsters {
			n += float64(mob.Count)
			counts[mob.NPCID] += float64(mob.Count)
		}
		for npc, c := range counts {
			if c != 0 {
				by[npc] = append(by[npc], npcSpot{spot: i, share: c / n})
			}
		}
	}
	return by
}

// orderSpots are the spots of holds (spotsByNPC's of one template) that open
// admits (all for a nil open), nil for none. Event is read from spots now,
// not kept in the index.
func orderSpots(spots []datapack.Spot, holds []npcSpot, open func(int) bool) []OrderSpot {
	var out []OrderSpot
	for _, h := range holds {
		if open != nil && !open(h.spot) {
			continue
		}
		out = append(out, OrderSpot{Spot: h.spot, Share: h.share, Event: spots[h.spot].Event})
	}
	return out
}

// OrderSpotsOf are npc's spots among spots that open admits (all for a nil
// open), in spot order, each with npc's share of its spawns and its event: nil
// for none. A spot where npc's spawn entries count 0 is none of them. It reads
// the index of spots that Ledger.Orders reads (spotsByNPC), not every spot.
func OrderSpotsOf(spots []datapack.Spot, npc int32, open func(int) bool) []OrderSpot {
	return orderSpots(spots, spotsByNPC(spots)[npc], open)
}

// spotMobLevel is npc's level among s's monsters, 0 for none.
func spotMobLevel(s *datapack.Spot, npc int32) int {
	for _, mob := range s.Monsters {
		if mob.NPCID == npc {
			return mob.Level
		}
	}
	return 0
}

// HuntWorth is item id's hunt worth a unit on the ledger (LedgerItem.Hunt)
// while units of it are outstanding, else 0: none for a nil ledger.
func (l *Ledger) HuntWorth(id int32) int64 {
	it, ok := l.Item(id)
	if !ok || it.Outstanding <= 0 {
		return 0
	}
	return it.Hunt
}
